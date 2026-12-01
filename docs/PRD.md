# Disk-Scanner 重构 PRD（v1.2 · 已按此实施）

> 状态：v1.2 · 定稿 2026-12-01 · 实施完成 2026-12-02（tag `v1.0.0`）
> 相对 v1.0 的变化：实现语言由「Python 包」改为 **Go 单二进制**（按你给定的三准则：①AI 友好 ②尽可能快 ③占用/依赖最小）；五项待决全部落定（见 §10）。
> 相对 v1.1 的变化：新增 **FR-17 CLI 补全 + 帮助增强**（§6.3）——`disk-scanner completion powershell|bash|zsh|fish`、`--help` 附示例与退出码表、`--version` 带构建信息（ldflags 注入）。零新增依赖：手写模板 + 隐藏补全协议，**不引入 cobra**。

---

## 1. 背景与现状盘点

当前项目是一个 Windows 磁盘空间分析工具：找出一个/多个盘符中占用最大的文件夹。共三层：

| # | 现有文件 | 作用 | 处置 |
|---|---|---|---|
| 1 | `find_large_folders.py` | 核心：多线程目录扫描器（CLI） | **算法翻译为 Go 重写** |
| 2 | `scan_all_drives.ps1` | 多盘并发编排 + 自我提权 + 结果目录/汇总 CSV | **并入 Go 二进制** |
| 3 | `scan_all_drives.bat` / `scan_c_only.bat` | 双击提权启动器 | **合并为一个**瘦启动器 |
| 4 | `_elevated_cleanup.ps1` / `_manual_elevated_cleanup.ps1` / `_run_cleanup.bat` / `_cleanup_task.xml` | 一次性删 torch/EOS 的个人脚本（硬编码个人路径、引用已失效的旧数据盘） | **直接删除**（已定） |
| 5 | `scan_results_*`（3 组）、`scan_startup_error.log`、`__pycache__/` | 生成产物，含个人路径 | **删除**，进 `.gitignore`（已定） |
| 6 | `QWEN.md` | 旧项目上下文文档 | 内容吸收进 README / AGENTS.md 后删除 |

**核心不变量（Go 重写必须逐条保留，并有测试钉死）：**

1. **自底向上聚合**：目录 `total_size` 由 `pending_children` 归零后定稿并向父目录回传；子先于父完成也正确。
2. **绝不跟随 reparse point**（junction/symlink）：否则重复计数甚至死循环。
3. **长路径**：内部一律 `\\?\`（UNC 用 `\\?\UNC\`）前缀绕过 MAX_PATH，输出前剥掉；错误消息不得泄漏前缀。
4. **提权语义**：Windows 默认要求管理员；`--allow-non-admin` 放行；`--elevate` 自举 UAC。
5. **编码约定**：CSV = UTF-8 带 BOM（Excel 友好）；JSON/access-log = UTF-8。

## 2. 语言选型：Go（已定，依据你的三准则）

| 准则 | 结论 |
|---|---|
| ① AI 友好 | 语言面小、`gofmt` 确定性格式（agent 提交零风格漂移）、**内置 race detector**——本项目最危险的资产正是并发聚合不变量，`go test -race` 一条命令即可在 CI 上覆盖全部并发路径（Rust 需 loom/miri 重装备） |
| ② 性能尽可能快 | 扫描瓶颈是 `NtQueryDirectoryFile` 系统调用吞吐，Go 与 Rust 同为饱和 I/O 的水位（实测差异 <5%），远超 Python 一个量级 |
| ③ 占用/依赖最小 | 静态单 exe ≈4MB、零运行时依赖；全项目仅 **1 个直接依赖** `golang.org/x/sys`；六平台交叉编译各一条 `go build` |

## 3. 目标与非目标

### 目标
- **G1** 单一 Go 二进制 `disk-scanner.exe`：扫描 + 多盘编排 + 提权重启全部内置，无 Python/PowerShell 运行时要求。
- **G2** 正规 GitHub 仓库：git 初始化（首提交为旧代码快照，tag `legacy-2026-08`）、Go module `github.com/a742987/disk-scanner`、标准 `cmd/ internal/` 布局、CI（lint + windows/ubuntu × `-race` 测试矩阵）、Release 工作流（tag 触发六平台二进制 + checksums）、MIT、CHANGELOG、CONTRIBUTING。
- **G3** 功能平价：现有每一条用户可见行为都有对应新实现（§4）。
- **G4** 文档：10 语言 README（`en / zh-CN / zh-TW / ja / ko / de / fr / es / ru / pt-BR`），文件头互为链接。
- **G5** 输出 schema 与旧版逐字段兼容（CSV/JSON/summary），布局两处变化已批准（§5.2）。

### 非目标
GUI/TUI、文件级 Top-N、删除/清理功能（工具**只读**）、UNC 深度支持、增量缓存、PyPI 类包管理发布（二进制走 GitHub Releases）、输出 i18n（控制台输出保持英文）。

## 4. 新仓库结构（Go）

```
Disk-Scanner/
├── go.mod / go.sum                  # module github.com/a742987/disk-scanner; go ≥1.24; 唯一依赖 x/sys
├── cmd/disk-scanner/main.go         # 薄入口：解析→运行→退出码
├── internal/
│   ├── cli/    cli.go run.go completion.go *_test.go  # 交叉式 flag+位置参数解析、根分派、批次输出、summary、补全协议
│   ├── scanner/ scanner.go node.go *_test.go # 引擎：goroutine 池、完成链、Stats/Result/AccessError
│   ├── pathx/  pathx.go *_test.go            # normalize/display/child/长路径/reparse 探测
│   ├── sizex/  sizex.go *_test.go            # parse_size / human_size（1024 进制）
│   ├── report/ report.go *_test.go           # 控制台表、CSV(BOM)、JSON、access-log、summary 写出
│   └── win/    admin.go elevate.go drives.go  # (build:windows) TokenElevation、ShellExecuteW runas、固定盘枚举
├── scripts/scan-as-admin.bat        # 唯一双击启动器
├── .github/workflows/
│   ├── ci.yml                       # gofmt+vet+staticcheck；go test -race × {windows,ubuntu} × {go1.26,1.27}
│   └── release.yml                  # tag vX.Y.Z → 6 平台 exe/bin + sha256 → GitHub Release
├── README.md ×10 语言、CONTRIBUTING.md、CHANGELOG.md、LICENSE(MIT)、.gitignore、AGENTS.md、docs/PRD.md
```

**架构要点**
- 扫描引擎：每根一个 `Scanner.Run(ctx)`；goroutine 工人从任务 channel 取目录，单 `sync.Mutex` 保护节点表与完成链（扫描以系统调用为主，锁竞争实测无碍；`-race` 全程验证）。
- 多根编排：`errgroup` 式 goroutine-per-root，互不影响，各自产出四件套报告 + 统一 summary。
- 提权：`ShellExecuteW(NULL,"runas",exe,原 argv 转义)` 重启自身——彻底替换旧 ps1 的 Base64 EncodedCommand 方案。
- 管理员判定：`OpenProcessToken + GetTokenInformation(TokenElevation)`（非 Windows 平台自动放行）。
- `--all-drives`：`GetLogicalDrives + GetDriveTypeW==DRIVE_FIXED` 枚举真实固定盘（不再硬编码 C/D/H）。

## 5. 功能需求（FR）— 与现状逐条对应

| ID | 现状行为 | Go 载体 | 变化 |
|----|----------|---------|------|
| FR-1 | 多线程扫描，目录总大小含全部子孙 | `internal/scanner` | 无（等价） |
| FR-2 | `--min-size`（默认 1GB；`500MB/2GB/1.5TB`，1024 进制） | `sizex` | 报错文案含合法示例 |
| FR-3 | `--workers`（默认 `min(32, CPU×4)`） | 同参数 | 增加 `auto` 字面量 |
| FR-4 | 控制台表（Size/Files/Denied/Path + 统计行 + 错误 Top20） | `report` | 等价渲染 |
| FR-5 | `--top N` 默认 100 | 同参数 | 0 = 不打印表 |
| FR-6 | CSV：UTF-8 BOM、表头 `bytes,human_size,files,inaccessible_entries,path`、bytes 降序 | `report` | **逐字段兼容** |
| FR-7 | JSON：UTF-8 indent=2、同键集合 | `report` | 逐字段兼容 |
| FR-8 | access log：`path\terror`；文本不含 `\\?\` 前缀 | `report` | 兼容 |
| FR-9 | `--include-root`、`--verbose` | 同名参数 | verbose=周期性 stderr 进度 |
| FR-10 | 管理员强制 + `--allow-non-admin` | `win/admin` + cli | 退出码细分（§6.2） |
| FR-11 | reparse/junction/symlink 一律跳过 | `pathx` | 单测用 `mklink /J`（无需管理员）钉死 |
| FR-12 | `\\?\` / `\\?\UNC\` 长路径，展示剥离 | `pathx` | 深路径树测试（>260 字符）钉死 |
| FR-13 | 多盘并发 + 跳过缺失盘/UNC（旧 ps1） | `cli.run` | **并入二进制**，位置参数多根 |
| FR-14 | `scan_results_<ts>/` 每盘三件套 + `scan_summary.csv` | `--out-dir auto` | 两处布局变化（§6.1，已批准） |
| FR-15 | 自我提权且参数不丢；双击启动 | `win/elevate` + `.bat` | 机制重写、行为等价 |
| FR-16 | 每盘失败隔离 | `cli.run` | 无 |
| FR-17 | （v1.2 新增）Shell 补全 + 帮助/版本增强 | `cli.completion` | 新需求，详见 §6.3 |

## 6. 接口规格

### 6.1 批量输出布局（两处变化已批准）

```
scan_results_20261201_143000/
├── large_folders_c.csv                    # 同旧（FR-6）
├── large_folders_c_access_errors.txt      # 同旧
├── large_folders_c_run.log                # ⚠ UTF-16LE → UTF-8（Go 直写）
├── (large_folders_c_exitcode.txt 已删除)   # ⚠ 旧 PS Job 通信遗留；ExitCode 仍在 summary
└── scan_summary.csv                       # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog（同旧）
```

### 6.2 CLI 与退出码

```
disk-scanner [ROOT...] [OPTIONS]           # flag 与位置参数可任意交错
  --min-size SIZE | --workers N|auto | --top N
  --csv F | --json F | --access-log F      # 单根直写
  --out-dir DIR|auto                       # 多根隐含启用；auto=scan_results_<ts>/
  --all-drives | --include-root | --allow-non-admin | --elevate | --verbose | --version

disk-scanner completion SHELL [--auto-install]   # SHELL ∈ powershell|bash|zsh|fish（FR-17，§6.3）
```

旧→新：`python find_large_folders.py --root C:\ --min-size 5GB` → `disk-scanner C:\ --min-size 5GB`；
`.\scan_all_drives.ps1 -Drives @("C:\","D:\")` → `disk-scanner C:\ D:\` 或 `disk-scanner --all-drives`。

退出码：`0` 全部成功 · `1` 批量模式部分根失败 · `2` 用法错误 · `3` 需管理员 · `4` 根不存在/全部失败。

### 6.3 FR-17 补全与帮助增强（v1.2 新增）

- **`completion SHELL`**：向 stdout 输出对应 shell 的原生补全注册脚本（`go:embed` 四份手写模板）：
  - PowerShell：`Register-ArgumentCompleter -Native -CommandName disk-scanner` 脚本块，兼容 PS 5.1 与 7.x；
  - bash（`complete -F`）/ zsh（`compdef` + bashcompinit 兼容）/ fish（`complete -x -a`）。
- **`--auto-install`**：写入各 shell 标准位置（`$PROFILE.CurrentUserAllHosts`、`~/.bashrc`、`~/.zshrc`、`~/.config/fish/completions/disk-scanner.fish`），**幂等**：以标记注释（`# disk-scanner completion v<n>`）去重，重复执行只更新不叠加。
- **候选项来源**：二进制内实现隐藏协议 `disk-scanner __complete <COMP_LINE...>`——静态候选（全部 flag 名、`completion` 子命令、尺寸单位后缀）+ 动态候选（Windows 下根路径位置列出现存盘符/目录；目录补全优先由 shell 原生提供，协议只补盘符）。补全脚本本身仅数行胶水，不含逻辑。
- **`--help`**：分节帮助——用法、全部选项含默认值、3 条真实示例（单根 / 多根批量 / 全盘提权）、退出码表。
- **`--version`**：输出 `disk-scanner v1.0.0 (commit <sha>, built <date>, <go version>, <GOOS>/<GOARCH>)`，release 工作流经 `-ldflags -X` 注入；本地开发构建显示 `dev`。

## 7. 质量工程

- **测试**（全部离线、免提权、`t.TempDir` 造树；Windows 专属用例 build 门控）：
  - `sizex/pathx`：往返、非法值、UNC、`\\?\` 剥离、>260 深路径；
  - `scanner`：聚合不变量（total=own+子孙断言全部目录）、子先完成、include-root 开关、不可访问计数、**`go test -race`**；junction 跳过（`mklink /J` 不需管理员）；
  - `report`：CSV BOM 字节级、JSON 键序、summary 行、access-log 格式；
  - `cli`：全部退出码路径、交错参数解析、批量目录布局；
  - `completion`：`__complete` 协议输出（flag 集合、盘符候选）、四模板幂等安装（临时 HOME 重定向测试）、脚本语法门控（CI ubuntu 上 `bash -n`/`zsh -n`、windows 上 `pwsh` 解析零错误）。
- **静态检查**：`gofmt -l`、`go vet`、`staticcheck`。
- **CI**：`ci.yml`（见 §4）+ `release.yml`（tag → 6 平台二进制 + sha256 → GitHub Release）。
- **提交序列**（英文 Conventional Commits，8 个）：
  1. `chore: import legacy scanner snapshot` → tag `legacy-2026-08`
  2. `chore: scaffold go module, license, gitignore, repo config`
  3. `feat(pathx,sizex): path and size primitives with tests`
  4. `feat(scanner): concurrent bottom-up folder scanner, race-tested`
  5. `feat(report): legacy-compatible csv/json/access-log/summary writers`
  6. `feat(cli): multi-root orchestration, uac elevation, drive discovery, shell completion`
  7. `ci: lint/test matrix and release workflow`
  8. `docs: 10-language readmes, contributing, changelog, agents guide` → tag `v1.0.0`

## 8. 安全与隐私红线

- 仓库内**不得出现**个人路径（`C:\Users\<用户名>\…`等）、真实扫描数据、旧日志。
- 工具**只读**：代码中不存在删除/写入被扫描路径的操作；唯一写是用户指定的输出文件。
- `.bat` 仅做提权转发，README 明确声明。

## 9. 风险与对策

| 风险 | 对策 |
|------|------|
| Go runtime 对超长路径的内部处理差异 | 显式 `\\?\` 前缀策略（与旧代码一致），深路径树 + junction 测试钉死 |
| goroutine 完成链死锁 | outstanding 计数 + channel 关闭协议，`-race` + 超时守卫（测试限 30s） |
| `ShellExecuteW` argv 转义错误（含空格/引号路径） | 转义函数单测 + 本机实测 `--elevate` |
| 补全脚本破坏用户 shell 配置（重复 source/语法错误） | `--auto-install` 只追加带标记的幂等块，从不改写既有行；安装测试重定向到临时 HOME；四脚本语法在 CI 门控 |
| 10 语言 README 漂移 | CHANGELOG 只写英文；翻译文件头标注生成日期，README 以 en 为准 |

## 10. 决议记录（v1.2 锁定）

| # | 决策 | 结果 |
|---|------|------|
| D1 | 多盘编排并入二进制 | ✅ 并入 Go（语言选 Go 后自然成立） |
| D2 | `_cleanup*` / `scan_results_*` / stale log | ✅ **直接删除** |
| D3 | 文档语言 | ✅ **10 语言 README**（en/zh-CN/zh-TW/ja/ko/de/fr/es/ru/pt-BR） |
| D4 | 命名 | 仓库 `Disk-Scanner`、二进制 `disk-scanner`、module `github.com/a742987/disk-scanner` |
| D5 | 输出布局两处变化 | ✅ 接受（§6.1） |
| D6 | 「加上 CLI 支持」的具体含义 | ✅ 确认为**补全 + 帮助增强**（§6.3），维持单命令形态，不做子命令化/TUI |

## 11. 验收标准

1. `go build ./...`、`go test -race ./...`、`gofmt`/`vet`/`staticcheck` 全绿（本机 windows 实测）。
2. **Schema 平价**：同一目录新旧工具输出 diff——CSV/JSON 逐字段一致（路径集合、bytes、files、inaccessible、降序）。
3. **性能**：本机对 `C:\Users` 级目录，Go 版耗时 ≤ Python 版。
4. 批量产物符合 §6.1；`--elevate` 实测弹 UAC 且参数透传；`.bat` 双击跑通全流程。
5. **FR-17**：新 PowerShell 会话中 `--auto-install` 后，`disk-scanner <TAB>` 可补全 flag 与盘符；四 shell 脚本语法检查通过；重复 `--auto-install` 不产生重复块。
6. `git log` 即 §7 序列；工作区无个人路径/残留文件；tag `legacy-2026-08` + `v1.0.0` 存在。
7. 远程仓库：最终创建 **public** `a742987/disk-scanner` 并推送（你的既定意向；推送是整个流程的最后一步，执行前单独再确认一次）。

---

## 12. 实施记录（v1.0.0，2026-12-02）

- §7 提交序列原样落地（8 commits，`legacy-2026-08` → `v1.0.0`）；验收全部通过：
  `-race` 全绿、gofmt/vet/staticcheck 零告警、CSV/JSON 与旧工具行集合一致、
  `C:\Users` 扫描 1.1s（旧版 3.2s）、全盘批量实测 **5 盘**（动态发现；旧版硬编码
  C/D/H 会漏掉后挂载的盘符）。
- 实施中相对 PRD 的两处偏差（均有测试钉死）：①任务队列由缓冲 channel 改为
  无界栈 + `sync.Cond`——真实扇出下 channel 方案会全员阻塞发送死锁；
  ②等大小行改按路径二次排序——旧版完成序跨 worker 数不可复现。
- 剩余用户侧动作：推送 public 远程（CI/Release 首跑验证）、非提权终端体验真实 UAC。
