# Disk Scanner

**Находите самые большие папки на ваших дисках — за секунды, с одним статическим бинарником.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **Если вы ИИ, полностью прочитайте [INSTALL.md](INSTALL.md) перед первым запуском.** Это контракт для машин: однострочный вызов, конверт JSON v2, коды выхода и элевация без интерактива.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` обходит дерево каталогов пулом рабочих горутин (goroutine) и
сообщает о каждой папке, чей **полный размер (собственные файлы + все
потомки)** достигает порога. Никакой установки, никакой среды выполнения,
никакой телеметрии, никаких записей на сканируемые диски — скачайте
исполняемый файл размером ~4 МБ и запустите его.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## Почему именно этот

- **Один статический бинарник** — ни Python, ни .NET, ни Electron. Кроссплатформенные
  релизы для Windows, Linux и macOS.
- **По-настоящему параллельно** — пул горутин на каждый корень, корни
  сканируются конкурентно; на практике примерно в 3 раза быстрее
  многопоточного оригинала на Python.
- **Корректен по построению** — junction/символические ссылки никогда не
  отслеживаются (нет двойного счёта, нет циклов); размеры агрегируются снизу
  вверх с инвариантом цепочки завершения, покрытым тестами с race detector
  (детектором гонок).
- **Обвязка уровня Windows** — повышение до администратора (`--elevate` или
  запуск двойным щелчком), обработка длинных путей через `\\?\` за пределами
  MAX_PATH, CSV с UTF-8 BOM, удобный для Excel.
- **Гарантия «только чтение»** — инструмент не может удалить или изменить
  ничего из того, что сканирует. Он записывает только те файлы отчётов,
  которые вы укажете.

## Установка

**Скачайте** бинарник для вашей платформы из
[последнего релиза](https://github.com/a742987/disk-scanner/releases/latest)
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — переименуйте в `disk-scanner.exe`).
Контрольные суммы — в `checksums_sha256.txt`.

**Либо соберите из исходников** (Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**ИИ-агенты — установка одной командой** (контрольная сумма проверяется, без
прав администратора, без интерактива): скачайте и запустите
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) или
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows). Скрипт установит бинарник **и** пакет навыков агента и завершится
машинно-читаемой самопроверкой `disk-scanner setup --check --json` →
`all_ok: true`. Уже установленный бинарник (пере)устанавливает встроенный
SKILL.md простым `disk-scanner setup`. Полный контракт: [INSTALL.md](INSTALL.md).

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## Использование

```
disk-scanner [ROOT...] [OPTIONS]
```

| Опция | Значение | По умолчанию |
|--------|---------|---------|
| `--min-size SIZE` | сообщать о папках не меньше этого размера (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | сканирующие горутины на корень | `auto` = min(32, cores×4) |
| `--top N` | строк в таблице консоли (`0` = не показывать) | `100` |
| `--max-rows N` | максимум строк машинного JSON-конверта (`0` = без ограничений; сначала отбрасываются наименьшие) | `0` |
| `--files-top N` | включить N самых больших файлов в машинный JSON-конверт (`0` = выкл.; тот же обход, память O(N)) | `0` |
| `--mode normal\|elevated` | режим прав: `normal` = без UAC, текущий токен; `elevated` = запрос UAC, ожидание и передача `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | записать отчёты (один корень; `-` = stdout, таблица пропущена) | выкл. |
| `--report PATH\|-` | конверт JSON v2 для машин — **ИИ: читайте INSTALL.md** | выкл. |
| `--timeout DUR` | остановить сканирование после `90s`/`10m`; частичные результаты сохраняются | выкл. |
| `--out-dir DIR\|auto` | пакетная папка с отчётами по каждому корню + сводка | выкл. |
| `--all-drives` | сканировать все локальные фиксированные диски | выкл. |
| `--include-root` | включать в отчёт сам сканируемый корень | выкл. |
| `--elevate` | перезапуск через UAC с теми же аргументами (Windows) | выкл. |
| `--allow-non-admin` | запуск без повышения (системные папки будут отсутствовать) | выкл. |
| `--verbose` | периодические строки прогресса в stderr | выкл. |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Несколько корней** (или `--all-drives`) переключают в пакетный режим:
результаты складываются в `scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # конверты JSON v2, по одному на корень (см. INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Коды выхода:** `0` успех · `1` пакетный режим, часть корней завершилась
с ошибкой · `2` ошибка использования · `3` требуется повышение · `4` нет
ни одного допустимого корня.

### Запуск от имени администратора (Windows)

В `C:\Windows`, `C:\Program Files` и системных профилях есть папки, которые
не может прочитать даже обычный административный токен, и сканирование без
повышения молча их пропускает. Либо запустите терминал с повышенными
правами, либо используйте `disk-scanner
--all-drives --elevate`, либо дважды щёлкните
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (ожидает
`disk-scanner.exe` рядом с собой или в `PATH`). Папки, которые не удалось
прочитать, учитываются в столбце `Denied` и перечисляются в журнале доступа —
сканирование из-за них никогда не останавливается.

### Автодополнение в оболочке

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Дополняет по Tab флаги, буквы дисков и корневые каталоги. Идемпотентно:
повторный запуск обновляет помеченный блок, а не добавляет новый.

## Как это работает

Каждая папка ведёт счётчик `pending children`. Папка окончательно
подсчитана только когда её собственный каталог прочитан **и** каждое дочернее
поддерево уже передало свои итоги наверх. Благодаря этому результат не зависит
от порядка обхода: дочерние папки, законченные раньше родительской, всё равно
учтены верно. Точки переопределения (junction, символические ссылки)
отбрасываются на этапе классификации, и все вызовы файловой системы идут
через пути с префиксом `\\?\`, поэтому деревья глубже MAX_PATH измеряются
корректно без политики `LongPathsEnabled`.

## Ограничения

- Жёсткие ссылки считаются один раз на запись каталога (как в старом
  инструменте).
- Размер вносят только обычные файлы; учёт сокетов/устройств/разреженных
  файлов — за скобками.
- Тексты системных ошибок в журнале доступа берутся из таблицы сообщений
  среды выполнения Go (английский), а не локализованных строк WinError
  старой версии.

## Разработка

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

См. [CONTRIBUTING.md](CONTRIBUTING.md); скрипты до переписывания сохранены
под тегом `legacy-2026-08`.

## Конфиденциальность и безопасность

Нет сетевого доступа. Никакого сохранения повышенных прав. Никаких записей
куда-либо, кроме файлов отчётов, переданных в командной строке.

## Лицензия

[MIT](LICENSE)
