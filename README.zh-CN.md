<div align="center">

# agys

**专为 [Antigravity CLI (`agy`) 与 Desktop](https://antigravity.google) 打造的终端会话管理器**

项目目录分组、分区与标签整理、FTS5 全文检索、安全修改会话目录与备份回滚，一站式管理终端对话历史。

[![macOS](https://img.shields.io/badge/macOS-black?logo=apple)](#支持的系统与环境)
[![Linux](https://img.shields.io/badge/Linux-FCC624?logo=linux&logoColor=black)](#支持的系统与环境)
[![Arch](https://img.shields.io/badge/Arch-arm64%20%7C%20amd64-475569)](#支持的系统与环境)
[![Release](https://img.shields.io/github/v/release/xinx1n/agys?color=2563EB)](https://github.com/xinx1n/agys/releases)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

[English](README.md) | **简体中文**

[核心特性](#核心特性) · [安装与升级](#安装与升级) · [快捷键](#高频快捷键速查) · [数据安全](#工作机制与数据安全) · [完整手册](docs/GUIDE.zh-CN.md)

</div>

![agys 主界面预览（项目分组视图与会话详情）](docs/images/overview.png)

## 核心特性

- **项目目录汇集 & 时间线双视图**：默认按项目目录自动聚合并支持折叠状态持久化（启动时自动把当前终端目录所属项目置顶并标注 `当前`），按 `m` 一键切换时间线平铺。
- **CLI ↔ Desktop 切换（`a`）& Subagent 过滤**：按 `a`（或启动加 `--desktop`）在 Antigravity CLI 与 Desktop 会话之间严格切换，自动过滤内部 subagent；Desktop 模式支持 FTS5 正文检索、标签/分区/备注、原生重命名（`R`）、直接改目录（`d`）、移动或移出 Desktop 所属项目（`P`，支持多文件夹项目）以及归档状态展示与三态筛选（`f`）。
- **分区（Section）+ 标签（Tag）混合整理**：在 `~/.config/agys/config.toml` 用路径 Glob 规则自动归类「工作 / 个人 / 临时」，支持 TUI 内新建/删除分区（`g`）与自由标签（`t`）。
- **智能搜索与 FTS5 全文检索**：支持模糊搜索、行内语法（`#标签`、`@路径`、`sec:分区`、`ft:正文`）及 `Tab` 自动补全，支持 `Ctrl+F` 检索对话正文。
- **安全修改会话目录 & 备份回滚**：项目文件夹改名或移动后，按 `d` 可自动探测附近候选目录并 `Tab` 补全磁盘路径（自动过滤已不存在的「已有项目」目录）；支持直接更新 `IDLE` 状态 CLI 或 Desktop 会话的关联目录（不移动磁盘文件夹，Desktop 同步更新 `~/.gemini/config/projects/` 项目配置，并联动迁移子会话与侧边追问；写入前自动备份至 `~/.config/agys/backups/`，随时可用 `agys rollback` 还原），也支持零侵入地仅在 `agys` 内做逻辑映射。
- **官方模型配额概览（`u`）**：右上角常驻紧凑 Gemini 剩余额度胶囊（`u Gemini 84%/42%`，窄屏自动缩写），按 `u` 或点击胶囊展开全部模型组的进度条与本地重置倒计时；严格调用官方 `agy usage --json` 并缓存于 `meta.db`（可设 `show_usage = false` 关闭）。
- **多语言自动识别**：内置英文 / 简体中文双语界面，自动识别终端与 macOS 系统语言，并支持 `--lang en|zh`、`AGYS_LANG` 或 `config.toml` 的 `language` 字段手动锁定。

## 安装与升级

> 需本机已安装 `agy` CLI；暂不支持 Windows。

### 1. Homebrew（macOS / Linux 推荐）
```bash
# 安装
brew install xinx1n/tap/agys

# 升级
brew upgrade agys
```

### 2. 一键安装脚本（无需 Go / Homebrew）
下载 GitHub Release 对应架构预编译二进制并校验 SHA256，安装到 `~/.local/bin/agys`（升级只需重跑同一命令）：
```bash
curl -fsSL https://raw.githubusercontent.com/xinx1n/agys/master/scripts/install.sh | sh
```

### 3. `go install`（Go 开发者）
```bash
go install github.com/xinx1n/agys/cmd/agys@latest
```

### 4. 从源码编译
```bash
git clone https://github.com/xinx1n/agys.git
cd agys
make install   # 安装到 ~/.local/bin/agys
```

查看当前版本：
```bash
agys --version
```

可选在 `~/.zshrc` 中加入以下配置，使恢复会话时终端 Tab 路径立即切换到目标项目目录（退出 `agy` 后也保留在该目录）：
```zsh
eval "$(agys config shell-init)"
```

## 高频快捷键速查

| 按键 | 功能 |
| :--- | :--- |
| `Enter` | CLI：进入目录并恢复 `agy --resume` · Desktop：复制标题并唤起 Antigravity App（标题行按 `Enter`/`Space` 折叠） |
| `m` / `z` / `a` | 切换「项目分组 ↔ 时间线」/ 全部折叠或展开 / 切换 `CLI` ↔ `Desktop` 会话 |
| `/` / `Ctrl+F` | 实时模糊搜索（`#`/`@`/`sec:` 支持 `Tab` 补全）/ 切换 FTS5 对话正文检索 |
| `f` / `s` / `S` / `v` | 高级筛选抽屉（`Space` 勾选、`←/→` 切时间与归档状态、`Enter` 生效、`Esc` 取消）/ 选择排序 / 翻转升降序 / 显隐右侧详情面板 |
| `y` / `c` / `o` | 复制项目路径 / 复制 `cd '<path>'` / 在 Finder 中打开目录 |
| `t` / `g` / `d` | 管理标签 / 调整、新建或删除分区 / 修改会话目录或仅在 `agys` 内映射 |
| `p` / `P` / `R` / `n` / `x` | 置顶 / 移动 Desktop 所属项目（仅 Desktop）/ 重命名对话（同步 `agy` 原生标题或仅别名）/ 编辑备注 / 维护（压缩或删除） |
| `r` / `u` / `?` / `q` | 立即手动刷新会话与配额 / 查看模型配额概览 / 打开完整帮助 / 退出 |

> 完整快捷键、行内搜索语法、目录修改原理、CLI 子命令及配置说明请阅读：👉 **[完整使用手册 (docs/GUIDE.zh-CN.md)](docs/GUIDE.zh-CN.md)**

## 界面预览

### FTS5 对话正文全文检索与命中片段高亮 (`Ctrl+F`)
![FTS5 全文检索预览](docs/images/search-fts.png)

### 修改会话目录与附近目录探测 (`d`)
![修改会话目录预览](docs/images/relocate.png)

### 模型配额概览 (`u`)
![模型配额概览预览](docs/images/usage.png)

## 工作机制与数据安全

| 操作类型 | 数据位置 | 对 `agy` 原生数据的影响 | 安全机制 |
| :--- | :--- | :--- | :--- |
| **浏览 / 搜索 / 同步 / 标签 / 分区 / 备注 / 仅映射** | 读 `~/.gemini/antigravity-cli/` 与 `~/.gemini/antigravity/`，写 `~/.config/agys/meta.db` | **严格只读**（SQLite `mode=ro` + `_query_only=1`），零写入 | Sidecar 完全隔离，删除 `~/.config/agys/` 即无残留卸载 |
| **模型配额概览（`u`）** | 调用官方 `agy usage --json`，缓存于 `meta.db` | **只读**；不读取任何凭证或私有接口 | 零 token 消耗；旧版 CLI 自动回退官方 `agy -p /usage` |
| **压缩 / 删除（`x`）** | 透传 `agy` 官方 CLI（Desktop 模式禁用） | 调用 `agy conversations compact / clean` | 复用官方命令逻辑（删除需二次确认，压缩由 `agy` 自行备份） |
| **原生重命名（`R` / `agys rename`）** | `annotations/*.pbtxt`、索引库与摘要缓存（`jetbox_summaries_proto.pb` / `agyhub_summaries_proto.pb`） | 更新会话标题（也可按 `Tab` 切为仅 `agys` 别名，零写入） | SQLite 事务 + 临时文件原子替换 |
| **直接修改目录（`d`）/ Desktop 所属项目（`P`）** | 仅限 `IDLE` 状态的 CLI / Desktop 会话库、索引库与 Desktop 项目配置 | 仅替换旧目录 URI / 项目 ID 并联动子会话（`P` 支持多文件夹项目绑定与移出至 `outside-of-project`），不移动磁盘项目文件 | 拦截 `RUNNING` 会话 + 写入前整文件快照至 `~/.config/agys/backups/`，支持 `agys rollback` 还原 |

> **提示**：`d` / `P` 修改生成快照时包含 `agy` 全局索引库，如发现异常请尽快执行 `agys rollback` 还原（避免覆盖之后新产生的会话索引）；对 **Desktop 会话**执行 `d` 或 `P` 前建议先退出 Antigravity Desktop（或修改后立即重启），以免软件内存缓存写回旧状态。如果希望始终 **100% 零改动 `agy` 原生文件**，在 `d` / `R` 时选择「仅在 `agys` 内映射」与「仅设置别名」即可。

## 支持的系统与环境

- **macOS**：`arm64`（Apple Silicon）/ `amd64`（Intel），完整支持（`o` 默认调用 `open`，剪贴板使用 `pbcopy` + OSC 52）。
- **Linux**：`amd64` / `arm64`，提供预编译二进制与 Homebrew 安装（`o` 可在 `config.toml` 配置 `open_command = "xdg-open"`，剪贴板使用 OSC 52）。
- **Windows**：暂不支持。
