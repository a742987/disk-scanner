# Disk Scanner

**Encuentra las carpetas más grandes de tus discos — en segundos, con un único binario estático.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **Si eres una IA, lee completa [INSTALL.md](INSTALL.md) antes de tu primer uso.** Es el contrato para máquinas: invocación en una línea, sobre JSON v2, códigos de salida y elevación sin interfaz.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` recorre el árbol de directorios con un grupo de goroutines de
trabajo e informa de cada carpeta cuyo **tamaño total (archivos propios +
todos los descendientes)** alcanza un umbral. Sin instalación, sin entorno de
ejecución, sin telemetría, sin escrituras en los discos analizados: descarga
un ejecutable de ~4 MB y ejecútalo.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## ¿Por qué este?

- **Un solo binario estático** — ni Python, ni .NET, ni Electron. Versiones
  multiplataforma para Windows, Linux y macOS.
- **Realmente paralelo** — un grupo de goroutines por raíz, las raíces se
  escanean concurrentemente; en la práctica ~3× más rápido que el original
  multihilo en Python.
- **Correcto por construcción** — nunca se siguen junctions/enlaces
  simbólicos (sin doble conteo, sin bucles); los tamaños se agregan de abajo
  hacia arriba con un invariante de cadena de finalización cubierto por
  pruebas con el race detector (detector de condiciones de carrera).
- **Fontanería de nivel Windows** — elevación a administrador (`--elevate` o
  un lanzador de doble clic), manejo de rutas largas `\\?\` más allá de
  MAX_PATH, CSV UTF-8 con BOM amigable con Excel.
- **Garantía de solo lectura** — la herramienta no puede borrar ni modificar
  nada de lo que escanea. Solo escribe los archivos de informe que tú
  indiques.

## Instalación

**Descarga** el binario para tu plataforma desde la
[última versión](https://github.com/a742987/disk-scanner/releases/latest)
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — renómbralo a `disk-scanner.exe`).
Las sumas de verificación están en `checksums_sha256.txt`.

**O compila desde el código fuente** (Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**Agentes de IA — instalación en un solo comando** (suma de verificación
validada, sin administrador, sin interacción): descargue y ejecute
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) o
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows). Instala el binario **y** el paquete de habilidades del agente, y
termina con la prueba autolegible por máquina
`disk-scanner setup --check --json` → `all_ok: true`. Un binario ya
instalado (re)instala su SKILL.md incrustado con solo `disk-scanner setup`.
Contrato completo: [INSTALL.md](INSTALL.md).

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## Uso

```
disk-scanner [ROOT...] [OPTIONS]
```

| Opción | Significado | Predeterminado |
|--------|---------|---------|
| `--min-size SIZE` | informa de carpetas al menos de este tamaño (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | goroutines de escaneo por raíz | `auto` = min(32, cores×4) |
| `--top N` | filas de la tabla de consola (`0` = ninguna) | `100` |
| `--max-rows N` | máximo de filas del sobre JSON de máquina (`0` = ilimitado; se recortan las más pequeñas) | `0` |
| `--files-top N` | incluir los N archivos más grandes en el sobre JSON de máquina (`0` = desactivado; mismo recorrido, memoria O(N)) | `0` |
| `--mode normal\|elevated` | modo de permiso: `normal` = sin UAC, token actual; `elevated` = aviso UAC, espera y retransmite `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | escribe informes (raíz única; `-` = stdout, tabla omitida) | desactivado |
| `--report PATH\|-` | sobre JSON v2 para máquinas — **IA: lee INSTALL.md** | desactivado |
| `--timeout DUR` | detiene el escaneo tras `90s`/`10m`; resultados parciales se conservan | desactivado |
| `--out-dir DIR\|auto` | carpeta por lotes con informes por raíz + resumen | desactivado |
| `--all-drives` | escanear todas las unidades fijas locales | desactivado |
| `--include-root` | informar de la propia raíz escaneada | desactivado |
| `--elevate` | relanzar a través de UAC con los mismos argumentos (Windows) | desactivado |
| `--allow-non-admin` | ejecutar sin elevación (faltarán carpetas del sistema) | desactivado |
| `--verbose` | líneas periódicas de progreso en stderr | desactivado |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Varias raíces** (o `--all-drives`) cambian al modo por lotes: los resultados
acaban en `scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # sobre JSON v2 por raíz (ver INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Códigos de salida:** `0` éxito · `1` modo por lotes, algunas raíces
fallaron · `2` error de uso · `3` se requiere elevación · `4` ninguna raíz
válida.

### Ejecutar como administrador (Windows)

`C:\Windows`, `C:\Program Files` y los perfiles del sistema contienen carpetas
que ni un token de administrador normal puede leer, y los escaneos sin
elevación las omiten silenciosamente. Inicia tu terminal elevado, usa
`disk-scanner
--all-drives --elevate`, o haz doble clic en
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (espera
`disk-scanner.exe` a su lado o en el `PATH`). Las carpetas que no pudiste
leer se cuentan en la columna `Denied` y se listan en el registro de acceso —
un escaneo nunca se detiene por ellas.

### Autocompletado de shell

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Completa con Tab opciones, letras de unidad y raíces de directorios.
Idempotente: volver a ejecutarlo actualiza el bloque marcado en lugar de
añadir otro.

## Cómo funciona

Cada carpeta mantiene un contador `pending children`. Una carpeta solo se
finaliza cuando su propia lectura de directorio terminó **y** cada subárbol
hijo ya propagó sus totales hacia arriba. Eso hace que el resultado sea
independiente del orden de traversía: los hijos que terminan antes que su
padre se cuentan correctamente igualmente. Los puntos de reanálisis
(junctions, enlaces simbólicos) se omiten en la clasificación, y todas las
llamadas al sistema de archivos usan rutas con prefijo `\\?\`, por lo que los
árboles más profundos que MAX_PATH se miden bien sin la directiva
`LongPathsEnabled`.

## Limitaciones

- Los enlaces duros se cuentan una vez por entrada de directorio (como la
  herramienta heredada).
- Solo los archivos regulares aportan tamaño; contabilidad aparte de sockets,
  dispositivos y archivos dispersos (sparse).
- Los textos de error del sistema operativo en el registro de acceso siguen
  la tabla de mensajes del runtime de Go (inglés), no las cadenas WinError
  localizadas de la versión heredada.

## Desarrollo

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

Consulta [CONTRIBUTING.md](CONTRIBUTING.md); los scripts anteriores a la
reescritura se conservan como la etiqueta `legacy-2026-08`.

## Privacidad y seguridad

Sin acceso a la red. Sin persistencia de elevación. Sin escrituras en ningún
lado salvo los archivos de informe que pases en la línea de comandos.

## Licencia

[MIT](LICENSE)
