package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
)

var progressPercentPattern = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)%`)

// stagingDirName holds every intermediate yt-dlp produces (per-format files,
// fragments, .ytdl resume indexes) via `-P temp:`, so a failed run never
// scatters them next to the finished downloads.
const stagingDirName = ".tubedown-tmp"

// Prefixes of the `--print` templates the downloader registers. yt-dlp's own
// "[download] Destination:" lines are suppressed whenever --print is used, so
// the paths have to be requested explicitly.
const (
	filepathPrefix    = "filepath:"
	destinationPrefix = "dest:"
)

// parseDestination returns the output path a yt-dlp `before_dl` line announces.
func parseDestination(line string) (string, bool) {
	path, ok := strings.CutPrefix(line, destinationPrefix)
	if !ok {
		return "", false
	}
	path = strings.TrimSpace(path)
	return path, path != ""
}

// removeAll deletes the files a failed or cancelled run left behind. yt-dlp
// exits non-zero only when the download did not finish, so anything it
// announced is truncated by the time this runs.
func removeAll(paths []string) {
	for _, path := range paths {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil {
			if !os.IsNotExist(err) {
				log.Warn().Err(err).Str("path", path).Msg("failed to remove partial download")
			}
			continue
		}
		log.Info().Str("path", path).Msg("removed partial download")
	}
}

type DownloadProgress struct {
	Percent float64
	Speed   string
	ETA     string
}

// DownloadLocal writes directly to a trusted local output template. It never
// invokes a shell and only accepts quality presets defined by this service.
func (y *YTDLP) DownloadLocal(ctx context.Context, rawURL, formatID, outputTemplate string, progress func(DownloadProgress)) (string, error) {
	if err := validateURL(rawURL); err != nil {
		return "", err
	}
	selector, merged := downloadSelector(formatID)
	if !merged {
		return "", Error{Status: fiber.StatusBadRequest, Code: "BAD_REQUEST", Message: "unsupported quality preset"}
	}

	// Split the absolute template into a home directory plus a bare filename.
	// yt-dlp ignores -P entirely when -o is absolute, and --trim-filenames
	// would otherwise count the whole path against the 180 character budget
	// and truncate the video id out of the name.
	outputDir := filepath.Dir(outputTemplate)
	stagingDir := filepath.Join(outputDir, stagingDirName)
	if err := os.MkdirAll(stagingDir, 0o700); err != nil {
		return "", Error{Status: fiber.StatusInternalServerError, Code: "DOWNLOAD_FAILED", Message: "임시 폴더를 만들지 못했습니다."}
	}

	args := y.baseArgs()
	args = append(args,
		"--no-playlist",
		"--newline",
		"--progress",
		"--no-part",
		"--concurrent-fragments", "4",
		"--merge-output-format", "mp4",
		"--windows-filenames",
		"--trim-filenames", "180",
		"-P", "home:"+outputDir,
		"-P", "temp:"+stagingDir,
		"--progress-template", "download:progress:%(progress._percent_str)s|%(progress._speed_str)s|%(progress._eta_str)s",
		"--print", "before_dl:"+destinationPrefix+"%(filename)s",
		"--print", "after_move:"+filepathPrefix+"%(filepath)s",
		"-f", selector,
		"-o", filepath.Base(outputTemplate),
		rawURL,
	)

	cmd := exec.CommandContext(ctx, y.binary, args...)
	cmd.Dir = workDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", Error{Status: fiber.StatusInternalServerError, Code: "DOWNLOAD_FAILED", Message: "failed to read download progress"}
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", Error{Status: fiber.StatusInternalServerError, Code: "DOWNLOAD_FAILED", Message: "failed to read downloader logs"}
	}
	var stderr bytes.Buffer

	if err := cmd.Start(); err != nil {
		return "", Error{Status: fiber.StatusBadGateway, Code: "DOWNLOAD_FAILED", Message: "failed to start downloader"}
	}

	log.Info().Str("url", rawURL).Str("selector", selector).Msg("local download started")

	var outputPath string
	var destinations []string
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if path, ok := strings.CutPrefix(line, filepathPrefix); ok {
				outputPath = path
				continue
			}
			if path, ok := parseDestination(line); ok {
				destinations = append(destinations, path)
				continue
			}
			reportProgress(line, progress)
		}
	}()
	go func() {
		defer readers.Done()
		scanner := bufio.NewScanner(stderrPipe)
		for scanner.Scan() {
			line := scanner.Text()
			reportProgress(line, progress)
			stderr.WriteString(line)
			stderr.WriteByte('\n')
		}
	}()

	waitErr := cmd.Wait()
	readers.Wait()
	// The staging directory only ever holds intermediates, so it is safe to
	// drop either way; yt-dlp empties it itself on a clean run.
	if err := os.RemoveAll(stagingDir); err != nil {
		log.Warn().Err(err).Str("path", stagingDir).Msg("failed to remove staging directory")
	}
	if waitErr != nil {
		// --no-part writes straight to the final names, so whatever yt-dlp
		// announced is now a truncated file. Clear it out before returning.
		removeAll(destinations)
		if errors.Is(ctx.Err(), context.Canceled) {
			log.Info().Str("url", rawURL).Msg("local download cancelled")
			return "", Error{Status: fiber.StatusRequestTimeout, Code: "DOWNLOAD_CANCELLED", Message: "download cancelled"}
		}
		message := strings.TrimSpace(stderr.String())
		if y.dropCookies(message) {
			log.Warn().Str("url", rawURL).Msg("cookies unavailable; retrying download without them")
			return y.DownloadLocal(ctx, rawURL, formatID, outputTemplate, progress)
		}
		log.Warn().Err(waitErr).Str("url", rawURL).Str("stderr", message).Msg("local yt-dlp download failed")
		return "", classifyDownloadError(message)
	}
	if progress != nil {
		progress(DownloadProgress{Percent: 100})
	}
	log.Info().Str("path", outputPath).Msg("local download complete")
	return outputPath, nil
}

func reportProgress(line string, progress func(DownloadProgress)) {
	if progress == nil {
		return
	}
	match := progressPercentPattern.FindStringSubmatch(line)
	if len(match) != 2 {
		return
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return
	}
	update := DownloadProgress{Percent: value}
	if strings.HasPrefix(line, "progress:") {
		parts := strings.SplitN(strings.TrimPrefix(line, "progress:"), "|", 3)
		if len(parts) > 1 && parts[1] != "N/A" {
			update.Speed = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 && parts[2] != "N/A" {
			update.ETA = strings.TrimSpace(parts[2])
		}
	}
	progress(update)
}
