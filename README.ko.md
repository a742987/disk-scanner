# Disk Scanner

**디스크에서 가장 큰 폴더를 몇 초 만에 — 정적 바이너리 하나로.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **AI 에이전트인 경우: 첫 실행 전에 [INSTALL.md](INSTALL.md)를 전체를 읽으세요.**기계 대상 계약서입니다(한 줄 명령, v2 JSON 인벨로프, 종료 코드, 비대화형 승격 규칙).

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner`는 워커 goroutine(고루틴) 풀로 디렉터리 트리를 순회하며
**총 크기(자기 파일 + 모든 하위 항목)**이 임계값 이상인 모든 폴더를
보고합니다. 설치도, 런타임도, 원격 측정도 없고, 스캔하는 디스크에 어떤
쓰기도 하지 않습니다 — 약 4 MB 실행 파일을 내려받아 실행하기만 하면 됩니다.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## 왜 이 도구인가

- **단일 정적 바이너리** — Python도, .NET도, Electron도 필요 없습니다.
  Windows, Linux, macOS용 크로스 플랫폼 릴리스를 제공합니다.
- **진짜 병렬** — 루트마다 goroutine 풀을 쓰고, 여러 루트를 동시에
  스캔합니다. 실제로는 멀티스레드 Python 원본보다 약 3배 빠릅니다.
- **구조적으로 정확** — junction/심볼릭 링크는 절대 따라가지 않습니다
  (이중 계산 없음, 순환 없음). 크기는 아래에서 위로 집계되며, 그
  '완료 체인 불변 조건'은 race detector(경쟁 탐지 검사) 테스트로
  검증됩니다.
- **Windows 수준 구현** — 관리자 권한 상승(`--elevate` 또는 더블클릭
  실행기), MAX_PATH를 넘는 `\\?\` 긴 경로 처리, Excel에 친화적인
  UTF-8-BOM CSV.
- **읽기 전용 보장** — 이 도구는 스캔한 것을 삭제하거나 수정할 수
  없습니다. 사용자가 지정한 보고서 파일만 씁니다.

## 설치

[최신 릴리스](https://github.com/a742987/disk-scanner/releases/latest)에서
사용자 플랫폼용 바이너리를 **다운로드**하세요
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — `disk-scanner.exe`로 이름 변경).
체크섬은 `checksums_sha256.txt`에 있습니다.

**또는 소스에서 빌드**(Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**AI 에이전트 원-스텝 설치**(체크섬 검증, 관리자 권한 불필요, 비대화형):
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) 또는
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows)을 내려받아 실행하면 바이너리**와** 에이전트 스킬 팩이 설치되고,
마지막에 기계 가독 자체 점검 `disk-scanner setup --check --json` →
`all_ok: true`로 완료됩니다. 이미 설치된 바이너리는 `disk-scanner setup` 하나로
내장 SKILL.md를 (재)설치할 수 있습니다. 전체 계약은 [INSTALL.md](INSTALL.md) 참조.

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## 사용법

```
disk-scanner [ROOT...] [OPTIONS]
```

| 옵션 | 의미 | 기본값 |
|--------|---------|---------|
| `--min-size SIZE` | 최소 이만한 크기(`500MB`, `2GB`, `1.5TB`)인 폴더 보고 | `1GB` |
| `--workers N\|auto` | 루트당 스캔 goroutine 수 | `auto` = min(32, cores×4) |
| `--top N` | 콘솔 표의 행 수(`0` = 없음) | `100` |
| `--max-rows N` | 머신 JSON 엔벨로프의 최대 행 수(`0` = 무제한, 작은 행부터 잘림) | `0` |
| `--files-top N` | 머신 JSON 엔벨로프에 가장 큰 파일 N개 포함(`0` = 끔, 동일 순회, O(N) 메모리) | `0` |
| `--mode normal\|elevated` | 권한 모드: `normal` = UAC 없음, 현재 토큰; `elevated` = UAC 확인, 대기 후 `--report -` 릴레이 | legacy gate |
| `--csv / --json / --access-log PATH` | 보고서 쓰기(단일 루트만;`-` = 표준 출력, 표 생략) | off |
| `--report PATH\|-` | v2 기계 JSON 인벨로프 — **AI 에이전트는 INSTALL.md 참조** | off |
| `--timeout DUR` | `90s`/`10m` 후 스캔 중단, 부분 결과 유지 | off |
| `--out-dir DIR\|auto` | 루트별 보고서 + 요약을 담을 배치 폴더 | off |
| `--all-drives` | 모든 로컬 고정 드라이브 스캔 | off |
| `--include-root` | 스캔된 루트 자체도 보고에 포함 | off |
| `--elevate` | 같은 인수로 UAC를 통해 재시작(Windows) | off |
| `--allow-non-admin` | 승권 없이 실행(시스템 폴더는 누락됩니다) | off |
| `--verbose` | 진행 상황을 주기적으로 stderr에 출력 | off |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**여러 루트**(또는 `--all-drives`)를 지정하면 배치 모드로 전환되어 결과가
`scan_results_<timestamp>/`에 저장됩니다:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2 기계 인벨로프, 루트당 하나 (INSTALL.md 참조)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**종료 코드:** `0` 성공 · `1` 배치 모드에서 일부 루트 실패 · `2` 사용법
오류 · `3` 권한 상승 필요 · `4` 유효한 루트 없음.

### 관리자 권한으로 실행(Windows)

`C:\Windows`, `C:\Program Files` 및 시스템 프로필에는 일반 관리자 토큰으로도
읽을 수 없는 폴더가 있어서, 관리자 권한이 없는 스캔은 이를 조용히 놓칩니다. 승권된
터미널을 시작하거나, `disk-scanner
--all-drives --elevate`를 쓰거나, [`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat)을
더블클릭하세요(같은 위치나 `PATH`에 `disk-scanner.exe`가 있어야 합니다).
읽지 못한 폴더는 `Denied` 열에 집계되고 접근 로그에 기록됩니다 — 스캔이
때문에 멈추는 일은 결코 없습니다.

### 셸 자동 완성

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

플래그, 드라이브 문자, 디렉터리 루트를 Tab으로 자동 완성합니다. 멱등적입니다:
다시 실행하면 새로 추가하는 대신 표시된 블록을 갱신합니다.

## 동작 방식

각 폴더는 `pending children` 카운터를 유지합니다. 폴더는 자기 디렉터리
읽기가 끝나고 **모든** 하위 트리가 각자 합계를 위로 전파한 뒤에만
확정됩니다. 그래서 결과는 순회 순서와 무관합니다: 부모보다 먼저 끝난
자식도 올바르게 집계됩니다. 재분석 지점(junction, 심볼릭 링크)은 분류
단계에서 건너뛰며, 모든 파일 시스템 호출은 `\\?\` 접두 경로로 수행되므로
`LongPathsEnabled` 정책 없이도 MAX_PATH보다 깊은 트리를 정확히 측정합니다.

## 제한 사항

- 하드 링크는 디렉터리 항목마다 한 번씩 계산합니다(레거시 도구와 동일).
- 크기에 기여하는 것은 일반 파일뿐이며, 소켓/장치/희소 파일 등의 장부
  처리는 논외로 합니다.
- 접근 로그의 OS 오류 문구는 레거시의 지역화된 WinError 문자열이 아니라
  Go 런타임의 메시지 표(영어)를 따릅니다.

## 개발

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

[CONTRIBUTING.md](CONTRIBUTING.md)를 보세요. 재작성 이전 스크립트는
`legacy-2026-08` 태그로 보존되어 있습니다.

## 개인정보 및 안전성

네트워크 접근 없음. 권한 상승의 영속화 없음. 커맨드 라인에 전달한 보고서
파일 외에는 어디에도 쓰지 않음.

## 라이선스

[MIT](LICENSE)
