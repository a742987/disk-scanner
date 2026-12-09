# Disk Scanner

**數秒之內找出您磁碟上最大的資料夾——只需單一靜態二進位檔。**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **如果你是AI,那麼請完整閱讀 [INSTALL.md](INSTALL.md)。**那是面向機器的契約:單行呼叫命令、v2 JSON 信封 schema、結束代碼語義與無人值守提權規則。

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` 使用一組 worker goroutine(協程)走訪目錄樹,回報每一個
**總大小(自身檔案 + 所有後代)**達到門檻值的資料夾。無需安裝、無需執行
環境、無遙測、不會寫入被掃描的磁碟——下載約 4 MB 的執行檔即可執行。

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## 為什麼選它

- **單一靜態二進位檔** —— 不需要 Python、.NET 或 Electron。提供適用於
  Windows、Linux 和 macOS 的跨平台發行版。
- **真正的平行處理** —— 每個根目錄一個 goroutine 池,多個根目錄同時掃描;
  實測比多執行緒的 Python 原版快約 3 倍。
- **構造即正確** —— 絕不跟隨 junction/符號連結(不會重複計算,不會成迴圈);
  大小由下而上匯總,其「完成鏈」不變條件由 race detector(競態檢測器)
  測試覆蓋。
- **Windows 等級的細節處理** —— 系統管理員權限提升(`--elevate` 或雙擊
  啟動器)、`\\?\` 長路徑處理(超越 MAX_PATH)、對 Excel 友善的
  UTF-8-BOM CSV。
- **唯讀保證** —— 本工具無法刪除或修改任何被掃描的內容。它只會寫入您
  指定的報表檔案。

## 安裝

從[最新發行版本](https://github.com/a742987/disk-scanner/releases/latest)
**下載**您平台對應的二進位檔
(`disk-scanner_vX.Y.Z_windows_amd64.exe` —— 重新命名為 `disk-scanner.exe`)。
校驗和請見 `checksums_sha256.txt`。

**或從原始碼建置**(Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**AI 代理——單步安裝**(校驗和驗證、免系統管理員權限、零互動):下載並執行
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX)或
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows)。腳本會安裝二進位檔**與**代理技能套件,並以機器可讀的自我檢查
`disk-scanner setup --check --json` → `all_ok: true` 收尾。已安裝的二進位檔只需
`disk-scanner setup` 即可(重新)安裝其內嵌的 SKILL.md。完整契約見
[INSTALL.md](INSTALL.md)。

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## 用法

```
disk-scanner [ROOT...] [OPTIONS]
```

| 選項 | 意義 | 預設值 |
|--------|---------|---------|
| `--min-size SIZE` | 回報至少這麼大(`500MB`、`2GB`、`1.5TB`)的資料夾 | `1GB` |
| `--workers N\|auto` | 每個根目錄的掃描 goroutine 數 | `auto` = min(32, cores×4) |
| `--top N` | 主控台表格的列數(`0` = 不顯示) | `100` |
| `--max-rows N` | 機器 JSON 信封的最大列數（`0` = 不限；從最小的列開始截斷） | `0` |
| `--files-top N` | 機器 JSON 信封中列出最大的 N 個檔案（`0` = 關閉；同一次走訪，O(N) 記憶體） | `0` |
| `--mode normal\|elevated` | 權限模式：`normal` = 不提權、目前權杖；`elevated` = UAC 確認，等待並回傳 `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | 輸出報表(僅限單一根目錄;`-` = 標準輸出,此時省略表格) | 關閉 |
| `--report PATH\|-` | v2 機器 JSON 信封——**AI 代理請讀 INSTALL.md** | 關閉 |
| `--timeout DUR` | `90s`/`10m` 後停止掃描;保留部分結果 | 關閉 |
| `--out-dir DIR\|auto` | 存放各根目錄報表與摘要的批次輸出資料夾 | 關閉 |
| `--all-drives` | 掃描所有本機固定磁碟 | 關閉 |
| `--include-root` | 將被掃描的根目錄本身也列入報表 | 關閉 |
| `--elevate` | 透過 UAC 以相同引數重新啟動(Windows) | 關閉 |
| `--allow-non-admin` | 不提權直接執行(將遺漏系統資料夾) | 關閉 |
| `--verbose` | 定期輸出進度資訊到 stderr | 關閉 |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**多個根目錄**(或使用 `--all-drives`)會切換到批次模式:結果寫入
`scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2 機器信封,每根一份(見 INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**離開碼:** `0` 成功 · `1` 批次模式下部分根目錄失敗 · `2` 用法錯誤 ·
`3` 需要提權 · `4` 沒有有效的根目錄。

### 以系統管理員身分執行(Windows)

`C:\Windows`、`C:\Program Files` 和系統設定檔目錄中含有連一般系統管理員
語彙基元也無法讀取的資料夾,未提權的掃描會默默地漏掉它們。請在提權後的
終端機中啟動,使用 `disk-scanner
--all-drives --elevate`,或雙擊 [`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat)
(需要 `disk-scanner.exe` 位於其同目錄或在 `PATH` 中)。無法讀取的資料夾
會計入 `Denied` 直欄,並列在存取記錄中——掃描絕不會因此中止。

### Shell 補全

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

支援 Tab 補全旗標、磁碟機代號和目錄根路徑。具冪等性:重複執行會更新被
標記的區塊,而不是再追加一個。

## 運作原理

每個資料夾都維護一個 `pending children` 計數器。只有當該資料夾自身的目錄
讀取完成**而且**所有子樹都已將各自合計向上匯集之後,該資料夾才會被最終
確定。這使結果與走訪順序無關:先於父目錄完成的子目錄仍會被正確計入。
重新解析點(junction、符號連結)在分類階段即被跳過,且所有檔案系統呼叫
都透過 `\\?\` 前綴路徑進行,因此超過 MAX_PATH 深度的目錄樹不需要
`LongPathsEnabled` 原則也能被正確量測。

## 限制

- 硬連結依目錄項目計算,每個項目計一次(與舊版工具相同)。
- 只有常規檔案貢獻大小;通訊端/裝置/稀疏檔案等帳務處理暫且不論。
- 存取記錄中的作業系統錯誤文字遵循 Go 執行環境的訊息表(英文),而非
  舊版本地化的 WinError 字串。

## 開發

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

請參閱 [CONTRIBUTING.md](CONTRIBUTING.md);改版前的腳本以
`legacy-2026-08` 標籤保留。

## 隱私與安全

不存取網路。不保留提權狀態。除了您在命令列中指定的報表檔案外,不會寫入
任何地方。

## 授權條款

[MIT](LICENSE)
