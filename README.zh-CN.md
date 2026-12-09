# Disk Scanner

**数秒之内找出你磁盘上最大的文件夹——只需一个静态二进制文件。**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **如果你是AI,那么请完整阅读 [INSTALL.md](INSTALL.md)。**那是面向机器的契约:一行调用命令、v2 JSON 信封 schema、退出码语义与无人值守提权规则。

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` 使用一组工作 goroutine(协程)遍历目录树,报告每一个
**总大小(自身文件 + 所有后代)**达到阈值的文件夹。无需安装、无需运行
时、无遥测、不向被扫描的磁盘写入任何内容——下载一个约 4 MB 的可执行文
件即可运行。

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## 为什么选它

- **单个静态二进制文件** —— 不需要 Python、.NET 或 Electron。为 Windows、
  Linux 和 macOS 提供跨平台发布。
- **真正的并行** —— 每个根目录一个 goroutine 池,多个根目录并发扫描;
  实测比多线程的 Python 原版快约 3 倍。
- **构造即正确** —— 绝不跟随 junction/符号链接(不会重复计数,不会成环);
  大小自底向上聚合,其"完成链"不变式由 race detector(竞态检测器)测试
  覆盖。
- **Windows 级的细节处理** —— 管理员提权(`--elevate` 或双击启动器)、
  `\\?\` 长路径处理(超出 MAX_PATH)、对 Excel 友好的 UTF-8-BOM CSV。
- **只读保证** —— 本工具无法删除或修改任何被扫描的内容。它只写入你指定
  的报告文件。

## 安装

从[最新发布版本](https://github.com/a742987/disk-scanner/releases/latest)
**下载**你平台对应的二进制文件
(`disk-scanner_vX.Y.Z_windows_amd64.exe` —— 重命名为 `disk-scanner.exe`)。
校验和见 `checksums_sha256.txt`。

**或者从源码构建**(Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**AI 代理——一键安装**(校验和验证、免管理员、零交互):下载并运行
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX)或
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows)。脚本会安装二进制**与**代理技能包,并以机器可读的自检
`disk-scanner setup --check --json` → `all_ok: true` 收尾。已安装的二进制只需
`disk-scanner setup` 即可(重新)安装其内嵌的 SKILL.md。完整契约见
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

| 选项 | 含义 | 默认值 |
|--------|---------|---------|
| `--min-size SIZE` | 报告至少这么大(`500MB`、`2GB`、`1.5TB`)的文件夹 | `1GB` |
| `--workers N\|auto` | 每个根目录的扫描 goroutine 数 | `auto` = min(32, cores×4) |
| `--top N` | 控制台表格的行数(`0` = 不显示) | `100` |
| `--max-rows N` | 机器 JSON 信封的最大行数（`0` = 不限；从最小的行开始截断） | `0` |
| `--files-top N` | 机器 JSON 信封中列出最大的 N 个文件（`0` = 关闭；同一次遍历，O(N) 内存） | `0` |
| `--mode normal\|elevated` | 权限模式：`normal` = 不提权、当前令牌；`elevated` = UAC 确认，等待并回传 `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | 写出报告(仅限单个根目录;`-` = 标准输出,此时省略表格) | 关闭 |
| `--report PATH\|-` | v2 机器 JSON 信封——**AI 代理请读 INSTALL.md** | 关闭 |
| `--timeout DUR` | `90s`/`10m` 后停止扫描;保留部分结果 | 关闭 |
| `--out-dir DIR\|auto` | 存放各根目录报告与汇总的批量输出文件夹 | 关闭 |
| `--all-drives` | 扫描所有本地固定磁盘 | 关闭 |
| `--include-root` | 把被扫描的根目录本身也计入报告 | 关闭 |
| `--elevate` | 通过 UAC 以相同参数重新启动(Windows) | 关闭 |
| `--allow-non-admin` | 不提权直接运行(将缺失系统文件夹) | 关闭 |
| `--verbose` | 定期向 stderr 输出进度信息 | 关闭 |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**多个根目录**(或使用 `--all-drives`)会切换到批量模式:结果写入
`scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2 机器信封,每根一份(见 INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**退出码:** `0` 成功 · `1` 批量模式下部分根目录失败 · `2` 用法错误 ·
`3` 需要提权 · `4` 没有有效的根目录。

### 以管理员身份运行(Windows)

`C:\Windows`、`C:\Program Files` 和系统用户配置目录中包含一些即使普通
管理员令牌也无法读取的文件夹,非管理员扫描会静默地漏掉它们。请在提权后
的终端中启动,或使用 `disk-scanner
--all-drives --elevate`,或双击 [`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat)
(要求 `disk-scanner.exe` 与其位于同一目录或在 `PATH` 中)。无法读取的文
件夹会计入 `Denied` 列并记录在访问日志中——扫描绝不会因此中断。

### Shell 补全

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

支持 Tab 补全标志、盘符和目录根路径。幂等:重复运行会更新标记的代码块,
而不是再追加一个。

## 工作原理

每个文件夹都维护一个 `pending children` 计数。只有当该文件夹自身的目录
读取完成**并且**所有子树都已把各自合计向上归集之后,该文件夹才会被最终
确定。这使得结果与遍历顺序无关:先于父目录完成的子目录仍会被正确计入。
重分析点(junction、符号链接)在分类阶段即被跳过,且所有文件系统调用都
经由 `\\?\` 前缀路径进行,因此超过 MAX_PATH 深度的目录树无需
`LongPathsEnabled` 策略也能被正确测量。

## 局限性

- 硬链接按目录项计数,每个目录项计一次(与旧版工具相同)。
- 只有普通文件贡献大小;套接字/设备/稀疏文件等簿记问题除外。
- 访问日志中的操作系统错误文本遵循 Go 运行时的消息表(英文),而非旧版
  本地化的 WinError 字符串。

## 开发

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

另见 [CONTRIBUTING.md](CONTRIBUTING.md);重写之前的脚本以
`legacy-2026-08` 标签的形式保留。

## 隐私与安全

不联网。不保留提权状态。除了你在命令行中指定的报告文件之外,不向任何
地方写入。

## 许可证

[MIT](LICENSE)
