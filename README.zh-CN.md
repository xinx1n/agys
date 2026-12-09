# agys — Antigravity CLI (`agy`) 终端会话管理器

> [English](README.md) | **简体中文**

`agys` 是专为 [`agy`](https://antigravity.google) CLI 打造的终端 TUI 与 CLI 会话管理工具，解决会话数量增多后难以检索、难以按项目/工作/个人分类以及项目改名/挪位后目录失效的问题。

![agys 主界面预览（项目分组视图与会话详情）](docs/images/overview.png)

## 核心特性

- **项目目录汇集 & 时间线双视图**：默认按项目目录自动聚合并支持折叠状态持久化，按 `m` 一键切换时间线平铺。
- **分区（Section）+ 标签（Tag）混合整理**：在 `~/.config/agys/config.toml` 用路径 Glob 规则自动归类「工作 / 个人 / 临时」，支持 TUI 内新建/删除分区（`g`）与自由标签（`t`）。
- **智能搜索与 FTS5 全文检索**：支持模糊搜索、行内语法（`#标签`、`@路径`、`sec:分区`、`ft:正文`）及 `Tab` 自动补全，支持 `Ctrl+F` 检索对话正文。
- **安全修改会话目录 & 自动备份回滚**：项目文件夹改名或移动后，按 `d` 可自动探测附近同级目录并 `Tab` 补全磁盘路径，直接更新会话记录中的 `agy` 关联目录（或仅在 `agys` 内映射）并自动备份，随时可用 `agys rollback` 还原。
- **多语言自动识别**：内置英文 / 简体中文双语界面，自动识别终端与 macOS 系统语言，并支持 `--lang en|zh`、`AGYS_LANG` 或 `config.toml` 的 `language` 字段手动锁定。

## 安装与升级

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

可选在 `~/.zshrc` 中加入以下配置，使退出 `agy` 后父终端也留在目标项目目录：
```zsh
eval "$(agys config shell-init)"
```

## 高频快捷键速查

| 按键 | 功能 |
| :--- | :--- |
| `Enter` | 进入项目目录并恢复 `agy --resume`（在项目标题行按 `Enter` / `Space` 折叠或展开） |
| `m` / `z` | 切换「项目分组 ↔ 时间线」视图 / 全部折叠或展开项目组 |
| `/` / `Ctrl+F` | 实时模糊搜索（`#`/`@`/`sec:` 支持 `Tab` 补全）/ 切换 FTS5 对话正文检索 |
| `f` / `s` / `S` / `v` | 高级筛选抽屉 / 选择排序字段与升降序 / 翻转升降序 / 显隐右侧详情面板 |
| `y` / `c` / `o` | 复制项目路径 / 复制 `cd '<path>'` / 在 Finder 中打开目录 |
| `t` / `g` / `d` | 管理标签 / 调整、新建或删除分区 / 修改会话目录或仅在 `agys` 内映射 |
| `p` / `R` / `n` / `x` | 置顶 / 重命名对话（同步 `agy` 原生标题或仅别名）/ 编辑备注 / 维护（压缩或删除） |
| `r` / `?` / `q` | 立即手动刷新 / 打开完整帮助 / 退出 |

> 完整快捷键、行内搜索语法、目录修改原理、CLI 子命令及配置说明请阅读：👉 **[完整使用手册 (docs/GUIDE.zh-CN.md)](docs/GUIDE.zh-CN.md)**

## 界面预览

### FTS5 对话正文全文检索与命中片段高亮 (`Ctrl+F`)
![FTS5 全文检索预览](docs/images/search-fts.png)

### 修改会话目录与附近目录探测 (`d`)
![修改会话目录预览](docs/images/relocate.png)

## 数据安全与平台支持

- **只读优先**：日常浏览与检索对 `~/.gemini/antigravity-cli/` 保持严格只读；标签、备注、别名、折叠状态与 `agys` 目录映射均独立存储在 `~/.config/agys/`。仅在主动执行 `d` 直接修改 `agy` 目录或 `x` 压缩/清理时才会写入（修改前强制完整备份至 `~/.config/agys/backups/`）。
- **平台支持**：支持 macOS 与 Linux。`o` 键在 macOS 默认调用 `open`，Linux 用户可在 `config.toml` 设置 `open_command = "xdg-open"`；剪贴板支持 `pbcopy` 与 OSC 52。
