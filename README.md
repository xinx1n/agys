<div align="center">

# agys

**Terminal Session Manager (TUI & CLI) for [Antigravity CLI (`agy`) & Desktop](https://antigravity.google)**

Fast fuzzy & FTS5 search, project grouping, sections & tags, and safe session directory recovery — right in your terminal.

[![macOS](https://img.shields.io/badge/macOS-black?logo=apple)](#supported-platforms)
[![Linux](https://img.shields.io/badge/Linux-FCC624?logo=linux&logoColor=black)](#supported-platforms)
[![Arch](https://img.shields.io/badge/Arch-arm64%20%7C%20amd64-475569)](#supported-platforms)
[![Release](https://img.shields.io/github/v/release/xinx1n/agys?color=2563EB)](https://github.com/xinx1n/agys/releases)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

**English** | [简体中文](README.zh-CN.md)

[Features](#key-features) · [Install](#installation--upgrades) · [Keybindings](#keybindings-cheatsheet) · [Safety](#how-it-works--data-safety) · [Full Guide](docs/GUIDE.md)

</div>

![agys main preview (Project-grouped view & Session Inspector)](docs/images/en/overview.png)

## Key Features

- **Project-Grouped & Timeline Views**: Automatically groups sessions by workspace directory with persistent fold states (prioritizing the current terminal directory's project group first with a `current` badge), or press `m` to toggle a chronological timeline.
- **CLI ↔ Desktop Switching (`a`) & Subagent Filtering**: Press `a` (or pass `--desktop`) to switch cleanly between Antigravity CLI and Antigravity Desktop sessions with internal subagents filtered out. Desktop mode supports FTS5 search, tags/sections/notes, native rename (`R`), direct directory relocation (`d`), moving/detaching Desktop projects (`P`, including multi-folder projects), and archived status display/filtering (`f`).
- **Sections + Tags Organization**: Auto-classify `Work / Personal / Temp` in `~/.config/agys/config.toml` via path globs, create/delete sections in-TUI (`g`), and add freeform tags (`t`).
- **Smart Search & FTS5 Full-Text**: Instant fuzzy search with inline syntax (`#tag`, `@path`, `sec:section`, `ft:body`) and `Tab` autocomplete, plus `Ctrl+F` to toggle SQLite FTS5 conversation body search.
- **Safe Session Directory Updates & Backup Rollback**: When a folder is renamed or moved, press `d` to auto-detect nearby sibling folders with `Tab` disk completion (excluding missing paths from existing project candidates). Update `IDLE` CLI or Desktop sessions' recorded directory directly—without moving disk folders, syncing Desktop project configs in `~/.gemini/config/projects/`, cascading to child subagents/side-question threads, backed up to `~/.config/agys/backups/` beforehand and restorable via `agys rollback`—or map it in `agys` only with zero writes to `agy`.
- **Official Model Quota Overview (`u`)**: Shows a compact Gemini remaining-quota pill in the top-right (`u Gemini 84%/42%`, auto-shortening on narrow windows); press `u` (or click the pill) to view all model groups with progress bars and local reset times. Powered strictly by the official `agy usage --json` CLI and cached in `meta.db` (`show_usage = false` to disable).
- **Native UX & Bilingual (`en` / `zh`)**: Full keyboard + mouse support, hardware-cursor IME tracking, 2s background sync, one-key copy/resume, and automatic English/Chinese detection (overridable via `--lang`, `AGYS_LANG`, or `config.toml`).

## Installation & Upgrades

> Requires `agy` CLI. Windows is not currently supported.

### 1. Homebrew (macOS / Linux recommended)
```bash
# Install
brew install xinx1n/tap/agys

# Upgrade
brew upgrade agys
```

### 2. One-Line Installer (No Go / Homebrew required)
Downloads the latest prebuilt binary from GitHub Releases, verifies its SHA256 checksum, and installs to `~/.local/bin/agys` (re-run the same command to upgrade):
```bash
curl -fsSL https://raw.githubusercontent.com/xinx1n/agys/master/scripts/install.sh | sh
```

### 3. `go install` (Go developers)
```bash
go install github.com/xinx1n/agys/cmd/agys@latest
```

### 4. Build from Source
```bash
git clone https://github.com/xinx1n/agys.git
cd agys
make install   # installs to ~/.local/bin/agys
```

Check installed version:
```bash
agys --version
```

Optionally add to `~/.zshrc` so resuming a session immediately updates your shell & terminal tab directory (and keeps it there after exiting `agy`):
```zsh
eval "$(agys config shell-init)"
```

## Keybindings Cheatsheet

| Key | Action |
| :--- | :--- |
| `Enter` | CLI: `cd` into workspace and run `agy --resume` · Desktop: copy title & open Antigravity App (on header: fold/unfold) |
| `m` / `z` / `a` | Toggle Projects ↔ Timeline view / fold or unfold all / switch `CLI` ↔ `Desktop` |
| `/` / `Ctrl+F` | Live fuzzy search (`Tab` completes `#`/`@`/`sec:`) / toggle FTS5 body search |
| `f` / `s` / `S` / `v` | Filter drawer (`Space` toggle, `←/→` time & archive, `Enter` apply, `Esc` cancel) / sort picker / flip sort order / toggle detail pane |
| `y` / `c` / `o` | Copy workspace path / copy `cd '<path>'` / open directory in Finder |
| `t` / `g` / `d` | Manage tags / assign, create, or delete sections / change session directory or map in `agys` |
| `p` / `P` / `R` / `n` / `x` | Pin / move Desktop project (Desktop only) / rename conversation (native `agy` title or alias) / edit note / compact or delete |
| `r` / `u` / `?` / `q` | Refresh session list & quota / model quota overview / open full cheatsheet / quit |

> For the complete keybinding table, inline search syntax, directory update internals, CLI subcommands, and configuration reference, see: 👉 **[Full User Guide (docs/GUIDE.md)](docs/GUIDE.md)**

## UI Previews

### FTS5 Full-Text Search & Snippet Highlighting (`Ctrl+F`)
![FTS5 full-text search preview](docs/images/en/search-fts.png)

### Change Session Directory & Nearby Folder Detection (`d`)
![Change session directory preview](docs/images/en/relocate.png)

### Model Quota Overview (`u`)
![Model quota overview preview](docs/images/en/usage.png)

## How It Works & Data Safety

| Operation | Data Location | Effect on Native `agy` Data | Safety Mechanism |
| :--- | :--- | :--- | :--- |
| **Browse / Search / Sync / Tags / Sections / Notes / Map-only** | Reads `~/.gemini/antigravity-cli/` & `~/.gemini/antigravity/`, writes `~/.config/agys/meta.db` | **Strictly read-only** (SQLite `mode=ro` + `_query_only=1`), zero writes | Isolated sidecar store; delete `~/.config/agys/` to uninstall cleanly |
| **Model Quota (`u`)** | Calls official `agy usage --json`, caches in `meta.db` | **Read-only**; never touches credentials or private endpoints | Zero tokens consumed; falls back to official `agy -p /usage` on older CLIs |
| **Compact / Delete (`x`)** | Delegates to official `agy` CLI (disabled on Desktop) | Runs `agy conversations compact / clean` | Uses official commands (double-confirm delete; `agy` manages compact backups) |
| **Native Rename (`R` / `agys rename`)** | `annotations/*.pbtxt`, index DB & summary cache (`jetbox_summaries_proto.pb` / `agyhub_summaries_proto.pb`) | Updates session title (or press `Tab` for `agys`-only alias, zero writes) | SQLite transaction + atomic temp-file replacement |
| **Direct Directory (`d`) / Desktop Project (`P`)** | `IDLE` CLI & Desktop session DBs, index DB, and Desktop project JSON | Replaces old workspace URI / project ID & cascades child subagents (`P` supports multi-folder project binding & detaching to `outside-of-project`); never moves disk folders | Blocks `RUNNING` sessions + full pre-edit snapshot in `~/.config/agys/backups/` for `agys rollback` |

> **Note**: Pre-edit snapshots from `d` / `P` include `agy`'s global index DB (`conversation_summaries.db`). If anything looks wrong, run `agys rollback` promptly so newer session index entries are not overwritten. Before running `d` or `P` on **Desktop sessions**, it is recommended to quit Antigravity Desktop first (or restart it immediately after) so in-memory caches do not overwrite the updated files. To keep `agy` files **100% untouched**, choose **Map in `agys` only** (`d`) and **Alias only** (`R`).

## Supported Platforms

- **macOS**: `arm64` (Apple Silicon) / `amd64` (Intel) — full support (`o` uses `open`; clipboard uses `pbcopy` + OSC 52).
- **Linux**: `amd64` / `arm64` — prebuilt binaries & Homebrew (`o` supports `open_command = "xdg-open"` in `config.toml`; clipboard uses OSC 52).
- **Windows**: Not currently supported.
