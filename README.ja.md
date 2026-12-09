# Disk Scanner

**ディスク上で最大のフォルダを、たったひとつの静的バイナリで数秒のうちに見つけます。**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **AIエージェントの方へ:初回の前に [INSTALL.md](INSTALL.md) を全文読んでください。**そこが機械向け契約です(1行のコマンド、v2 JSONエンベロープ、終了コード、非対話時の権限昇格)。

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` はワーカー goroutine(グールーチン)のプールでディレクトリツリーを
走査し、**合計サイズ(自身のファイル + すべての子孫)** がしきい値以上の
すべてのフォルダを報告します。インストール不要、ランタイム不要、テレメトリ
なし、スキャン対象ディスクへの書き込みなし —— 約 4 MB の実行ファイルを
ダウンロードして実行するだけです。

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## なぜこのツールなのか

- **単一の静的バイナリ** —— Python も .NET も Electron も不要。Windows、
  Linux、macOS 向けのクロスプラットフォームリリースを提供します。
- **真の並列処理** —— ルートごとに goroutine プールを持ち、複数のルートを
  同時にスキャン。実運用ではマルチスレッドの元の Python 版より約 3 倍高速です。
- **設計により正しい** —— junction/シンボリックリンクは絶対にたどらない
  (二重計上なし、ループなし)。サイズはボトムアップで集約され、その
  「完了チェーンの不変条件」は race detector(競合検出器)付きのテストで
  検証されています。
- **Windows への徹底した対応** —— 管理者への権限昇格(`--elevate` または
  ダブルクリック起動スクリプト)、`\\?\` による MAX_PATH を超える長い
  パスの扱い、Excel に優しい UTF-8 BOM 付き CSV。
- **読み取り専用の保証** —— このツールはスキャンしたものを削除も変更も
  できません。書き込むのはあなたが指定したレポートファイルだけです。

## インストール

[最新リリース](https://github.com/a742987/disk-scanner/releases/latest)から
お使いのプラットフォーム向けのバイナリを**ダウンロード**します
(`disk-scanner_vX.Y.Z_windows_amd64.exe` —— `disk-scanner.exe` にリネーム)。
チェックサムは `checksums_sha256.txt` にあります。

**またはソースからビルド**(Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**AI エージェント向けワンショットインストール**(チェックサム検証・管理者不要・
非対話):[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX)または
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows)をダウンロードして実行するだけで、バイナリ**と**エージェント用スキル
パックが導入され、最後に機械可読の自己検証
`disk-scanner setup --check --json` → `all_ok: true` で完了します。導入済みの
バイナリは `disk-scanner setup` だけで組み込み SKILL.md を(再)導入できます。
完全な契約は [INSTALL.md](INSTALL.md) を参照。

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## 使い方

```
disk-scanner [ROOT...] [OPTIONS]
```

| オプション | 意味 | 既定値 |
|--------|---------|---------|
| `--min-size SIZE` | これ以上のサイズのフォルダを報告(`500MB`、`2GB`、`1.5TB`) | `1GB` |
| `--workers N\|auto` | ルートあたりのスキャン用 goroutine 数 | `auto` = min(32, cores×4) |
| `--top N` | コンソール表の行数(`0` = 表示しない) | `100` |
| `--max-rows N` | 機械向け JSON エンベロープの最大行数（`0` = 無制限、小さい行から切り捨て） | `0` |
| `--files-top N` | 機械向け JSON エンベロープに最大 N 個のファイルを含める（`0` = オフ、同一走査、O(N) メモリ） | `0` |
| `--mode normal\|elevated` | 権限モード: `normal` = UAC なし・現在のトークン、`elevated` = UAC 確認、待機して `--report -` を中継 | legacy gate |
| `--csv / --json / --access-log PATH` | レポートを書き出す(単一ルートのみ;`-` = 標準出力、表は省略) | off |
| `--report PATH\|-` | v2 機械向けJSONエンベロープ——**AIエージェントはINSTALL.mdへ** | off |
| `--timeout DUR` | `90s`/`10m` でスキャン停止、部分結果は保持 | off |
| `--out-dir DIR\|auto` | ルート別レポートとサマリーを入れるバッチ用フォルダ | off |
| `--all-drives` | すべてのローカル固定ディスクをスキャン | off |
| `--include-root` | スキャンされたルート自体も報告に含める | off |
| `--elevate` | UAC 経由で同じ引数により権限を昇格して再起動(Windows) | off |
| `--allow-non-admin` | 昇格なしで実行(システムフォルダは欠落します) | off |
| `--verbose` | 進行状況を定期的に stderr へ出力 | off |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**複数のルート**(または `--all-drives`)を指定するとバッチモードに切り替わり、
結果は `scan_results_<timestamp>/` に出力されます:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2 機械エンベロープ(ルート毎、INSTALL.md参照)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**終了コード:** `0` 成功 · `1` バッチモードで一部のルートが失敗 ·
`2` 使い方のエラー · `3` 権限の昇格が必要 · `4` 有効なルートがない。

### 管理者として実行(Windows)

`C:\Windows`、`C:\Program Files` やシステムのプロファイルには、通常の
管理者トークンでも読めず、非管理者でのスキャンでは静かに見逃される
フォルダがあります。昇格したターミナルから起動するか、`disk-scanner
--all-drives --elevate` を使うか、[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat)
をダブルクリックしてください(同じフォルダか `PATH` 上に
`disk-scanner.exe` が必要です)。読めなかったフォルダは `Denied` 列に
集計され、アクセスログに記録されます —— スキャンがそこで止まることは
決してありません。

### シェル補完

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

フラグ、ドライブ文字、ディレクトリのルートを Tab で補完できます。
冪等に動作し、再実行すると追記ではなくマーク済みのブロックが更新されます。

## 仕組み

各フォルダは `pending children` のカウンタを持ちます。あるフォルダが
確定するのは、そのフォルダ自身のディレクトリ読み取りが終わり、**かつ**
すべてのサブツリーの合計が上部へ伝播し終えたときだけです。これにより
結果は走査順序に依存しません:親より先に終わった子も正しく計上されます。
リパースポイント(junction、シンボリックリンク)は分類の時点でスキップされ、
すべてのファイルシステム呼び出しは `\\?\` 付きのパスを通るため、
`LongPathsEnabled` のポリシーなしでも MAX_PATH より深いツリーを正確に
測定できます。

## 制約事項

- ハードリンクはディレクトリエントリごとに 1 回ずつ計上されます
  (旧ツールと同じ仕様です)。
- サイズに寄与するのは通常ファイルのみで、ソケット/デバイス/スパース
  ファイルなどの帳簿上の扱いは考慮外です。
- アクセスログ内の OS のエラー文は Go ランタイムのメッセージテーブル
  (英語)に従っており、旧版のローカライズされた WinError 文字列では
  ありません。

## 開発

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

[CONTRIBUTING.md](CONTRIBUTING.md) を参照してください。書き換え前の
スクリプトは `legacy-2026-08` タグとして保存されています。

## プライバシーと安全性

ネットワークアクセスなし。権限昇格の永続化なし。コマンドラインで渡した
レポートファイル以外への書き込みなし。

## ライセンス

[MIT](LICENSE)
