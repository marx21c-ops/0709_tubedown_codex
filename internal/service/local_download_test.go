package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyDownloadErrorIsNotLabelledAsMetadata(t *testing.T) {
	stderr := strings.Join([]string{
		"[download] Destination: /tmp/video.f137.mp4",
		"ERROR: unable to download video data: HTTP Error 403: Forbidden",
	}, "\n")

	got := classifyDownloadError(stderr)
	if got.Code != "DOWNLOAD_FAILED" {
		t.Fatalf("code = %q, want DOWNLOAD_FAILED", got.Code)
	}
	if strings.Contains(got.Message, "metadata") {
		t.Fatalf("download failure reported as a metadata failure: %q", got.Message)
	}
	if !strings.Contains(got.Message, "HTTP Error 403") {
		t.Fatalf("message = %q, want the yt-dlp error line", got.Message)
	}
}

func TestClassifyDownloadErrorKeepsPlatformDiagnostics(t *testing.T) {
	got := classifyDownloadError("ERROR: Sign in to confirm you're not a bot")
	if got.Code != "PLATFORM_AUTH_REQUIRED" {
		t.Fatalf("code = %q, want PLATFORM_AUTH_REQUIRED", got.Code)
	}
}

func TestClassifyExtractionErrorStillReportsMetadata(t *testing.T) {
	got := classifyExtractionError("ERROR: something unrecognised")
	if got.Code != "EXTRACTION_FAILED" || got.Message != "failed to extract metadata" {
		t.Fatalf("got %+v, want the metadata fallback", got)
	}
}

func TestYTDLPErrorDetail(t *testing.T) {
	tests := []struct {
		name    string
		stderr  string
		want    string
		wantLen int
	}{
		{
			name:   "prefers the last ERROR line",
			stderr: "WARNING: nothing here\nERROR: first\n[download] noise\nERROR: last",
			want:   "last",
		},
		{
			name:   "falls back to the last non-empty line",
			stderr: "WARNING: only a warning\n\n",
			want:   "WARNING: only a warning",
		},
		{
			name:   "empty stays empty",
			stderr: "   \n\n",
			want:   "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ytdlpErrorDetail(test.stderr); got != test.want {
				t.Fatalf("ytdlpErrorDetail() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestYTDLPErrorDetailTruncates(t *testing.T) {
	got := ytdlpErrorDetail("ERROR: " + strings.Repeat("가", 500))
	if runes := []rune(got); len(runes) != 301 || runes[300] != '…' {
		t.Fatalf("detail was not truncated to 300 runes plus an ellipsis (got %d runes)", len(runes))
	}
}

func TestParseDestination(t *testing.T) {
	tests := []struct {
		line string
		want string
		ok   bool
	}{
		{"dest:/tmp/260828 AI반도체 [Ek4rRaw3nJU].f137.mp4", "/tmp/260828 AI반도체 [Ek4rRaw3nJU].f137.mp4", true},
		{"dest:/tmp/260828 AI반도체 [Ek4rRaw3nJU].f140.m4a", "/tmp/260828 AI반도체 [Ek4rRaw3nJU].f140.m4a", true},
		{"dest:", "", false},
		{"progress: 42.7%|8.30MiB/s|00:37", "", false},
		{"filepath:/tmp/done.mp4", "", false},
		{`[download] Destination: /tmp/suppressed.mp4`, "", false},
	}

	for _, test := range tests {
		got, ok := parseDestination(test.line)
		if got != test.want || ok != test.ok {
			t.Fatalf("parseDestination(%q) = %q, %v; want %q, %v", test.line, got, ok, test.want, test.ok)
		}
	}
}

// yt-dlp resolves its --windows-filenames format-probe file against the
// working directory, so inheriting Finder's "/" makes every probe fail on the
// read-only system volume.
func TestWorkDirIsWritableAndNotTheSystemRoot(t *testing.T) {
	dir := workDir()
	if dir == "" {
		t.Fatal("workDir() is empty; yt-dlp would inherit the parent working directory")
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("workDir() = %q, want an absolute path", dir)
	}
	if filepath.Clean(dir) == "/" {
		t.Fatalf("workDir() = %q, which is read-only on macOS", dir)
	}

	probe := filepath.Join(dir, "tubedown-workdir-probe.tmp")
	if err := os.WriteFile(probe, []byte("probe"), 0o600); err != nil {
		t.Fatalf("workDir() %q is not writable: %v", dir, err)
	}
	os.Remove(probe)
}

func TestRemoveAllDeletesPartialsAndToleratesMissing(t *testing.T) {
	dir := t.TempDir()
	partial := filepath.Join(dir, "video.f137.mp4")
	if err := os.WriteFile(partial, []byte("truncated"), 0o600); err != nil {
		t.Fatal(err)
	}

	removeAll([]string{partial, filepath.Join(dir, "never-created.m4a"), ""})

	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatalf("partial file still present: %v", err)
	}
}
