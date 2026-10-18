package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"downloader-2607/internal/localapp"
	"downloader-2607/internal/service"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const (
	address      = "127.0.0.1:8787"
	logMaxBytes  = 5 << 20
	logDirectory = "Library/Logs"
	logFilename  = "TubeDown.log"
)

func main() {
	os.Setenv("PATH", "/opt/homebrew/bin:/usr/local/bin:"+os.Getenv("PATH"))
	if len(os.Args) < 2 || os.Args[1] != "--serve" {
		launch()
		return
	}
	serve()
}

func launch() {
	url := "http://" + address
	if !serverReady() {
		executable, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "TubeDown 실행 파일을 찾을 수 없습니다.")
			return
		}
		cmd := exec.Command(executable, "--serve")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "TubeDown 서버를 시작하지 못했습니다:", err)
			return
		}
		_ = cmd.Process.Release()
		for range 30 {
			if serverReady() {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	_ = exec.Command("open", url).Start()
}

func serverReady() bool {
	conn, err := net.DialTimeout("tcp4", address, 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func serve() {
	for _, binary := range []string{"yt-dlp", "ffmpeg", "deno"} {
		if _, err := exec.LookPath(binary); err != nil {
			fmt.Fprintf(os.Stderr, "%s가 필요합니다. Homebrew로 설치한 후 다시 실행하세요.\n", binary)
			os.Exit(1)
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "사용자 폴더를 확인할 수 없습니다.")
		os.Exit(1)
	}
	logPath := setupLogging(home)
	downloadDir := filepath.Join(home, "Downloads", "TubeDown")
	ytdlp := service.NewYTDLP(service.Config{
		Binary:          "yt-dlp",
		MetadataTimeout: 90 * time.Second,
		DownloadTimeout: 12 * time.Hour,
		DownloadWorkers: 1,
		CookiesBrowser:  "chrome",
		JSRuntime:       "deno",
	})
	app, err := localapp.New(ytdlp, downloadDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("TubeDown Local: http://" + address)
	fmt.Println("저장 위치:", downloadDir)
	if logPath != "" {
		fmt.Println("로그:", logPath)
	}
	log.Info().Str("address", address).Str("download_dir", downloadDir).Msg("TubeDown Local started")
	if err := app.Listen(address); err != nil {
		log.Error().Err(err).Msg("server stopped")
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// setupLogging mirrors zerolog output into ~/Library/Logs/TubeDown.log so a
// failure is still diagnosable after the fact. When launched from Finder the
// bundle's stderr goes nowhere, which previously discarded every yt-dlp error.
// Returns the log path, or "" when only stderr logging is available.
func setupLogging(home string) string {
	dir := filepath.Join(home, logDirectory)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "로그 폴더를 만들지 못했습니다:", err)
		return ""
	}
	path := filepath.Join(dir, logFilename)
	rotateLog(path)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "로그 파일을 열지 못했습니다:", err)
		return ""
	}
	log.Logger = zerolog.New(io.MultiWriter(file, os.Stderr)).With().Timestamp().Logger()
	return path
}

// rotateLog keeps a single previous generation so the log cannot grow forever.
func rotateLog(path string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() < logMaxBytes {
		return
	}
	if err := os.Rename(path, path+".1"); err != nil {
		fmt.Fprintln(os.Stderr, "로그를 회전하지 못했습니다:", err)
	}
}
