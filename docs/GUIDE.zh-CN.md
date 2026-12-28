# agys 完整使用手册

> [English](GUIDE.md) | **简体中文**

本文档覆盖 `agys` 的全部界面交互、工作流、快捷键、搜索语法、非交互 CLI 子命令与配置文件说明。

---

## 目录

1. [快速上手与界面布局](#1-快速上手与界面布局)
2. [视图与导航](#2-视图与导航)
3. [分区（Section）与标签（Tag）](#3-分区section与标签tag)
4. [搜索与高级筛选](#4-搜索与高级筛选)
5. [修改会话目录、批量更新与备份回滚](#5-修改会话目录批量更新与备份回滚)
6. [会话维护、快捷复制与自动同步](#6-会话维护快捷复制与自动同步)
7. [完整快捷键总表](#7-完整快捷键总表)
8. [非交互 CLI 子命令参考](#8-非交互-cli-子命令参考)
9. [配置文件与本地数据目录](#9-配置文件与本地数据目录)

---

## 1. 快速上手与界面布局

直接运行 `agys` 启动交互式 TUI：

- **顶部栏**：左侧为分区 Tab（`1 全部 · 2 工作 · 3 个人 · 4 临时 · 5 未分类`），右侧显示当前状态胶囊（`项目分组`/`时间线`、`CLI`/`Desktop`、当前排序与模型配额）。
- **搜索栏**：支持实时模糊搜索、行内前缀补全，右侧会在操作时临时展示 Toast 提示（不遮挡底部快捷键）。
- **主区域（左右分栏）**：
  - 左侧：会话列表（按项目目录汇集或按时间线平铺），支持鼠标点击、滚轮与键盘导航；
  - 右侧：项目概览或会话详情面板（窄屏下默认隐藏，宽屏按 `v` 可随时隐藏或展开）。
- **底部栏**：上下文感知的快捷键提示，始终常驻 `? 帮助`。
- **原生输入法支持**：在搜索框或输入弹窗中输入中文时，终端真实光标会同步到输入框当前位置，系统输入法候选框直接跟随在输入框旁。

---

## 2. 视图与导航

- **双视图切换（`m` / `M`）**：
  - **项目分组视图（默认）**：按关联目录汇集会话（启动时自动把当前终端目录所属项目置顶并标注 `当前`），项目标题行显示项目名、分区圆点、会话数量与父路径；内部 subagent 会话会自动过滤，不平铺干扰列表；已归档会话会在列表与右侧详情面板中标注 `已归档`（Desktop 会话详情同时显示 `所属项目`）；
  - **时间线视图**：所有会话按排序规则平铺展示。
  - 当前视图偏好会自动记忆，下次启动 `agys` 自动恢复。
- **项目组折叠与记忆**：
  - 在项目标题行按 `Space`、`Enter` 或再次鼠标左键点击可折叠/展开该项目组；
  - 在子会话上按 `←` 或 `h` 快速跳回所属项目标题行，再按 `←` / `h` 折叠，按 `→` / `l` 展开；
  - 按 `z` / `Z` 一键**全部折叠**或**全部展开**所有项目组；所有折叠状态自动保存在 `meta.db` 中。
- **详情面板切换（`v`）**：在任意终端宽度下按 `v` 切换显示/隐藏右侧详情面板。
- **快速移动**：`j`/`k` 或 `↑`/`↓` 上下移动，`Home` / `G`（或 `End`）跳转首尾，`Ctrl+u`/`PgUp` 与 `Ctrl+d`/`PgDn` 半页滚动。

---

## 3. 分区（Section）与标签（Tag）

`agys` 采用 **分区（1:1 互斥归类）+ 标签（N:M 横向标记）** 的混合体系：

### 分区管理（`g`）
按 `g` 打开「调整与管理分区」弹窗（在项目组、会话或空列表上均可打开）：
- **自动规则**：在 `~/.config/agys/config.toml` 中通过 `match_paths` Glob 规则自动匹配项目目录，也直接在弹窗中选择将当前目录 `~/.../**` 一键加入某个分区规则；
- **手动覆盖**：将单条会话单独归入指定分区或恢复按规则自动匹配；
- **`+ 新建分区...`**：输入分区名称（支持中文，英文 ID 可留空自动生成）、`←`/`→` 选择颜色圆点，并可选立即把当前目录加入新分区的自动规则，创建后**顶部 Tab 实时生效**；
- **`✕ 删除已有分区...`**：二次确认后移除自定义分区（不会删除会话，原会话自动归入未分类）。

### 标签管理（`t`）
选中会话按 `t` 打开标签面板：
- `↑`/`↓` 移动光标，`Space` 勾选/取消已有标签（立即保存）；
- 直接输入新标签名按 `Enter` 创建并自动附加到当前会话。
- 标签仅统计当前有效会话上的标签，已删除会话的孤立标签不会残留显示。

---

## 4. 搜索与高级筛选

### 实时搜索与行内语法（`/`）
按 `/` 聚焦搜索框，输入即筛，支持以下行内语法组合使用：

| 语法 | 含义 | 示例 |
| :--- | :--- | :--- |
| `#标签` | 按标签筛选（支持多个） | `#backend #待跟进` |
| `@路径` | 按项目路径片段筛选 | `@agys` |
| `sec:ID` / `section:ID` | 按分区 ID 筛选 | `sec:work` |
| `ft:关键词` | 检索历史对话正文（FTS5） | `ft:并发下载` |
| `<时间` / `>时间` / `today` | 按修改时间窗口筛选（单位 `h`/`d`/`w`） | `<24h`、`>7d`、`today` |

> 仅输入裸前缀（如 `@`、`#`、`sec:`、`ft:`）时不会误过滤列表。

### 行内自动补全
在搜索框输入 `#`、`@` 或 `sec:` 时会自动弹出候选列表：
- `#`：列出所有已使用的标签及会话数；
- `@`：列出所有关联项目目录；
- `sec:`：列出所有分区 ID 与名称；
- 用 `↑`/`↓`（或 `Ctrl+P`/`Ctrl+N`）选择，按 `Tab` 或 `Enter` 自动补全并立即筛选。

### FTS5 对话正文全文检索（`Ctrl+F`）
按 `Ctrl+F` 切换至 **FTS5 全文模式**，直接检索历史对话中的用户提问与助手回复（同时支持中英文），右侧详情面板会高亮展示命中上下文片段。

### 高级筛选抽屉（`f`）与清空（`Ctrl+L`）
按 `f` 打开高级筛选抽屉（草稿模式，`Space` 勾选/切换、`←`/`→` 切换时间与归档状态、`r` 重置草稿，`Enter` 应用并关闭，`Esc`/`q`/`f` 放弃本次改动并关闭）：
- 仅显示置顶（Pinned）/ 仅显示运行中（Running）/ 仅显示目录已失效 / 切换到 Desktop 会话（按 `a` 切换）/ 显示空白会话（0 步占位记录）；
- 时间范围分段胶囊（`全部` / `24h` / `7d` / `30d`，支持 `←`/`→` 切换）；
- 归档状态分段胶囊（`全部` / `未归档` / `已归档`，支持 `Space` 或 `←`/`→` 切换，生效后搜索栏同步显示筛选标签）；
- 多选标签过滤；
- 日常视图中按 `Ctrl+L` 一键清空搜索与全部筛选。

---

## 5. 修改会话目录、批量更新与备份回滚

当项目目录改名、挪动位置导致 `✗ 磁盘目录不存在` 时，选中会话或**项目标题行**按 `d`：

1. **选择目标目录**：
   - **附近目录智能探测**：若原目录已失效，打开弹窗会自动向上寻找存在的父目录并按名称相似度把改名后的同级目录排在最前（标注 `附近目录`）；
   - **终端同款 `Tab` 补全**：输入任意路径（支持 `~`）按 `Tab` 补全公共前缀或进入子目录继续补全，支持中文目录部分匹配；
   - **已有项目**：同时列出已有会话的项目目录供选择（自动排除磁盘上已不存在的目录）。
2. **选择变更方式**：
   - **`[1] 直接修改 agy / Desktop 关联目录`（推荐）**：直接更新 `IDLE` 状态 CLI 或 Desktop 会话在 `conversations/<id>.db`、`conversation_summaries.db` 与 `jetbox_summaries_proto.pb` / `agyhub_summaries_proto.pb` 中的目录路径（不移动磁盘上的项目文件夹，支持项目组**批量修改**；`RUNNING` 状态会话会被拦截）。Desktop 会话会同步匹配或新建 `~/.gemini/config/projects/<uuid>.json` 并更新 `project_id`（修改后需重启 Antigravity App 生效）；同时会**自动联动迁移**下属 subagent 与 `conversation_parents` 侧边追问子对话（整组批量修改时还会顺带迁移同原目录下无父 ID 的孤立 `self` 子会话）。改写前自动将相关文件（含新建的项目 JSON）完整备份至 `~/.config/agys/backups/<备份ID>/`。
   - **`[2] 仅在 agys 内映射`**：不改动原库文件，仅在 `agys` 中记录映射目录（CLI 恢复会话时自动附带 `--add-dir <目录>`，Desktop 仅在 `agys` 内切换分组目录）。
   - **`[3] 清除 agys 目录映射`**：仅在已设置过 `[2]` 时显示，清除映射并恢复原目录。
3. **移动 Desktop 所属项目（`P`，仅 Desktop 模式）**：
   - 在 Desktop 模式下选中会话或项目标题行按 `P`（`Shift+P`），可将其绑定/移动到任意已有的 Desktop 项目（支持多文件夹项目），或选择「移出项目（`outside-of-project`）」；
   - 自动过滤磁盘目录已不存在的失效项目，联动迁移下属 subagent / 侧边追问子对话，并在写入前完整备份至 `~/.config/agys/backups/`。
   > **提示**：对 **Desktop 会话**执行 `d` 或 `P` 前，建议先退出 Antigravity Desktop（或修改后立即重启），以免软件内存缓存写回旧数据。
4. **备份与回滚**：
   ```bash
   agys rollback              # 列出所有目录修改备份
   agys rollback --latest     # 回滚最近一次修改
   agys rollback <backup-id>  # 回滚指定备份
   ```
   > 快照包含 `agy` 全局索引库（`conversation_summaries.db`），如发现异常请尽快执行 `agys rollback` 还原，避免覆盖之后新产生的会话索引。

---

## 6. 会话维护、快捷复制与自动同步

- **压缩与删除（`x`，仅 CLI）**：选中 CLI 会话按 `x` 调用原生 `agy conversations`（Desktop 会话禁用该操作）：
  - **压缩会话**：执行 `agy conversations compact -y <id>`（保留原生备份）；
  - **删除会话**：执行 `agy conversations clean -y <id>`（需二次回车确认），删除成功后同步清理 `agys` 本地 `meta.db` 中该会话的标签与备注。
- **快捷复制与打开**：
  - `y`：复制当前选中会话或项目组的目录路径（`pbcopy` + OSC 52）；
  - `Y`：若会话关联了多个目录，弹出列表选择复制；
  - `c` / `C`：复制 `cd '<path>'` 命令 / 复制 `agy --resume <id>` 命令（Desktop 会话复制会话 ID）；
  - `o`：在 Finder（或自定义 `open_command`）中打开目录。
- **个人标注与重命名**：`p` 置顶星标、`R` 重命名对话（默认同步写入 CLI 或 Desktop 原生标题，输入框预填当前标题且支持原生鼠标划选复制，也可按 `Tab` 切为仅在 `agys` 内设置别名）、`n`（或 `N`）编辑备注。
- **自动后台同步与手动刷新**：
  - `agys` 每 2 秒通过轻量文件指纹检测 `agy` 数据库与 `annotations/` 变更；若你在其他终端重命名或新建了对话，`agys` 会自动同步并提示 `↻ 已同步最新会话`；
  - 按 `r` 可立即手动强制刷新（并按冷却策略触发官方 `agy usage --json` 配额刷新）。
- **模型配额概览（`u`）**：
  - 右上角常驻紧凑 Gemini 剩余额度胶囊（`u Gemini 84%/42%`，窄屏自动缩写），数据严格来自官方 `agy usage --json` 并缓存于 `meta.db`（启动秒开）；
  - 按 `u` 或鼠标点击胶囊打开完整配额弹窗（全部模型组进度条与本地重置倒计时），弹窗内按 `r` 可强制刷新；如需隐藏可在 `config.toml` 设置 `show_usage = false`。
- **数据来源与排序**：按 `a` 在 `CLI` 与 `Desktop` 会话之间严格切换（Desktop 模式下按 `Enter` 会复制会话标题并唤起 Antigravity App）；按 `s` 打开排序弹窗选择字段（修改时间 / 用户输入 / 体积 / 步数）及升降序，按 `S` 快速翻转当前升降序（自动记忆排序偏好）。

---

## 7. 完整快捷键总表

### 主界面导航与视图
| 按键 | 功能 |
| :--- | :--- |
| `↑`/`↓` 或 `j`/`k` | 上下移动光标（支持鼠标点击与滚轮） |
| `Home` / `G`（`End`） | 跳至列表顶部 / 底部 |
| `Ctrl+u`（`PgUp`）/ `Ctrl+d`（`PgDn`） | 向上 / 向下滚动半页 |
| `1`..`9` / `Tab` / `Shift+Tab` | 切换顶部分区 Tab |
| `m` / `M` | 切换「按项目目录汇集 ↔ 按时间线平铺」 |
| `z` / `Z` | 全部折叠 / 全部展开项目组 |
| `Space` / `Enter`（项目组上） | 折叠或展开当前项目组 |
| `←`/`h` 与 `→`/`l` | 子会话跳回所属项目组；项目组折叠/展开 |
| `v` | 切换显示/隐藏右侧详情面板 |
| `s` / `S` / `a` / `r` / `u` | 选择排序与升降序 / 翻转升降序 / 切换 `CLI` ↔ `Desktop` / 手动刷新 / 模型配额概览 |
| `?` / `q`（`Ctrl+c`） | 打开帮助 / 退出 |

### 搜索与筛选
| 按键 | 功能 |
| :--- | :--- |
| `/` | 进入搜索框（输入 `#`/`@`/`sec:` 自动弹出补全） |
| `Ctrl+F` | 切换 FTS5 对话正文全文检索 |
| `Ctrl+L` | 清空搜索框与所有筛选条件 |
| `f` | 打开高级筛选抽屉 |
| 搜索框内 `↑`/`↓`（`Ctrl+P`/`N`） | 选择补全候选 |
| 搜索框内 `Tab` / `Enter` | 补全选中候选（再次 `Enter` 完成搜索并失焦） |
| 搜索框内 `Esc` | 退出搜索框焦点（保留当前筛选结果） |

### 会话与项目操作
| 按键 | 功能 |
| :--- | :--- |
| `Enter`（会话上） | CLI：进入目录并拉起 `agy --resume <id>` · Desktop：复制标题并唤起 Antigravity App |
| `y` / `Y` | 复制当前目录路径 / 选择多路径之一复制 |
| `c` / `C` | 复制 `cd '<path>'` / 复制 `agy --resume <id>`（Desktop：复制会话 ID） |
| `o` | 打开当前项目目录 |
| `t` | 打开标签管理弹窗 |
| `g` | 打开分区管理弹窗（归类 / 加规则 / 新建 / 删除分区） |
| `d` | 打开修改会话目录弹窗（直接改 `agy` / 仅 `agys` 映射 / 批量修改） |
| `p` / `P` | 置顶 / 移动 Desktop 所属项目或移出项目（仅 Desktop，支持整组批量） |
| `R` / `n`（`N`） | 重命名（同步 `agy` 或仅别名）/ 编辑备注 |
| `x` | 打开会话维护弹窗（压缩或永久删除） |

---

## 8. 非交互 CLI 子命令参考

### 启动 TUI（根命令）
```bash
agys [--desktop] [-s <section-id>] [--dir-file <path>]
```

### `agys ls`（别名 `list`）
```bash
agys ls [-s <section-id>] [--tag <tag>] [-q <query>] [--desktop] [--sort modified|user|size|steps] [--asc] [--limit N] [--json]
```
> `--json` 输出会对已归档会话附加 `"archived": true`。

### `agys search <query>`
```bash
agys search <关键词> [--limit 50] [--desktop] [--json]
```

### `agys path <id-prefix>`
```bash
agys path <id-prefix> [--copy]
```

### `agys rename <id-prefix> <new-title>`
```bash
agys rename <id-prefix> "新的对话名称"   # 同时支持 CLI 与 Desktop 会话 ID
```

### `agys tag`
```bash
agys tag ls
agys tag add <id-prefix> <tag>
agys tag rm <id-prefix> <tag>
```

### `agys section`（别名 `sections`）
```bash
agys section ls
agys section add <name> [--id <id>] [--color <#hex>] [--path <glob>...]
agys section rm <id>
```

### `agys rollback`
```bash
agys rollback               # 列出备份
agys rollback <backup-id>   # 还原指定备份
agys rollback --latest      # 还原最近一次备份
```

### `agys config`
```bash
agys config path            # 显示 config.toml 与 meta.db 路径
agys config init            # 初始化默认配置文件
agys config shell-init      # 输出 zsh cd-on-exit 包装函数
```

### `agys version` / `--version`
```bash
agys --version              # 输出精简版本号
agys version                # 输出版本号、commit 与构建时间
```

---

## 9. 配置文件与本地数据目录

默认配置目录为 `~/.config/agys/`（可通过环境变量 `AGYS_CONFIG_DIR` 覆盖）：
- `config.toml`：分区定义与路径 Glob 规则、数据源偏好（`default_source = "cli" | "desktop"`）、`open_command` 等；
- `meta.db`：SQLite Sidecar 库，存储标签、备注、别名、置顶、手动分区覆盖、逻辑目录映射及 TUI 折叠/视图状态；
- `backups/`：每次执行 `d` / `P` 直接修改 `agy` / Desktop 关联目录或所属项目前自动生成的完整快照与 `manifest.json`。

### 读写边界与支持平台
- **只读机制**：浏览、搜索与后台同步均以 SQLite 只读模式（`mode=ro` + `_query_only=1`）读取 `~/.gemini/antigravity-cli/` 与 `~/.gemini/antigravity/`，零写入；
- **显式写入**：仅在主动执行 `d` / `P` 直接修改目录或 Desktop 所属项目（写前快照备份）、`R` 原生重命名（事务 + 原子写，也可按 `Tab` 切为仅 `agys` 别名）或 `x`（仅 CLI，透传官方 `agy conversations compact / clean`）时才会改动原库数据；
- **支持平台**：macOS（`arm64` / `amd64`）与 Linux（`amd64` / `arm64`），暂不支持 Windows。

`config.toml` 示例：
```toml
language = "auto" # "auto" | "en" | "zh"，也可通过 --lang 或 AGYS_LANG 覆盖
default_source = "cli"
cli_home = "~/.gemini/antigravity-cli"
app_home = "~/.gemini/antigravity"
open_command = ""
show_usage = true

[[sections]]
  id = "work"
  name = "工作"
  color = "#60A5FA"
  match_paths = ["~/work/**"]

[[sections]]
  id = "personal"
  name = "个人"
  color = "#34D399"
  match_paths = ["~/projects/**", "~/.config/**"]
```
