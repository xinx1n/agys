# agys User Guide

> **English** | [简体中文](GUIDE.zh-CN.md)

This guide covers all TUI interactions, workflows, keybindings, inline search syntax, non-interactive CLI subcommands, and configuration options for `agys`.

---

## Table of Contents
- [1. Overview & Architecture](#1-overview--architecture)
- [2. Dual Views & Section Tabs](#2-dual-views--section-tabs)
- [3. Search, Inline Syntax & FTS5 Full-Text](#3-search-inline-syntax--fts5-full-text)
- [4. Sections & Tags](#4-sections--tags)
- [5. Changing Session Directory & Recovery (`d` / `rollback`)](#5-changing-session-directory--recovery-d--rollback)
- [6. Session Actions, Sync & Maintenance](#6-session-actions-sync--maintenance)
- [7. Complete Keybindings Reference](#7-complete-keybindings-reference)
- [8. Non-Interactive CLI Subcommands](#8-non-interactive-cli-subcommands)
- [9. Configuration, Language & Local Storage](#9-configuration-language--local-storage)

---

## 1. Overview & Architecture

`agys` reads Antigravity CLI (`agy`) and Desktop (`~/.gemini/antigravity/`) metadata (`conversation_summaries.db`, `annotations/*.pbtxt`, `conversations/*.db`) while automatically filtering out internal subagents, and keeps all user annotations in its own SQLite sidecar (`~/.config/agys/meta.db`) and `~/.config/agys/config.toml`:
- **Safe by default**: Daily browsing, tagging, pinning, aliasing, and filtering never write to `agy` files.
- **Explicit write-back when desired**: Native `agy` storage is only modified when you confirm updating a session's directory (`d`), moving a Desktop project (`P`), native rename (`R` / `agys rename`), or maintenance (`x` compact/delete).
- **Automatic language detection**: Detects English or Simplified Chinese from `--lang`, `AGYS_LANG`, `config.toml`, POSIX `LC_*`/`LANG`, and macOS `AppleLanguages` (even when terminal `LANG` is neutral `C.UTF-8`).

---

## 2. Dual Views & Section Tabs

- **Top Section Tabs**: Switch with `1`..`9`, `Tab` / `Shift+Tab`, or mouse click (`All` / `Work` / `Personal` / `Temp` / ... / `Unassigned`).
- **Projects View (default)**: Aggregates sessions by workspace directory, prioritizing the current terminal directory's project group first (`current` badge), keeping pinned groups up front and `(No workspace)` last. Group headers show the folder name, section dot, parent directory, and session count (`N`). Archived sessions display an `Archived` badge in both the list and inspector (Desktop inspector also shows the `Project` row).
  - `Space` or `Enter` on a group header folds/unfolds it.
  - `z` / `Z` folds / unfolds all groups and persists state in `meta.db`.
  - `←` / `h` on a child session jumps up to its parent group header.
- **Timeline View (`m` / `M`)**: Flat chronological cards with workspace path, tags, and `Moved` indicator.
- **Detail Inspector (`v`)**: Toggle the right-hand inspector pane anytime (or hide it on narrow terminals).

---

## 3. Search, Inline Syntax & FTS5 Full-Text

Press `/` to focus the search bar (supports hardware-cursor IME tracking for CJK input and both `/` and full-width `、` / `／`), or `Ctrl+F` to toggle SQLite FTS5 full-text search across conversation bodies.

### Inline Search Tokens
Tokens can be freely combined with spaces:

| Syntax | Meaning | Example |
| :--- | :--- | :--- |
| `#<tag>` | Filter by tag | `#backend #urgent` |
| `@<path>` | Substring match on workspace path | `@acme-api` |
| `sec:<id>` / `section:<id>` | Filter by section ID or `unassigned` | `sec:work` |
| `<24h` / `<7d` / `>30d` / `today` | Filter by last modified time window | `<7d` |
| `ft:<term>` | Force FTS5 full-text search on term | `ft:idempotency` |
| Free text | Fuzzy match across title, path, tags, note, ID | `webhook` |

### Search Autocomplete & Filter Drawer (`f`)
- Typing `#`, `@`, or `sec:` pops up live suggestions (`↑`/`↓` to pick, `Tab` or `Enter` to complete).
- Press `f` to open the Filter Drawer (draft mode): `Space` toggles `Pinned only`, `Running only`, `Missing directory only`, `Desktop sessions (a to switch)`, `Show empty (0-step) sessions`, time windows (`←`/`→`), **Archive Status** (`All` / `Active` / `Archived`, via `Space` or `←`/`→`, reflected as search-bar chips), and tags (`r` resets draft filters). Press `Enter` to apply & close, or `Esc`/`q`/`f` to cancel and discard changes.

---

## 4. Sections & Tags

Press `g` on any session or group header to open **Assign & Manage Sections**:
1. **Assign Current Session**: Override a single session to a section, `Unassigned`, or clear the override to follow directory rules.
2. **Auto-classify by Dir**: Append `<dir>/**` to a section's `match_paths` glob rules in `config.toml`.
3. **Manage Sections**: Create a new section (`+ New Section...` with name, optional slug ID, color swatch, and optional dir rule) or delete an existing section (`✕ Delete Section...`).

Press `t` on a session to toggle existing tags or create new `#tags`.

---

## 5. Changing Session Directory & Recovery (`d` / `rollback`)

When a project folder is renamed or moved on disk, `agys` flags it with `✗ Directory missing` and lets you update the session's recorded directory via `d`:
- **Type & Complete**: Automatically probes nearby sibling folders on disk (`Nearby`), supports `Tab` filesystem completion (`On Disk`), and lists existing project directories (`Project`, automatically excluding missing paths).
- **Action 1 — Update directory directly (Recommended)**: Updates the recorded workspace path for `IDLE` CLI or Desktop sessions across `conversations/<id>.db`, `conversation_summaries.db`, and `jetbox_summaries_proto.pb` / `agyhub_summaries_proto.pb` without moving disk folders or creating duplicate forked sessions (`RUNNING` sessions are blocked). For Desktop sessions, it also resolves or creates the matching `~/.gemini/config/projects/<uuid>.json` and updates `project_id` (reopen Antigravity App to refresh). Relocating a session automatically cascades to its child subagents and `conversation_parents` side-question threads (and batch group relocation also includes same-directory orphan `self` subagents). Every touched file (and any newly created project JSON) is snapshotted to `~/.config/agys/backups/<backup-id>/` first and restorable via `agys rollback <backup-id>` or `agys rollback --latest`.
- **Action 2 — Map in `agys` only**: Keeps `agy` / Desktop files untouched (on CLI, passes `--add-dir <target>` when resuming; on Desktop, regroups in `agys` only).
- **Batch Update**: Pressing `d` on a project group header updates the directory for all sessions in that group (matching the active CLI/Desktop mode) at once.
- **Move Desktop Project (`P`, Desktop mode only)**: Pressing `P` (`Shift+P`) on a Desktop session or project group header binds/moves it to any existing Desktop project (including multi-folder projects) or detaches it (`outside-of-project`). Missing ghost projects are filtered out, child subagents/side-question threads cascade automatically, and pre-edit snapshots are saved to `~/.config/agys/backups/` for `agys rollback`.
  > **Tip**: Before running `d` or `P` on **Desktop sessions**, quit Antigravity Desktop first (or restart it immediately after) so in-memory caches do not overwrite the updated files.

---

## 6. Session Actions, Sync & Maintenance

- **Resume & Copy**:
  - `Enter` on a session: in CLI mode, launches `agy --resume <id>` in the target directory (with `eval "$(agys config shell-init)"`, exiting `agy` leaves your parent shell in that directory); in Desktop mode, copies the session title and opens Antigravity App.
  - `y` / `Y`: copy workspace path (`Y` lets you pick when a session has multiple paths).
  - `c` / `C`: copy `cd '<path>'` / copy `agy --resume <id>` (in Desktop mode, copies the session ID).
  - `o`: open directory in Finder (or `open_command`).
- **Pin, Rename & Notes**: `p` toggles pin, `R` opens Rename/Alias (prefilled with current title; updates native CLI or Desktop title by default, or press `Tab` to set an `agys`-only display alias; supports native mouse text selection & copy), `n` / `N` edits session note.
- **Sort Picker (`s` / `S`)**: Press `s` to open the Sort modal (`1`..`4` for Modified / User Input / Disk Size / Step Count, `←`/`→`/`Space` for Desc/Asc) or `S` to flip the current direction immediately. Both field and direction persist in `meta.db`.
- **Auto-Sync & Refresh (`r`)**: Polls lightweight file fingerprints every 2 seconds to detect external renames/new sessions; press `r` to refresh immediately (also triggers a throttled official `agy usage --json` quota refresh).
- **Model Quota Overview (`u`)**: Shows a compact Gemini remaining-quota pill in the top-right (auto-shortening on narrow terminals). Press `u` or click the pill to view all model groups with progress bars and local reset times; press `r` inside the modal to force a refresh. Disable via `show_usage = false` in `config.toml`.
- **Maintenance (`x`)**: Compact (`agy conversations compact -y <id>`) or permanently delete (`agy conversations clean -y <id>` with confirmation; disabled in Desktop mode).

---

## 7. Complete Keybindings Reference

### Navigation & Views
| Key | Action |
| :--- | :--- |
| `↑`/`↓` or `j`/`k` | Move selection (mouse click & wheel supported) |
| `Home` / `G` (`End`) | Jump to top / bottom |
| `Ctrl+u` (`PgUp`) / `Ctrl+d` (`PgDn`) | Half page up / down |
| `1`..`9` / `Tab` / `Shift+Tab` | Switch section tabs |
| `m` / `M` | Toggle Projects ↔ Timeline view |
| `z` / `Z` | Fold all / unfold all project groups |
| `Space` / `Enter` (on group) | Fold or unfold current project group |
| `←`/`h` and `→`/`l` | Jump to parent group from session; fold/unfold on group |
| `v` | Toggle right detail inspector pane |
| `s` / `S` / `a` / `r` / `u` | Sort modal / flip asc-desc / switch `CLI` ↔ `Desktop` / refresh / model quota overview |
| `?` / `q` (`Ctrl+c`) | Open cheatsheet (supports full-width `？`) / quit |

### Search & Filter
| Key | Action |
| :--- | :--- |
| `/` | Focus search bar (supports `、` / `／` in Chinese IME) |
| `Ctrl+F` | Toggle FTS5 conversation body full-text search |
| `Ctrl+L` | Clear search query and all active filters |
| `f` | Open Advanced Filter drawer |
| `↑`/`↓` (`Ctrl+P`/`N`) in search | Select autocomplete suggestion |
| `Tab` / `Enter` in search | Complete suggestion (`Enter` again finishes search) |
| `Esc` in search | Blur search bar (keeps active results) |

### Session & Project Actions
| Key | Action |
| :--- | :--- |
| `Enter` (on session) | CLI: `cd` and `agy --resume <id>` · Desktop: copy title & open Antigravity App |
| `y` / `Y` | Copy active path / pick from multiple workspace paths |
| `c` / `C` | Copy `cd '<path>'` / copy `agy --resume <id>` (Desktop: session ID) |
| `o` | Open project directory |
| `t` | Manage session tags |
| `g` | Assign or manage sections |
| `d` | Change session directory / map in `agys` only / batch update |
| `p` / `P` | Pin / move or detach Desktop project (Desktop only, supports batch on group) |
| `R` / `n` (`N`) | Rename (native `agy` or alias) / edit note |
| `x` | Compact or permanently delete session |

---

## 8. Non-Interactive CLI Subcommands

```bash
agys [--desktop] [-s <section-id>] [--lang auto|en|zh] [--dir-file <path>]
```

### `agys ls` (alias `list`)
```bash
agys ls [-s <section-id>] [--tag <tag>] [-q <query>] [--desktop] [--sort modified|user|size|steps] [--asc] [--limit N] [--json]
```
> `--json` includes `"archived": true` for archived sessions.

### `agys search <query>`
```bash
agys search <query> [--limit 50] [--desktop] [--json]
```

### `agys path <id-prefix>`
```bash
agys path <id-prefix> [--copy]
```

### `agys rename <id-prefix> <new-title>`
```bash
agys rename <id-prefix> "New Conversation Title"   # supports both CLI and Desktop session IDs
```

### `agys tag`
```bash
agys tag ls
agys tag add <id-prefix> <tag>
agys tag rm <id-prefix> <tag>
```

### `agys section` (alias `sections`)
```bash
agys section ls
agys section add <name> [--id <id>] [--color <#hex>] [--path <glob>...]
agys section rm <id>
```

### `agys rollback`
```bash
agys rollback               # list backups
agys rollback <backup-id>   # restore specific backup
agys rollback --latest      # restore latest backup
```

### `agys config`
```bash
agys config path            # print config.toml and meta.db paths
agys config init            # ensure default config.toml and meta.db exist
agys config shell-init      # print zsh cd-on-exit wrapper
```

### `agys version` / `--version`
```bash
agys --version              # print concise version
agys version                # print version, commit, and build timestamp
```

---

## 9. Configuration, Language & Local Storage

Default configuration directory is `~/.config/agys/` (overridable via `AGYS_CONFIG_DIR`):
- `config.toml`: language preference (`language = "auto" | "en" | "zh"`), sections & path glob rules, `default_source` (`"cli"` or `"desktop"`), `open_command`.
- `meta.db`: SQLite sidecar storing tags, notes, aliases, pins, section overrides, logical directory overrides, and TUI state (collapsed groups, view mode, sort field/direction).
- `backups/`: automatic snapshots and `manifest.json` created before updating `agy` directories (`d`) or Desktop projects (`P`).

### Read/Write Boundaries & Platforms
- **Read-only by default**: Browsing, searching, and background sync open `~/.gemini/antigravity-cli/` and `~/.gemini/antigravity/` with SQLite read-only mode (`mode=ro` + `_query_only=1`).
- **Explicit writes only**: Native files are only modified when you explicitly trigger `d` direct directory update or `P` Desktop project move (pre-edit snapshot backup), `R` native rename (transaction + atomic write, or press `Tab` for `agys`-only alias), or `x` (CLI only, delegates to `agy conversations compact / clean`).
- **Supported platforms**: macOS (`arm64` / `amd64`) and Linux (`amd64` / `arm64`); Windows is not currently supported.

Example `config.toml`:
```toml
language = "auto" # "auto" | "en" | "zh" (also overridable via --lang or AGYS_LANG)
default_source = "cli"
cli_home = "~/.gemini/antigravity-cli"
app_home = "~/.gemini/antigravity"
open_command = ""
show_usage = true

[[sections]]
  id = "work"
  name = "Work"
  color = "#60A5FA"
  match_paths = ["~/work/**"]

[[sections]]
  id = "personal"
  name = "Personal"
  color = "#34D399"
  match_paths = ["~/projects/**", "~/.config/**"]
```
