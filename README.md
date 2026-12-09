# agys — Terminal Session Manager for Antigravity CLI (`agy`)

> **English** | [简体中文](README.zh-CN.md)

`agys` is a fast terminal TUI & CLI session manager built for [`agy`](https://antigravity.google) CLI. It solves the friction of finding past conversations at scale, organizing sessions by project/work/personal buckets, and recovering broken workspace paths when project folders are renamed or moved.

![agys main preview (Project-grouped view & Session Inspector)](docs/images/en/overview.png)

## Key Features

- **Project-Grouped & Timeline Views**: Automatically groups sessions by workspace directory with persistent fold states, or press `m` to toggle a chronological timeline.
- **Sections + Tags Organization**: Auto-classify `Work / Personal / Temp` in `~/.config/agys/config.toml` via path globs, create/delete sections in-TUI (`g`), and add freeform tags (`t`).
- **Smart Search & FTS5 Full-Text**: Instant fuzzy search with inline syntax (`#tag`, `@path`, `sec:section`, `ft:body`) and `Tab` autocomplete, plus `Ctrl+F` to toggle SQLite FTS5 conversation body search.
- **Safe Session Directory Updates & Rollback**: When a folder is renamed or moved, press `d` to auto-detect nearby sibling folders with `Tab` disk completion, update the session's recorded `agy` directory directly with automatic backups (or map it in `agys` only), and revert anytime via `agys rollback`.
- **Native UX & Bilingual (`en` / `zh`)**: Full keyboard + mouse support, hardware-cursor IME tracking, 2s background sync, one-key copy/resume, and automatic English/Chinese detection (overridable via `--lang`, `AGYS_LANG`, or `config.toml`).

## Installation & Upgrades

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

Optionally add to `~/.zshrc` so exiting `agy` leaves your parent shell in the target project directory:
```zsh
eval "$(agys config shell-init)"
```

## Keybindings Cheatsheet

| Key | Action |
| :--- | :--- |
| `Enter` | `cd` into workspace and run `agy --resume` (on a project header: fold/unfold) |
| `m` / `z` | Toggle Projects ↔ Timeline view / fold or unfold all project groups |
| `/` / `Ctrl+F` | Live fuzzy search (`Tab` completes `#`/`@`/`sec:`) / toggle FTS5 body search |
| `f` / `s` / `S` / `v` | Filter drawer / sort picker (field + asc/desc) / flip sort order / toggle detail pane |
| `y` / `c` / `o` | Copy workspace path / copy `cd '<path>'` / open directory in Finder |
| `t` / `g` / `d` | Manage tags / assign, create, or delete sections / change session directory or map in `agys` |
| `p` / `R` / `n` / `x` | Pin / rename conversation (native `agy` title or alias) / edit note / compact or delete |
| `r` / `?` / `q` | Refresh session list / open full cheatsheet / quit |

> For the complete keybinding table, inline search syntax, directory update internals, CLI subcommands, and configuration reference, see: 👉 **[Full User Guide (docs/GUIDE.md)](docs/GUIDE.md)**

## UI Previews

### FTS5 Full-Text Search & Snippet Highlighting (`Ctrl+F`)
![FTS5 full-text search preview](docs/images/en/search-fts.png)

### Change Session Directory & Nearby Folder Detection (`d`)
![Change session directory preview](docs/images/en/relocate.png)

## Data Safety & Platform Support

- **Read-Only by Default**: Browsing and searching never modify `~/.gemini/antigravity-cli/`. Tags, notes, aliases, pins, section overrides, and `agys`-only directory mappings live in `~/.config/agys/`. Native files are only touched when you explicitly run `d` (updating `agy` directory directly, with mandatory pre-edit backups in `~/.config/agys/backups/`) or `x` (compact/delete via `agy`).
- **Platforms**: Supports macOS and Linux. Pressing `o` uses `open` on macOS; on Linux, set `open_command = "xdg-open"` in `config.toml`. Clipboard uses `pbcopy` with OSC 52 fallback.
