# Disk Scanner

**Encontre as maiores pastas dos seus discos — em segundos, com um único binário estático.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **Se você é uma IA, leia o [INSTALL.md](INSTALL.md) por completo antes do primeiro uso.** É o contrato para máquinas: invocação em uma linha, envelope JSON v2, códigos de saída e elevação sem interface.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` percorre a árvore de diretórios com um pool de goroutines de
trabalho e relata cada pasta cujo **tamanho total (arquivos próprios + todos
os descendentes)** atinge um limite. Sem instalação, sem runtime, sem
telemetria, sem gravações nos discos escaneados — baixe um executável de
~4 MB e execute-o.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## Por que este?

- **Um único binário estático** — nada de Python, .NET ou Electron. Releases
  multiplataforma para Windows, Linux e macOS.
- **De fato paralelo** — um pool de goroutines por raiz, raízes escaneadas
  concorrentemente; na prática ~3× mais rápido que o original multithread em
  Python.
- **Correto por construção** — junctions/links simbólicos nunca são seguidos
  (sem contagem dupla, sem loops); os tamanhos são agregados de baixo para
  cima com um invariante de cadeia de conclusão coberto por testes com o
  race detector (detector de condições de corrida).
- **Encanamento nível Windows** — elevação a administrador (`--elevate` ou um
  lançador de duplo clique), tratamento de caminhos longos `\\?\` além do
  MAX_PATH, CSV UTF-8 com BOM amigável ao Excel.
- **Garantia de somente leitura** — a ferramenta não pode excluir nem
  modificar nada do que escaneia. Ela só grava os arquivos de relatório que
  você nomear.

## Instalação

**Baixe** o binário para a sua plataforma da
[versão mais recente](https://github.com/a742987/disk-scanner/releases/latest)
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — renomeie para `disk-scanner.exe`).
Os checksums estão em `checksums_sha256.txt`.

**Ou compile a partir do código-fonte** (Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**Agentes de IA — instalação em um comando** (checksum verificado, sem
administrador, sem interação): baixe e execute
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) ou
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows). Ele instala o binário **e** o pacote de habilidades do agente,
terminando com o autoteste legível por máquina
`disk-scanner setup --check --json` → `all_ok: true`. Um binário já
instalado (re)instala seu SKILL.md embutido com um simples
`disk-scanner setup`. Contrato completo: [INSTALL.md](INSTALL.md).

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

| Opção | Significado | Padrão |
|--------|---------|---------|
| `--min-size SIZE` | relata pastas com pelo menos este tamanho (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | goroutines de escaneamento por raiz | `auto` = min(32, cores×4) |
| `--top N` | linhas da tabela no console (`0` = nenhuma) | `100` |
| `--max-rows N` | máximo de linhas do envelope JSON de máquina (`0` = ilimitado; as menores são cortadas primeiro) | `0` |
| `--files-top N` | incluir os N maiores arquivos no envelope JSON de máquina (`0` = desativado; mesma varredura, memória O(N)) | `0` |
| `--mode normal\|elevated` | modo de permissão: `normal` = sem UAC, token atual; `elevated` = prompt UAC, aguarda e retransmite `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | grava relatórios (raiz única; `-` = stdout, tabela suprimida) | desativado |
| `--report PATH\|-` | envelope JSON v2 para máquinas — **IA: leia INSTALL.md** | desativado |
| `--timeout DUR` | interrompe a varredura após `90s`/`10m`; resultados parciais mantidos | desativado |
| `--out-dir DIR\|auto` | pasta de lote com relatórios por raiz + resumo | desativado |
| `--all-drives` | escanear todas as unidades fixas locais | desativado |
| `--include-root` | relatar a própria raiz escaneada | desativado |
| `--elevate` | reiniciar via UAC com os mesmos argumentos (Windows) | desativado |
| `--allow-non-admin` | executar sem elevação (pastas do sistema ficarão de fora) | desativado |
| `--verbose` | linhas periódicas de progresso no stderr | desativado |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Várias raízes** (ou `--all-drives`) mudam para o modo em lote: os resultados
vão para `scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # envelopes JSON v2, um por raiz (veja INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Códigos de saída:** `0` sucesso · `1` modo em lote, algumas raízes
falharam · `2` erro de uso · `3` elevação necessária · `4` nenhuma raiz
válida.

### Executar como administrador (Windows)

`C:\Windows`, `C:\Program Files` e os perfis de sistema contêm pastas que nem
um token comum de administrador consegue ler, e escaneamentos sem elevação as
ignoram silenciosamente. Inicie seu terminal elevado, use `disk-scanner
--all-drives --elevate`, ou dê duplo clique em
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (espera
`disk-scanner.exe` ao seu lado ou no `PATH`). As pastas que você não conseguiu
ler são contadas na coluna `Denied` e listadas no log de acesso — um
escaneamento nunca para por causa delas.

### Autocomplete de shell

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Completa com Tab sinalizadores, letras de unidade e raízes de diretório.
Idempotente: executar de novo atualiza o bloco marcado em vez de acrescentar
outro.

## Como funciona

Cada pasta mantém um contador `pending children`. Uma pasta só é finalizada
quando a leitura do seu próprio diretório terminou **e** cada subárvore filha
já propagou seus totais para cima. Isso torna o resultado independente da
ordem de travessia: filhas que terminam antes da mãe são contadas
corretamente. Pontos de reanálise (junctions, links simbólicos) são pulados
na classificação, e todas as chamadas de sistema de arquivos passam por
caminhos com prefixo `\\?\`, de modo que árvores mais profundas que o
MAX_PATH são medidas corretamente sem a política `LongPathsEnabled`.

## Limitações

- Links físicos são contados uma vez por entrada de diretório (como a
  ferramenta legada).
- Somente arquivos regulares contribuem com tamanho; contabilidade à parte
  para sockets/dispositivos/arquivos esparsos.
- Os textos de erro do SO no log de acesso seguem a tabela de mensagens do
  runtime do Go (inglês), não as strings WinError localizadas da versão
  legada.

## Desenvolvimento

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

Consulte [CONTRIBUTING.md](CONTRIBUTING.md); os scripts anteriores à
reescrita foram preservados como a tag `legacy-2026-08`.

## Privacidade e segurança

Sem acesso à rede. Sem persistência de elevação. Sem gravações em nenhum
lugar além dos arquivos de relatório que você passar na linha de comando.

## Licença

[MIT](LICENSE)
