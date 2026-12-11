package service

import (
	"slices"
	"testing"
)

// macOS denies an unentitled bundle access to Chrome's data, and yt-dlp then
// aborts the whole run instead of continuing without cookies. The failure has
// to drop the cookie source so the retry can succeed.
func TestDropCookiesFallsBackOnce(t *testing.T) {
	ytdlp := NewYTDLP(Config{CookiesBrowser: "chrome"})
	if args := ytdlp.baseArgs(); !slices.Contains(args, "--cookies-from-browser") {
		t.Fatalf("baseArgs() = %v, want the configured cookie source", args)
	}

	stderr := `ERROR: could not find chrome cookies database in "/Users/kapital/Library/Application Support/Google/Chrome"`
	if !ytdlp.dropCookies(stderr) {
		t.Fatal("dropCookies() = false, want the cookie failure to be recognised")
	}
	args := ytdlp.baseArgs()
	if slices.Contains(args, "--cookies-from-browser") || slices.Contains(args, "--cookies") {
		t.Fatalf("baseArgs() = %v, want no cookie flags after the source was dropped", args)
	}
	if ytdlp.dropCookies(stderr) {
		t.Fatal("dropCookies() = true twice; the retry would fail the same way")
	}
}

func TestDropCookiesKeepsUnrelatedFailures(t *testing.T) {
	ytdlp := NewYTDLP(Config{CookiesBrowser: "chrome"})
	if ytdlp.dropCookies("ERROR: unable to download video data: HTTP Error 403: Forbidden") {
		t.Fatal("a video failure must not drop the cookie source")
	}
	if args := ytdlp.baseArgs(); !slices.Contains(args, "--cookies-from-browser") {
		t.Fatalf("baseArgs() = %v, want the cookie source to stay", args)
	}
}

func TestDropCookiesWithoutAConfiguredSource(t *testing.T) {
	if NewYTDLP(Config{}).dropCookies("ERROR: could not find chrome cookies database") {
		t.Fatal("dropCookies() = true without a configured cookie source")
	}
}

func TestDownloadSelector(t *testing.T) {
	tests := []struct {
		formatID string
		want     string
		merged   bool
	}{
		{"quality-1080", "bestvideo[vcodec^=avc1][height<=1080]+bestaudio[ext=m4a]/best[ext=mp4][vcodec^=avc1][height<=1080]", true},
		{"quality-720", "bestvideo[vcodec^=avc1][height<=720]+bestaudio[ext=m4a]/best[ext=mp4][vcodec^=avc1][height<=720]", true},
		{"18", "18", false},
	}

	for _, test := range tests {
		got, merged := downloadSelector(test.formatID)
		if got != test.want || merged != test.merged {
			t.Fatalf("downloadSelector(%q) = %q, %v; want %q, %v", test.formatID, got, merged, test.want, test.merged)
		}
	}
}

func TestMetadataResponseOffersMergedQualities(t *testing.T) {
	metadata := metadataJSON{
		Title: "test",
		Formats: []formatJSON{
			{FormatID: "137", Ext: "mp4", VCodec: "avc1", ACodec: "none", Height: 1080},
			{FormatID: "140", Ext: "m4a", VCodec: "none", ACodec: "mp4a"},
		},
	}

	response := metadata.toResponse()
	if len(response.Formats) != 4 {
		t.Fatalf("got %d quality presets, want 4", len(response.Formats))
	}
	if response.Formats[0].FormatID != "quality-1080" {
		t.Fatalf("highest preset = %q, want quality-1080", response.Formats[0].FormatID)
	}
	for _, format := range response.Formats {
		if format.Ext != "mp4" || format.Note != "video + audio" {
			t.Fatalf("preset %+v is not a merged MP4", format)
		}
	}
}

func TestReportProgress(t *testing.T) {
	var got DownloadProgress
	reportProgress("progress: 42.7%|8.30MiB/s|00:37", func(value DownloadProgress) { got = value })
	if got.Percent != 42.7 || got.Speed != "8.30MiB/s" || got.ETA != "00:37" {
		t.Fatalf("progress = %+v", got)
	}
}

func TestReportProgressAllowsUnavailableDetails(t *testing.T) {
	var got DownloadProgress
	reportProgress("progress: 1.0%|N/A|N/A", func(value DownloadProgress) { got = value })
	if got.Percent != 1 || got.Speed != "" || got.ETA != "" {
		t.Fatalf("progress = %+v", got)
	}
}
