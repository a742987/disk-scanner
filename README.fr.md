# Disk Scanner

**Trouvez les dossiers les plus volumineux de vos disques — en quelques secondes, avec un seul binaire statique.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **Si vous êtes une IA, lisez intégralement [INSTALL.md](INSTALL.md) avant la première exécution.** C’est le contrat machine : invocation en une ligne, enveloppe JSON v2, codes de sortie,élévation sans interface.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` parcourt l’arborescence des répertoires à l’aide d’un pool
de goroutines de travail et signale chaque dossier dont la **taille totale
(fichiers propres + tous les descendants)** atteint un seuil. Aucune
installation, aucun environnement d’exécution, aucune télémétrie, aucune
écriture sur les disques analysés — téléchargez un exécutable d’environ
4 Mo et lancez-le.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## Pourquoi celui-ci

- **Un seul binaire statique** — pas de Python, pas de .NET, pas d’Electron.
  Publications multiplateformes pour Windows, Linux et macOS.
- **Vraiment parallèle** — un pool de goroutines par racine, les racines sont
  analysées concurremment ; environ 3× plus rapide en pratique que l’original
  Python multi-threadé.
- **Correct par construction** — les jonctions/lien symboliques ne sont jamais
  suivies (pas de double comptage, pas de boucle) ; les tailles sont agrégées
  de bas en haut avec un invariant de chaîne d’achèvement couvert par des
  tests avec le race detector (détecteur de compétitions).
- **Branchements niveau Windows** — élévation administrative (`--elevate` ou
  un lanceur au double-clic), gestion des longs chemins `\\?\` au-delà de
  MAX_PATH, CSV UTF-8 avec BOM prêt pour Excel.
- **Garantie en lecture seule** — l’outil ne peut ni supprimer ni modifier
  quoi que ce soit qu’il analyse. Il n’écrit que les fichiers de rapport que
  vous nommez.

## Installation

**Téléchargez** le binaire pour votre plateforme depuis la
[dernière version](https://github.com/a742987/disk-scanner/releases/latest)
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — renommez-le en
`disk-scanner.exe`). Les sommes de contrôle sont dans `checksums_sha256.txt`.

**Ou compilez depuis les sources** (Go ≥ 1.27.4) :

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**Agents IA – installation en une commande** (empreinte vérifiée, sans
droits administrateur, non interactif) : téléchargez et exécutez
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) ou
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows). Il installe le binaire **et** le pack de compétences de l’agent,
puis termine par l’auto-test lisible par machine
`disk-scanner setup --check --json` → `all_ok: true`. Un binaire déjà
installé (ré)installe son SKILL.md embarqué avec un simple
`disk-scanner setup`. Contrat complet : [INSTALL.md](INSTALL.md).

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## Utilisation

```
disk-scanner [ROOT...] [OPTIONS]
```

| Option | Signification | Défaut |
|--------|---------|---------|
| `--min-size SIZE` | signaler les dossiers d’au moins cette taille (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | goroutines d’analyse par racine | `auto` = min(32, cores×4) |
| `--top N` | lignes du tableau console (`0` = aucune) | `100` |
| `--max-rows N` | nombre maximal de lignes de l'enveloppe JSON machine (`0` = illimité ; les plus petites d'abord) | `0` |
| `--files-top N` | inclure les N plus gros fichiers dans l'enveloppe JSON machine (`0` = désactivé ; même parcours, mémoire O(N)) | `0` |
| `--mode normal\|elevated` | mode de permission : `normal` = sans UAC, jeton courant ; `elevated` = invite UAC, attend et relaie `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | écrire les rapports (racine unique ; `-` = stdout, tableau omis) | désactivé |
| `--report PATH\|-` | enveloppe JSON v2 pour machines — **IA : lire INSTALL.md** | désactivé |
| `--timeout DUR` | arrêter le scan après `90s`/`10m` ; résultats partiels conservés | désactivé |
| `--out-dir DIR\|auto` | dossier de lot avec rapports par racine + synthèse | désactivé |
| `--all-drives` | analyser tous les lecteurs fixes locaux | désactivé |
| `--include-root` | signaler la racine analysée elle-même | désactivé |
| `--elevate` | relancer via l’UAC avec les mêmes arguments (Windows) | désactivé |
| `--allow-non-admin` | exécuter sans élévation (les dossiers système manqueront) | désactivé |
| `--verbose` | lignes de progrès périodiques sur stderr | désactivé |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Plusieurs racines** (ou `--all-drives`) basculent en mode lot : les
résultats sont écrits dans `scan_results_<timestamp>/` :

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # enveloppes JSON v2, une par racine (voir INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Codes de retour :** `0` succès · `1` mode lot, certaines racines en échec ·
`2` erreur d’utilisation · `3` élévation requise · `4` aucune racine valide.

### Exécution en tant qu’administrateur (Windows)

`C:\Windows`, `C:\Program Files` et les profils système contiennent des
dossiers qu’un jeton d’administrateur ordinaire ne peut pas lire, et une
analyse sans élévation les omet silencieusement. Lancez soit votre terminal
élevé, utilisez `disk-scanner
--all-drives --elevate`, ou double-cliquez sur
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (attend
`disk-scanner.exe` à côté de lui ou dans le `PATH`). Les dossiers que vous
n’avez pas pu lire sont comptés dans la colonne `Denied` et listés dans le
journal d’accès — une analyse ne s’arrête jamais à cause d’eux.

### Complétion shell

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Complète par Tab les indicateurs, les lettres de lecteur et les racines de
répertoires. Idempotent : relancer met à jour le bloc marqué au lieu d’en
ajouter un autre.

## Fonctionnement

Chaque dossier garde un compteur `pending children`. Un dossier n’est
finalisé que lorsque sa propre lecture de répertoire est terminée **et** que
chaque sous-arbre enfant a déjà propagé ses totaux vers le haut. Le résultat
est ainsi indépendant de l’ordre de parcours : les enfants terminés avant
leur parent sont comptés correctement. Les points de réanalyse (jonctions,
lien symboliques) sont ignorés au moment de la classification, et tous les
appels système de fichiers passent par des chemins préfixés `\\?\`, de sorte
que les arborescences plus profondes que MAX_PATH sont mesurées correctement
sans la stratégie `LongPathsEnabled`.

## Limites

- Les liens matériels sont comptés une fois par entrée de répertoire (comme
  l’ancien outil).
- Seuls les fichiers réguliers contribuent à la taille ; sockets/périphériques
  /fichiers creux, la comptabilité mise à part.
- Les textes d’erreur du système d’exploitation dans le journal d’accès
  suivent la table de messages de l’environnement d’exécution Go (anglais),
  et non les chaînes WinError localisées de l’ancienne version.

## Développement

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

Voir [CONTRIBUTING.md](CONTRIBUTING.md) ; les scripts antérieurs à la
réécriture sont conservés sous le tag `legacy-2026-08`.

## Confidentialité et sécurité

Aucun accès réseau. Aucune persistance d’élévation. Aucune écriture nulle
part sauf dans les fichiers de rapport que vous passez en ligne de commande.

## Licence

[MIT](LICENSE)
