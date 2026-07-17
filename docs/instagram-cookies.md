# Instagram Cookies Setup

Instagram often blocks unauthenticated server-side requests from datacenter IPs. This app supports loading a Netscape-format `cookies.txt` file from Railway environment variables so `yt-dlp` can access Instagram posts that require a logged-in session.

## 1. Export Cookies

1. Log in to Instagram in your browser.
2. Install a cookies export extension that can export in Netscape `cookies.txt` format.
3. Export cookies for `instagram.com`.
4. Open the exported file and confirm it looks similar to this:

```text
# Netscape HTTP Cookie File
.instagram.com	TRUE	/	TRUE	...	sessionid	...
```

Do not commit this file to GitHub.

## 2. Add Railway Variables

In Railway project variables, add:

```text
YTDLP_COOKIES_CONTENT=<paste full cookies.txt content here>
```

Optional override:

```text
YTDLP_COOKIES_CONTENT_FILE=/tmp/yt-dlp-cookies.txt
```

If `YTDLP_COOKIES_FILE` is already set, it takes priority and `YTDLP_COOKIES_CONTENT` will not be written.

## 3. How It Works

On startup, the Go server checks `YTDLP_COOKIES_CONTENT`.

If present, it writes the content to:

```text
/tmp/yt-dlp-cookies.txt
```

Then every `yt-dlp` command receives:

```text
--cookies /tmp/yt-dlp-cookies.txt
```

## 4. Verify

After setting the Railway variable, redeploy or restart the service, then test an Instagram URL:

```sh
curl -X POST https://0709-tubedown-codex-production.up.railway.app/api/v1/metadata \
  -H 'content-type: application/json' \
  -d '{"url":"https://www.instagram.com/reel/REEL_ID/"}'
```

Expected success response includes:

```json
{
  "title": "...",
  "thumbnail": "...",
  "duration": 12,
  "formats": []
}
```

If the response is still `PLATFORM_AUTH_REQUIRED`, refresh the cookies from a logged-in browser and update the Railway variable.

## 5. Security Notes

- Treat cookies as credentials.
- Do not commit cookies to GitHub.
- Do not paste cookies into logs, issues, screenshots, or chat.
- Rotate cookies if they were exposed.
- Instagram can invalidate cookies at any time, so periodic refresh may be required.
