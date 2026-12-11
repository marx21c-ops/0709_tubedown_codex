#!/bin/zsh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APP="$HOME/Applications/TubeDown Local.app"

for binary in go yt-dlp ffmpeg deno; do
  if ! command -v "$binary" >/dev/null 2>&1; then
    print -u2 "$binary가 필요합니다. Homebrew로 설치한 후 다시 실행하세요."
    exit 1
  fi
done

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$ROOT/packaging/TubeDown-Info.plist" "$APP/Contents/Info.plist"
cp "$ROOT/packaging/TubeDown.icns" "$APP/Contents/Resources/TubeDown.icns"
GOCACHE="$ROOT/.cache/go-build" GOMODCACHE="$ROOT/.cache/go-mod" \
  go build -trimpath -ldflags="-s -w" -o "$APP/Contents/MacOS/TubeDown" "$ROOT/cmd/local"
chmod 700 "$APP/Contents/MacOS/TubeDown"
xattr -dr com.apple.quarantine "$APP" 2>/dev/null || true

# Copying a linker-signed binary into a bundle leaves the bundle signature
# inconsistent ("code has no resources but signature indicates they must be
# present"), and macOS then answers TCC requests for other apps' data with a
# flat denial instead of a prompt — which is exactly how Chrome's cookie
# database became unreadable. Re-signing seals Info.plist and the resources
# into one valid identity.
codesign --force --sign - "$APP"
codesign --verify --strict "$APP"

print "설치 완료: $APP"
open "$APP"
