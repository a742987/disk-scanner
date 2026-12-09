# Disk Scanner

**Finde die größten Ordner auf deinen Laufwerken — in Sekunden, mit einem einzigen statischen Binary.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **Bist du ein KI-Agent, lies vor dem ersten Lauf vollständig [INSTALL.md](INSTALL.md).** Das ist der Maschinenvertrag: Einzeiler-Aufruf, v2-JSON-Umschlag, Exit-Codes, headlose-Elevation.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` durchläuft den Verzeichnisbaum mit einem Pool aus
Worker-Goroutines und meldet jeden Ordner, dessen **Gesamtgröße (eigene
Dateien + alle Nachfahren)** einen Schwellenwert erreicht. Keine
Installation, keine Laufzeitumgebung, keine Telemetrie, keine Schreibzugriffe
auf die durchsuchten Laufwerke — lade eine ~4 MB große ausführbare Datei
herunter und führe sie aus.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## Warum gerade dieses

- **Ein statisches Binary** — kein Python, kein .NET, kein Electron.
  Cross-Platform-Releases für Windows, Linux und macOS.
- **Echt parallel** — Goroutine-Pool pro Wurzelverzeichnis, Wurzeln werden
  concurrent durchsucht; in der Praxis ~3× schneller als das multithreaded
  Python-Original.
- **Konstruktionsbedingt korrekt** — Junctions/Symlinks werden niemals
  gefolgt (keine Doppelzählung, keine Schleifen); Größen werden bottom-up
  aufsummiert, mit einer „Completion-Chain“-Invariante, die durch
  Race-Detector-Tests abgedeckt ist.
- **Plumbing für Windows-Verhältnisse** — Administrator-Elevation
  (`--elevate` oder ein Doppelklick-Launcher), `\\?\`-Long-Path-Behandlung
  über MAX_PATH hinaus, Excel-freundliches UTF-8-BOM-CSV.
- **Read-only-Garantie** — Das Tool kann nichts löschen oder verändern, was
  es durchsucht. Es schreibt nur die Berichtdateien, die du angibst.

## Installation

**Lade** das Binary für deine Plattform vom
[neuesten Release](https://github.com/a742987/disk-scanner/releases/latest)
herunter (`disk-scanner_vX.Y.Z_windows_amd64.exe` — umbenennen in
`disk-scanner.exe`). Prüfsummen stehen in `checksums_sha256.txt`.

**Oder aus dem Quellcode bauen** (Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**KI-Agenten – Installation mit einem Befehl** (prüfsummenverifiziert, ohne
Administratorrechte, nicht interaktiv): Lade
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) bzw.
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows) herunter und führe es aus. Es installiert das Binary **und** das
Agent-Skill-Pack und schließt mit dem maschinenlesbaren Selbsttest
`disk-scanner setup --check --json` → `all_ok: true` ab. Ein bereits
installiertes Binary (re)installiert sein eingebettetes SKILL.md mit bloßem
`disk-scanner setup`. Vollständiger Vertrag: [INSTALL.md](INSTALL.md).

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## Verwendung

```
disk-scanner [ROOT...] [OPTIONS]
```

| Option | Bedeutung | Standard |
|--------|---------|---------|
| `--min-size SIZE` | melde Ordner ab dieser Größe (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | Scanner-Goroutines pro Wurzelverzeichnis | `auto` = min(32, cores×4) |
| `--top N` | Zeilen in der Konsolentabelle (`0` = keine) | `100` |
| `--max-rows N` | maximale Zeilen im Maschinen-JSON-Umschlag (`0` = unbegrenzt; kleinste zuerst) | `0` |
| `--files-top N` | die N größten Dateien in den Maschinen-JSON-Umschlag aufnehmen (`0` = aus; gleicher Durchlauf, O(N) Speicher) | `0` |
| `--mode normal\|elevated` | Berechtigungsmodus: `normal` = kein UAC, aktuelles Token; `elevated` = UAC-Abfrage, wartet und reicht `--report -` weiter | legacy gate |
| `--csv / --json / --access-log PATH` | Berichte schreiben (einzelnes Wurzelverzeichnis; `-` = stdout, Tabelle entfällt) | aus |
| `--report PATH\|-` | v2-Maschinen-JSON-Umschlag — **KI-Agenten: INSTALL.md lesen** | aus |
| `--timeout DUR` | Scan nach `90s`/`10m` stoppen; Teilergebnisse bleiben | aus |
| `--out-dir DIR\|auto` | Batch-Ordner mit Berichten pro Wurzel + Zusammenfassung | aus |
| `--all-drives` | jedes lokale feste Laufwerk durchsuchen | aus |
| `--include-root` | das durchsuchte Wurzelverzeichnis selbst melden | aus |
| `--elevate` | mit denselben Argumenten über die UAC neu starten (Windows) | aus |
| `--allow-non-admin` | ohne Elevation laufen (Systemordner fehlen dann) | aus |
| `--verbose` | periodische Fortschrittszeilen auf stderr | aus |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Mehrere Wurzeln** (oder `--all-drives`) schalten in den Batch-Modus:
Ergebnisse landen in `scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2-Maschinen-Umschläge, einer pro Wurzel (siehe INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Exit-Codes:** `0` Erfolg · `1` Batch-Modus, einige Wurzeln fehlgeschlagen ·
`2` Aufruffehler · `3` Elevation erforderlich · `4` kein gültiges
Wurzelverzeichnis.

### Als Administrator ausführen (Windows)

In `C:\Windows`, `C:\Program Files` und Systemprofilen gibt es Ordner, die
selbst ein normales Administrator-Token nicht lesen kann; Scans ohne
Administratorrechte übergehen sie stillschweigend. Starte dein Terminal entweder
eleviert, nutze `disk-scanner
--all-drives --elevate`, oder doppelklicke
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (erwartet
`disk-scanner.exe` daneben oder im `PATH`). Ordner, die du nicht lesen
konntest, werden in der Spalte `Denied` gezählt und im Zugriffsprotokoll
aufgeführt — ein Scan bricht deswegen niemals ab.

### Shell-Vervollständigung

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Vervollständigt per Tab Flags, Laufwerksbuchstaben und Verzeichniswurzeln.
Idempotent: Ein erneuter Lauf aktualisiert den markierten Block, statt einen
weiteren anzuhängen.

## Funktionsweise

Jeder Ordner führt einen Zähler `pending children`. Ein Ordner wird erst
finalisiert, wenn das Einlesen seines eigenen Verzeichnisses fertig ist **und**
jede Kind-Teilmenge ihre Summen bereits nach oben durchgegeben hat. Damit ist das
Ergebnis unabhängig von der Traversierungsreihenfolge: Kinder, die vor ihrem
Elternordner fertig werden, zählen trotzdem korrekt. Reparse Points
(Junctions, Symlinks) werden bei der Klassifikation übersprungen, und alle
Dateisystemaufrufe laufen über Pfade mit `\\?\`-Präfix, sodass Bäume tiefer
als MAX_PATH ohne die `LongPathsEnabled`-Richtlinie korrekt gemessen werden.

## Einschränkungen

- Harte Links werden pro Verzeichniseintrag einmal gezählt (wie beim
  Alt-Werkzeug).
- Nur reguläre Dateien tragen zur Größe bei; Sockets/Geräte/Sparse-Buchhaltung
  mal außen vor.
- Die OS-Fehlertexte im Zugriffsprotokoll folgen der Meldungstabelle der
  Go-Laufzeit (Englisch), nicht den lokalisierten WinError-Zeichenketten des
  Alt-Werkzeugs.

## Entwicklung

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

Siehe [CONTRIBUTING.md](CONTRIBUTING.md); die Skripte vor dem Rewrite sind
als Tag `legacy-2026-08` bewahrt.

## Datenschutz & Sicherheit

Kein Netzwerkzugriff. Keine persistente Elevation. Keine Schreibzugriffe
irgendwohin außer in die Berichtdateien, die du auf der Kommandozeile
angibst.

## Lizenz

[MIT](LICENSE)
