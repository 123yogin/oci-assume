# oci-assume

Switch Oracle Cloud Infrastructure CLI profiles in your shell and keep session tokens refreshed automatically in the background.

[![CI](https://github.com/123yogin/oci-assume/actions/workflows/ci.yml/badge.svg)](https://github.com/123yogin/oci-assume/actions/workflows/ci.yml)
[![E2E](https://github.com/123yogin/oci-assume/actions/workflows/e2e.yml/badge.svg)](https://github.com/123yogin/oci-assume/actions/workflows/e2e.yml)
[![Release](https://github.com/123yogin/oci-assume/actions/workflows/release.yml/badge.svg)](https://github.com/123yogin/oci-assume/actions/workflows/release.yml)
[![Release Version](https://img.shields.io/github/v/release/123yogin/oci-assume)](https://github.com/123yogin/oci-assume/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## Features

- **Interactive profile and region picker**: Fuzzy-filter OCI config profiles and override regions (`-r` / `-R`) with built-in commercial region candidates and `+ New profile` onboarding (`internal/picker`, `internal/regions`, `internal/cli/assume.go`).
- **Safe parent-shell integration**: Generates static shell hooks (`oci-assume init`) for `zsh`, `bash`, `fish`, and PowerShell (`pwsh`) that evaluate `export` / `unset` statements in the current shell only when `OCI_ASSUME_EVAL=1` and the binary exits `0` (`internal/shell`, `internal/cli/root.go`).
- **Proactive session refresh and browser login**: Parses JWT `exp` and `sess_exp` claims locally without touching private keys, refreshes sessions via `oci session refresh` before expiry (default `10m` threshold), and falls back to `oci session authenticate` in interactive terminals (`internal/ensure`, `internal/token`, `internal/ocicli`).
- **Cross-platform background scheduler and self-healing**: Installs a 30-minute background refresh job using `launchd` (macOS), `systemd --user` timers with `crontab` fallback (Linux), or Windows Task Scheduler via the windowless `oci-assume-bg.exe` binary (`cmd/oci-assume-bg`), and automatically repairs missing consented jobs (`internal/refresher`, `internal/setup/selfheal.go`).
- **Desktop notifications**: Alerts users via `osascript` (macOS), `notify-send` (Linux), or PowerShell toast notifications (Windows) when a session expires or reaches its hard session limit within 45 minutes, throttled per profile (`internal/notify`, `internal/cli/refresh.go`).
- **Zero-subprocess shell prompt segment**: `oci-assume prompt` reads the config and token locally with zero network or `oci` subprocess calls, supports `--json`, and optionally triggers a rate-limited detached refresh with `--tick` (`internal/cli/prompt.go`, `internal/cli/tick.go`).
- **Guided setup, diagnostics, and clean removal**: `oci-assume setup` automates CLI checks, atomic shell startup edits, scheduler installation, and initial login (`--dry-run` and `--yes` supported); `oci-assume doctor` verifies permissions (`0600` on Unix), hooks, receipts, and scheduler state; `oci-assume uninstall [--purge]` cleanly reverts setup changes (`internal/setup`, `internal/cli/doctor.go`).
- **Concurrency locking and security boundaries**: Uses per-profile advisory file locks (`gofrs/flock`), rejects group/world-readable token or key files on Unix, makes no direct network calls or telemetry, and ships keyless Cosign-signed releases with SBOMs and SHA-256 checksums (`internal/lock`, `.goreleaser.yaml`, `SECURITY.md`).

## Tech Stack

- **Language**: Go `1.27` (`go.mod`)
- **CLI & Terminal UI**: `github.com/spf13/cobra`, `github.com/sahilm/fuzzy`, `github.com/charmbracelet/x/ansi`, `golang.org/x/term`, `golang.org/x/sys`
- **Concurrency & Testing**: `github.com/gofrs/flock` (advisory file locking), `github.com/creack/pty` (PTY terminal tests)
- **External CLI Integration**: Oracle Cloud Infrastructure CLI (`oci`) for `session refresh` and `session authenticate`
- **Supported Shells & Schedulers**: `zsh`, `bash`, `fish`, `pwsh`; `launchd`, `systemd`, `cron`, Windows Task Scheduler (`schtasks`)
- **Build, CI & Supply Chain**: `Makefile`, GoReleaser v2, Cosign, Syft (SBOM), `golangci-lint` v2, `govulncheck`, Docker (multi-shell integration container)

## Architecture

```mermaid
flowchart TD
    Shell["Shell Hook - zsh, bash, fish, pwsh"] -->|OCI_ASSUME_EVAL=1| CLI["cmd/oci-assume CLI"]
    CLI -->|Interactive filter| Picker["internal/picker and internal/regions"]
    CLI -->|Read profiles| Config["internal/ociconfig - OCI config"]
    CLI -->|Read JWT exp and sess_exp| Token["internal/token - session token"]
    CLI -->|Acquire profile lock| Lock["internal/lock - flock"]
    CLI -->|Validate, refresh, or login| Ensure["internal/ensure state machine"]
    Ensure -->|Exec oci session| OCICLI["internal/ocicli - oci binary"]
    CLI -->|Emit shell exports| Shell
    CLI -->|Record timestamps and results| State["internal/state - state.json"]
    Scheduler["OS Scheduler - launchd, systemd, cron, Task Scheduler"] -->|Every 30m| BgRefresh["refresh --all --background"]
    BgRefresh --> Ensure
    BgRefresh -->|Expired or ending soon| Notify["internal/notify - desktop alert"]
    Prompt["Prompt Helper - prompt --tick"] -->|Read-only check and detached tick| Token
```

## Project Structure

```text
.
├── cmd/
│   ├── oci-assume/          # Main CLI entrypoint
│   └── oci-assume-bg/       # Windowless background wrapper for Windows Task Scheduler
├── internal/
│   ├── cli/                 # Cobra commands: assume, status, refresh, login, prompt, setup, doctor, daemon, init, uninstall
│   ├── ensure/              # Session validation, refresh, and browser login state machine
│   ├── lock/                # Per-profile advisory file locks
│   ├── notify/              # OS-native desktop notification dispatchers
│   ├── ocicli/              # Subprocess wrapper around the official oci binary
│   ├── ociconfig/           # Read-only parser for ~/.oci/config
│   ├── picker/              # Interactive fuzzy profile and region TUI picker
│   ├── procattr/            # OS-specific child process attributes
│   ├── refresher/           # Scheduler backends (launchd, systemd, cron, schtasks) and templates
│   ├── regions/             # Built-in OCI commercial region list and merging
│   ├── setup/               # Idempotent onboarding, receipt tracking, and self-heal logic
│   ├── shell/               # Embedded shell hooks (zsh, bash, fish, pwsh), export formatting, and prompt formatting
│   ├── state/               # Atomic persistence for state.json
│   ├── token/               # Read-only JWT expiry parser and Unix permission checks
│   └── testutil/            # Fake oci binary and test helpers
├── docs/                    # Architecture, prompt integration, limits, and demo.gif
├── packaging/               # Linux deb/rpm post-install script
├── test/                    # E2E, installer, and Dockerized multi-shell integration tests
├── .github/workflows/       # ci.yml, e2e.yml, and release.yml
├── install.sh               # Checksum-verified macOS/Linux installer
├── install.ps1              # Checksum-verified Windows PowerShell installer
├── Makefile                 # Local build and test targets
├── go.mod                   # Go module and dependency manifest
└── .goreleaser.yaml         # Cross-platform build, signing, SBOM, and package config
```

## Run Locally

### Install a Release or Build from Source

```sh
# macOS / Linux installer (downloads release, verifies SHA-256 checksum, runs setup)
curl -fsSL https://raw.githubusercontent.com/123yogin/oci-assume/main/install.sh | sh

# Homebrew (macOS)
brew install --cask 123yogin/tap/oci-assume

# Go install
go install github.com/123yogin/oci-assume/cmd/oci-assume@latest

# Build from a local clone
make build
```

Windows (PowerShell, no admin required):

```powershell
irm https://raw.githubusercontent.com/123yogin/oci-assume/main/install.ps1 | iex
```

### Everyday Commands

```sh
./oci-assume setup                     # Guided setup: OCI CLI check, shell hook, background job, first login
./oci-assume setup --dry-run           # Preview setup changes without modifying files
./oci-assume doctor                    # Verify OCI CLI, config, 0600 permissions, hook, receipt, and scheduler
./oci-assume status                    # List profiles, regions, and token/session expiry (--json supported)
./oci-assume                           # Launch interactive profile and region picker (requires shell hook)
./oci-assume dev -r us-phoenix-1       # Assume profile 'dev' with an exported region override
./oci-assume --unset                   # Clear OCI_CLI_PROFILE, OCI_CLI_AUTH, and OCI_CLI_REGION
./oci-assume refresh --all             # Refresh sessions assumed in the last 24 hours
./oci-assume daemon status             # Check background refresh scheduler status
./oci-assume uninstall --purge         # Remove shell hook, scheduler job, receipt, and state directory
```

Without installing the shell hook, evaluate exports explicitly for your shell:

```sh
eval "$(./oci-assume --shell bash dev)"
```

### Run Tests and Linters

```sh
make test                              # Run all Go unit tests with race detector (go test ./... -race)
make shell-test                        # Run zsh, bash, fish, and pwsh integration tests in Docker
make install-test                      # Test install.sh checksum and setup handoff locally
pwsh -NoProfile -File test/install/test.ps1   # Test install.ps1 on PowerShell (or: make install-test-ps)
golangci-lint run                      # Optional local lint check using .golangci.yml
```

### Environment Variables

No `.env` file is required. Optional overrides read at runtime:

| Variable | Purpose | Example |
|---|---|---|
| `OCI_CLI_CONFIG_FILE` | Path to OCI config file (default `~/.oci/config`) | `/path/to/oci/config` |
| `OCI_ASSUME_OCI_BIN` | Explicit path to the `oci` CLI binary | `/usr/local/bin/oci` |
| `OCI_ASSUME_STATE_DIR` | Override state and lock directory | `/path/to/oci-assume-state` |
| `OCI_ASSUME_THRESHOLD` | Refresh threshold duration (default `10m`) | `15m` |
| `OCI_ASSUME_INSTALL_DIR` | Target directory for `install.sh` / `install.ps1` | `/path/to/bin` |
| `OCI_ASSUME_VERSION` | Release tag override for `install.ps1` | `v1.2.0` |
| `OCI_ASSUME_NO_SETUP` | Set non-empty to skip `setup` after `install.sh` / `install.ps1` | `1` |
| `OCI_ASSUME_YES` | Set non-empty to pass `--yes` from `install.ps1` | `1` |

Runtime shell variables managed by the hook and CLI: `OCI_CLI_PROFILE`, `OCI_CLI_AUTH`, `OCI_CLI_REGION`, `OCI_ASSUME_EVAL`, and `OCI_ASSUME_SHELL`.

## Screenshots

![oci-assume demo: pick a profile, refresh without a browser, and switch region](docs/demo.gif)

## License

Apache-2.0 — see [LICENSE](LICENSE).

---

**Further documentation**: [How it works](docs/how-it-works.md) · [Shell prompt snippets](docs/prompt.md) · [Limits & edge cases](docs/limits.md) · [Security policy](SECURITY.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

Built by [Yogin Parmar](https://github.com/123yogin), who also builds [DailyBudget](https://dailybudget.dpdns.org).
