# agys — Antigravity CLI (`agy`) 终端会话管理器

`agys` 是一个专为 `agy` CLI 打造的终端 TUI + CLI 会话管理工具，支持按分区（基于 `~/.config/agys/config.toml` 目录规则自动归类，也可在 TUI 中按 `g` 一键添加规则）、自定义标签（默认为空，按 `t` 自由添加）、对话正文全文检索（FTS5）、一键复制项目路径以及安全地按目标目录恢复会话。

## 安装与运行

使用 Go 直接安装：
```bash
go install github.com/xinx1n/agys/cmd/agys@latest
```

或从源码编译：
```bash
make build
make install   # 安装到 ~/.local/bin/agys
```

直接运行：
```bash
agys
```

可选在 `~/.zshrc` 中加入以下配置，使退出 `agy` 后当前终端也留在目标项目目录：
```zsh
eval "$(agys config shell-init)"
```

## 核心快捷键

- `1`..`9` / `Tab`：切换分区 Tab（全部 / 工作 / 个人 / 临时 / 未分类）
- `/`：实时模糊搜索（支持 `#标签`、`sec:work`、`@路径`、`>7d`、`<24h`、`ft:正文`）
- `Ctrl+F`：切换 FTS5 对话正文全文检索
- `f`：打开高级筛选抽屉（置顶 / 运行中 / 目录缺失 / 时间范围 / 标签 / CLI+App）
- `Enter`：自动进入项目目录并拉起 `agy --resume <id>`（若设置了覆盖目录，自动附带 `--add-dir`）
- `y` / `Y`：复制项目路径到剪贴板（`Y` 选择多目录）
- `c` / `C`：复制 `cd '<path>'` / 复制 `agy --resume <id>`
- `o`：在 Finder 中打开项目目录
- `t` / `g` / `d`：管理标签 / 调整分区 / 更改关联目录或迁目录续聊（Handoff）
- `p` / `r` / `n` / `x`：置顶 / 设置别名 / 编辑备注 / 压缩或清理会话
- `?`：查看帮助

## 非交互子命令

```bash
agys ls -s work --tag backend
agys ls --json
agys search 关键字
agys path <id-prefix> --copy
agys tag ls
```

## 数据安全与平台支持

- **严格只读**：`agys` 以只读模式访问 `~/.gemini/antigravity-cli/`，不会修改 `agy` 原生数据库或会话文件；所有标签、分区规则、别名、备注与逻辑覆盖目录均保存在 `~/.config/agys/`。
- **平台兼容**：支持 macOS 与 Linux。`o` 键在 macOS 默认调用 `open` 打开目录，Linux 用户可在 `~/.config/agys/config.toml` 中设置 `open_command = "xdg-open"`；剪贴板支持 `pbcopy` 与 OSC 52。
