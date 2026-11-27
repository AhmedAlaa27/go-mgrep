# mgrep

[![ci](https://github.com/AhmedAlaa27/go-mgrep/actions/workflows/ci.yml/badge.svg)](https://github.com/AhmedAlaa27/go-mgrep/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/AhmedAlaa27/go-mgrep)](https://github.com/AhmedAlaa27/go-mgrep/releases/latest)

A small, concurrent `grep` clone written in Go. It searches every file under a directory for a substring and prints each match as soon as it is found.

```console
$ mgrep gopher testdata
testdata/docs/api/v1.txt:1: GET /gopher
testdata/docs/guide.md:2: The gopher is the Go mascot.
testdata/notes.txt:1: gopher says hi
testdata/notes.txt:3: another gopher line
...
36 files searched
```

## Features

- **Concurrent search.** A pool of workers (one per CPU) searches files in parallel while the directory tree is still being walked.
- **Recursive.** Descends into every subdirectory automatically.
- **Sensible skipping.** Binary files, symlinks, named pipes and devices are skipped, so there are no infinite symlink loops and no hangs.
- **Pipe-friendly output.** Matches go to stdout as `path:line: text`. Errors, the summary and logs go to stderr.
- **Clean Ctrl+C.** An interrupt stops every goroutine and still prints the summary.
- **Update notices.** mgrep tells you when a newer release is out. It checks at most once a day and never slows down or breaks a search.
- **Zero dependencies.** Standard library only, so a single static binary (about 7 MB) for Linux and Windows.

## Installation

Clone the repository, then run the installer for your system. You can read the installer first: it is a short script in the repository.

- **With Go installed (1.22 or newer):** mgrep is built from source in a few seconds and nothing is downloaded.
- **Without Go:** the prebuilt binary for your version is downloaded (about 7 MB) and its SHA-256 checksum is verified before it is installed.

### Linux

```sh
git clone https://github.com/AhmedAlaa27/go-mgrep.git
cd go-mgrep
./install.sh
```

The installer puts mgrep in `~/.local/bin`. If that folder isn't in your `PATH`, the installer prints the line to add to your shell config. To install somewhere else, set `MGREP_INSTALL_DIR`:

```sh
MGREP_INSTALL_DIR=/opt/bin ./install.sh
```

### Windows (PowerShell)

```powershell
git clone https://github.com/AhmedAlaa27/go-mgrep.git
cd go-mgrep
powershell -ExecutionPolicy Bypass -File install.ps1
```

The installer puts mgrep in `%LOCALAPPDATA%\Programs\mgrep` and adds that folder to your user `PATH`; no admin rights are needed. Open a new terminal afterwards.

`-ExecutionPolicy Bypass` lets this one script run without changing your system's policy. Windows blocks local `.ps1` scripts by default.

### With `go install`

If you have Go and don't need the installer:

```sh
go install github.com/AhmedAlaa27/go-mgrep/mgrep@latest
```

## Usage

```text
mgrep [-v] search_string search_dir
mgrep -version
```

| Option | Description |
| --- | --- |
| `search_string` | Text to search for. Case-sensitive. Must not be empty. |
| `search_dir` | Directory to search recursively. A single file also works. |
| `-v` | Log pipeline activity (walker, workers, shutdown) to stderr, with timestamps. |
| `-version` | Print the installed version. |

Flags must come before the search string. To search for text that starts with `-`, put `--` first: `mgrep -- -flag src`.

### Examples

```sh
mgrep TODO .                          # every TODO under the current directory
mgrep "func main" ~/code 2>/dev/null  # matches only, no errors or summary
mgrep error app.log                   # search a single file
mgrep -v gopher testdata              # watch the workers in action
```

Errors don't stop the search. For example, an unreadable directory is reported and the search carries on:

```text
open /root/secret: permission denied
```

## Updating

When a newer release is available, mgrep prints a notice after a search:

```text
mgrep v0.2.0 is available (you have v0.1.0). Update: git pull, then re-run the install script.
```

The installer also checks: if your clone is behind the latest release, it offers to run `git pull` for you.

The version check contacts the GitHub API at most once every 24 hours and caches the result (`~/.cache/mgrep` on Linux, `%LOCALAPPDATA%\mgrep` on Windows). To turn it off, set:

```sh
export MGREP_NO_UPDATE_CHECK=1
```

## Uninstall

```sh
./install.sh --uninstall                                       # Linux
powershell -ExecutionPolicy Bypass -File install.ps1 -Uninstall  # Windows
```

## How it works

mgrep is a three-stage pipeline connected by channels. A `context` cancelled by Ctrl+C reaches every stage.

```text
             ctx (Ctrl+C)
                 │
                 ▼
 worklist.Walk ──entries──▶ worker.Pool (N workers) ──results──▶ main (print)
 1 goroutine                 WaitGroup + closer goroutine
 recursive walk
```

| Stage | Package | Role |
| --- | --- | --- |
| Walker | [`worklist`](worklist/worklist.go) | A generator: one goroutine walks the tree and streams file paths over a buffered channel. |
| Workers | [`worker`](worker/worker.go) | N goroutines search files line by line and send matches. A closer goroutine waits for all of them (`sync.WaitGroup`) and then closes `results`. |
| Printer | [`mgrep`](mgrep/main.go) | The only goroutine that writes to stdout, so output lines never interleave. |
| Update check | [`update`](update/update.go) | Runs in its own goroutine alongside the search, with a cached result and a 1 s timeout. |

Each channel is closed only by its sender. Every blocking send also waits on `ctx.Done()`, so no goroutine can be left blocked after an interrupt.

## Development

```sh
go build ./...                                 # build
go vet ./...                                   # static checks
go test -race ./...                            # tests with the race detector
go run ./mgrep -v gopher testdata              # run against the fixture tree
```

[`testdata/`](testdata) contains nested directories, a binary file, symlinks (including a loop) and 30 small files for watching the workers interleave.

### Releasing

Releases use [semantic versioning](https://semver.org). Pushing a version tag triggers the [release workflow](.github/workflows/release.yml). It builds `linux/amd64` and `windows/amd64` binaries, writes `checksums.txt` and publishes a GitHub release:

```sh
git tag v0.2.0
git push origin v0.2.0
```

Every push to `main` runs [CI](.github/workflows/ci.yml): formatting, vet, race tests and a Windows build.
