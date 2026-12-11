# TubeDown 유튜브 다운로드 장애 대응 기록

- 날짜: 2026-12-10 ~ 2026-12-11
- 대상: TubeDown Local (`~/Applications/TubeDown Local.app`)
- 로그: `~/Library/Logs/TubeDown.log`

## 증상

TubeDown에서 유튜브 영상이 다운로드되지 않음.

## 원인

로그에서 두 가지 원인을 확인했다.

### 1. yt-dlp 버전이 오래됨

- 설치된 버전: `2026.08.19` (90일 이상 경과)
- 오류: `[jsc] Error solving n challenge` → `The page needs to be reloaded`
- 유튜브가 봇 차단 방식을 바꿔서, 오래된 yt-dlp로는 영상 정보를 추출하지 못함.

### 2. 앱이 크롬 쿠키를 읽지 못함 (연령 제한 영상)

- 오류: `could not find chrome cookies database in ".../Google/Chrome"`
- 앱이 쿠키 없이 다시 시도하면, 연령 제한 영상은 `Sign in to confirm your age`로 실패함.
- 터미널에서는 같은 명령으로 쿠키를 정상적으로 읽음 → macOS가 앱의 크롬 데이터 접근을 막고 있었음.

## 조치

| 항목 | 조치 | 결과 |
|---|---|---|
| yt-dlp | `brew upgrade yt-dlp` → `2026.12.06` | 일반 영상 정상 |
| 크롬 쿠키 접근 | 시스템 설정 → 개인정보 보호 및 보안 → **전체 디스크 접근 권한**에 `TubeDown Local.app` 추가 후 앱 재시작 | 연령 제한 영상 정상 |
| 재발 방지 | yt-dlp 자동 업데이트 LaunchAgent 등록 (아래) | 매일 자동 업데이트 |

### yt-dlp 자동 업데이트

- 설정 파일: `~/Library/LaunchAgents/com.kapital.ytdlp-autoupdate.plist`
- 실행 기록: `~/Library/Logs/yt-dlp-autoupdate.log`
- 동작: 매일 오전 10시와 로그인할 때 `brew upgrade yt-dlp` 실행. 그 시간에 잠자기 상태였으면 깨어날 때 실행됨.
- TubeDown은 요청마다 yt-dlp를 새로 실행하므로, 업데이트 후 앱을 다시 켤 필요 없음.
- 끄기:

  ```sh
  launchctl bootout gui/$(id -u)/com.kapital.ytdlp-autoupdate
  ```

## 코드 반영

- PR #1 `fix/local-cookie-fallback` → `main` 머지 (머지 커밋 `7cff57e`)
  - `32bc4de` 쿠키를 못 읽으면 쿠키 없이 한 번 재시도, 앱 번들 재서명, 로그 보존
  - `eba2d31` 앱 아이콘, 로컬 앱 화면, 문서 개선
- 머지 후 `fix/local-cookie-fallback` 브랜치 삭제 (로컬, GitHub 모두)
- `go test ./...` 통과

## 다시 안 될 때 확인 순서

1. `~/Library/Logs/TubeDown.log`에서 마지막 오류를 확인한다.
2. `yt-dlp --version`으로 버전을 보고, 오래됐으면 `brew upgrade yt-dlp`를 실행한다. 자동 업데이트가 실패하지 않았는지 `~/Library/Logs/yt-dlp-autoupdate.log`도 확인한다.
3. `could not find chrome cookies database`가 보이면 전체 디스크 접근 권한을 확인한다. `install-local.sh`로 앱을 다시 빌드하면 서명이 바뀌어 권한이 사라질 수 있으므로 다시 추가한다.
4. 권한을 바꾼 뒤에는 앱을 완전히 종료했다가 다시 실행한다. 쿠키를 한 번 못 읽으면 앱을 재시작할 때까지 쿠키를 쓰지 않는다.

## GitHub 계정 참고

- 이 저장소(`marx21c-ops/0709_tubedown_codex`)의 주인은 `marx21c-ops` 계정이다.
- 기본 계정(`kmarx7`)으로는 push할 수 없으므로, 잠시 바꿔서 작업한 뒤 되돌린다.

  ```sh
  gh auth switch -u marx21c-ops && git push; gh auth switch -u kmarx7
  ```
