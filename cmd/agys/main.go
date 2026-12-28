package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"
	"github.com/xinx1n/agys/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func resolveVersionInfo() (ver, rev, built string) {
	ver, rev, built = version, commit, date
	if info, ok := debug.ReadBuildInfo(); ok {
		if ver == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			ver = info.Main.Version
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if rev == "none" && len(s.Value) >= 7 {
					rev = s.Value[:7]
				} else if rev == "none" && s.Value != "" {
					rev = s.Value
				}
			case "vcs.time":
				if built == "unknown" && s.Value != "" {
					built = s.Value
				}
			}
		}
	}
	return ver, rev, built
}

func peekLangFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "--lang=") {
			return strings.TrimPrefix(a, "--lang=")
		}
		if a == "--lang" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func main() {
	i18n.Init(peekLangFlag(os.Args[1:]), config.PeekLanguage())
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var (
		flagDesktop    bool
		flagAll        bool
		flagSection    string
		flagDirFile    string
		flagLaunchFile string
		flagLang       string
	)

	ver, _, _ := resolveVersionInfo()
	root := &cobra.Command{
		Use:     "agys",
		Version: ver,
		Short:   i18n.T("Terminal session manager for Antigravity CLI (agy)", "Antigravity CLI (agy) 终端会话管理器"),
		Long:    i18n.T("agys — Terminal TUI & CLI to search, organize, change session directories, and resume agy CLI sessions.", "agys — 高效检索、筛选、分组并恢复 agy CLI 历史会话的终端 TUI 与 CLI 工具。"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI(flagDesktop || flagAll, flagSection, flagDirFile, flagLaunchFile)
		},
	}

	root.PersistentFlags().StringVar(&flagLang, "lang", "", i18n.T("Language override: auto|en|zh", "界面与输出语言: auto|en|zh"))
	root.PersistentFlags().StringVar(&flagLaunchFile, "launch-file", "", i18n.T("Write resume launch spec to file for parent shell execution", "将恢复会话参数写入该文件（供 shell wrapper 在父终端 cd 并启动 agy）"))
	_ = root.PersistentFlags().MarkHidden("launch-file")
	root.Flags().BoolVar(&flagDesktop, "desktop", false, i18n.T("Start in Antigravity Desktop sessions mode", "启动时显示 Antigravity Desktop 会话"))
	root.Flags().BoolVar(&flagAll, "all", false, i18n.T("Alias for --desktop", "等价于 --desktop"))
	_ = root.Flags().MarkHidden("all")
	root.Flags().StringVarP(&flagSection, "section", "s", "", i18n.T("Initial section ID", "初始选中的分区 ID"))
	root.Flags().StringVar(&flagDirFile, "dir-file", "", i18n.T("Write target dir to file before resuming (for shell wrapper)", "退出恢复会话前将目标目录写入该文件（供 shell wrapper 使用）"))

	root.AddCommand(
		newListCmd(),
		newSearchCmd(),
		newPathCmd(),
		newRenameCmd(),
		newTagCmd(),
		newSectionCmd(),
		newRollbackCmd(),
		newConfigCmd(),
		newVersionCmd(),
	)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: i18n.T("Show version and build info", "显示版本与构建信息"),
		Run: func(cmd *cobra.Command, args []string) {
			ver, rev, built := resolveVersionInfo()
			fmt.Printf("agys %s (commit: %s, built: %s)\n", ver, rev, built)
		},
	}
}

func loadAppContext() (*config.Config, string, *store.Store, error) {
	cfg, cfgPath, err := config.LoadOrCreate()
	if err != nil {
		return nil, "", nil, err
	}
	i18n.Init(peekLangFlag(os.Args[1:]), cfg.Language)
	cfgDir, err := config.ConfigDir()
	if err != nil {
		return nil, "", nil, err
	}
	st, err := store.Open(cfgDir)
	if err != nil {
		return nil, "", nil, err
	}
	return cfg, cfgPath, st, nil
}

func writeLaunchFile(path, workDir, sessionID, addDir string) error {
	cleanLine := func(s string) string {
		s = strings.ReplaceAll(s, "\r", "")
		s = strings.ReplaceAll(s, "\n", "")
		return s
	}
	content := cleanLine(workDir) + "\n" + cleanLine(sessionID) + "\n" + cleanLine(addDir) + "\n"
	return os.WriteFile(path, []byte(content), 0o600)
}

func runTUI(desktopMode bool, sectionID, dirFile, launchFile string) error {
	cfg, cfgPath, st, err := loadAppContext()
	if err != nil {
		return err
	}
	defer st.Close()

	if !desktopMode && cfg.DefaultDesktop() {
		desktopMode = true
	}

	initial := model.FilterState{
		SectionID:      sectionID,
		DesktopMode:    desktopMode,
		GroupByProject: true,
		Sort:           model.SortModified,
	}

	m, err := tui.NewModel(cfg, cfgPath, st, initial)
	if err != nil {
		return err
	}

	tracker := tui.NewCursorTracker()
	(&m).SetCursorTracker(tracker)
	cw := tui.NewCursorSyncWriter(os.Stdout, tracker)
	defer cw.Restore()

	launched := false
	if agy.IsTerminalFile(os.Stdout) {
		agy.PushTerminalTitle(os.Stdout)
		agy.SetTerminalTitle(os.Stdout, i18n.T("agys · Sessions", "agys · 会话"))
		agy.SetTerminalStatus(os.Stdout, "idle", "agys")
		defer func() {
			if !launched {
				agy.ClearTerminalStatus(os.Stdout)
				cwd, _ := os.Getwd()
				fallback := config.ContractHome(cwd)
				if fallback == "" {
					fallback = "zsh"
				}
				agy.RestoreTerminalTitle(os.Stdout, fallback)
			}
		}()
	}

	p := tea.NewProgram(m, tea.WithOutput(cw), tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if err != nil {
		return err
	}

	tm, ok := finalModel.(tui.Model)
	if !ok {
		return nil
	}
	launch := tm.PendingLaunch()
	if launch == nil {
		return nil
	}

	if dirFile != "" && launch.WorkDir != "" {
		_ = os.WriteFile(dirFile, []byte(launch.WorkDir), 0o600)
	}

	// Close sidecar DB before launching agy.
	_ = st.Close()

	switch launch.Kind {
	case tui.LaunchResume:
		if launchFile != "" {
			launched = true
			if agy.IsTerminalFile(os.Stdout) {
				absDir := ""
				if launch.WorkDir != "" {
					if a, err := filepath.Abs(launch.WorkDir); err == nil {
						absDir = a
					} else {
						absDir = filepath.Clean(launch.WorkDir)
					}
				}
				agy.HandoffTerminalForAgy(os.Stdout, absDir)
			}
			return writeLaunchFile(launchFile, launch.WorkDir, launch.ID, launch.AddDir)
		}
		launched = true
		return agy.ExecResume(launch.ID, launch.WorkDir, launch.AddDir)
	}
	return nil
}

func newListCmd() *cobra.Command {
	var (
		flagJSON    bool
		flagSec     string
		flagTags    []string
		flagQuery   string
		flagDesktop bool
		flagAll     bool
		flagSort    string
		flagAsc     bool
		flagLimit   int
	)

	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   i18n.T("List and filter sessions non-interactively", "非交互列出并筛选会话"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			desktopMode := flagDesktop || flagAll || cfg.DefaultDesktop()
			raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), desktopMode)
			if err != nil {
				return err
			}
			metaMap, err := st.LoadAll()
			if err != nil {
				return err
			}
			sessions := model.BuildSessions(raw, metaMap, cfg)

			sortField, _ := model.ParseSortField(flagSort)

			state := model.FilterState{
				SectionID:    flagSec,
				DesktopMode:  desktopMode,
				SelectedTags: flagTags,
				Query:        flagQuery,
				Sort:         sortField,
				SortAsc:      flagAsc,
			}

			var ftsHits map[string]agy.FTSHit
			if ftQ := model.EffectiveFullTextQuery(state); ftQ != "" {
				home := config.ExpandHome(cfg.CLIHome)
				if desktopMode {
					home = config.ExpandHome(cfg.AppHome)
				}
				dbPath := filepath.Join(home, "conversation_summaries.db")
				ftsHits, _ = agy.SearchFullText(dbPath, ftQ, 200)
			}

			filtered := model.ApplyFilter(sessions, state, ftsHits, time.Now())
			if flagLimit > 0 && len(filtered) > flagLimit {
				filtered = filtered[:flagLimit]
			}

			if flagJSON {
				return printSessionsJSON(filtered)
			}
			for _, s := range filtered {
				dir := config.ContractHome(s.EffectiveDir)
				if dir == "" {
					dir = "-"
				}
				tags := ""
				if len(s.Meta.Tags) > 0 {
					tags = " #" + strings.Join(s.Meta.Tags, " #")
				}
				fmt.Printf("%s  [%-4s]  %-8s  %-7s  %s%s\n",
					s.ShortID(), s.SectionName, s.HumanAge(time.Now()), s.HumanSize(), s.DisplayTitle, tags)
				fmt.Printf("          %s\n", dir)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&flagJSON, "json", false, i18n.T("Output as JSON", "以 JSON 格式输出"))
	cmd.Flags().StringVarP(&flagSec, "section", "s", "", i18n.T("Filter by section ID", "按分区 ID 筛选"))
	cmd.Flags().StringSliceVar(&flagTags, "tag", nil, i18n.T("Filter by tag (repeatable)", "按标签筛选（可多次指定）"))
	cmd.Flags().StringVarP(&flagQuery, "query", "q", "", i18n.T("Search query or inline syntax", "搜索关键字或行内筛选语法"))
	cmd.Flags().BoolVar(&flagDesktop, "desktop", false, i18n.T("List Antigravity Desktop sessions", "列出 Antigravity Desktop 会话"))
	cmd.Flags().BoolVar(&flagAll, "all", false, i18n.T("Alias for --desktop", "等价于 --desktop"))
	_ = cmd.Flags().MarkHidden("all")
	cmd.Flags().StringVar(&flagSort, "sort", "modified", i18n.T("Sort field: modified|user|size|steps", "排序方式: modified|user|size|steps"))
	cmd.Flags().BoolVar(&flagAsc, "asc", false, i18n.T("Sort ascending (default descending)", "升序排列（默认降序）"))
	cmd.Flags().IntVar(&flagLimit, "limit", 0, i18n.T("Max items to display", "最多显示条数"))
	return cmd
}

func newSearchCmd() *cobra.Command {
	var (
		flagJSON    bool
		flagLimit   int
		flagDesktop bool
		flagAll     bool
	)
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: i18n.T("Full-text search conversation content & metadata (FTS5)", "全文检索对话正文与元数据 (FTS5)"),
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			desktopMode := flagDesktop || flagAll || cfg.DefaultDesktop()
			query := strings.Join(args, " ")
			home := config.ExpandHome(cfg.CLIHome)
			if desktopMode {
				home = config.ExpandHome(cfg.AppHome)
			}
			dbPath := filepath.Join(home, "conversation_summaries.db")
			hits, err := agy.SearchFullText(dbPath, query, flagLimit)
			if err != nil {
				return err
			}
			raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), desktopMode)
			if err != nil {
				return err
			}
			metaMap, _ := st.LoadAll()
			sessions := model.BuildSessions(raw, metaMap, cfg)

			var matched []model.Session
			for _, s := range sessions {
				if _, ok := hits[s.Raw.ID]; ok {
					matched = append(matched, s)
				}
			}

			if flagJSON {
				type jsonHit struct {
					ID      string `json:"id"`
					Title   string `json:"title"`
					Dir     string `json:"dir"`
					Field   string `json:"field"`
					Snippet string `json:"snippet"`
				}
				var out []jsonHit
				for _, s := range matched {
					h := hits[s.Raw.ID]
					out = append(out, jsonHit{
						ID:      s.Raw.ID,
						Title:   s.DisplayTitle,
						Dir:     s.EffectiveDir,
						Field:   h.Field,
						Snippet: h.Snippet,
					})
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(out)
			}

			if len(matched) == 0 {
				fmt.Println(i18n.T("No matching conversation content found.", "未找到匹配的对话内容。"))
				return nil
			}
			for _, s := range matched {
				h := hits[s.Raw.ID]
				fmt.Printf("%s  [%s]  %s\n", s.ShortID(), s.SectionName, s.DisplayTitle)
				if s.EffectiveDir != "" {
					fmt.Printf(i18n.T("  Dir: %s\n", "  目录: %s\n"), config.ContractHome(s.EffectiveDir))
				}
				fmt.Printf(i18n.T("  Hit(%s): %s\n\n", "  命中(%s): %s\n\n"), h.Field, h.Snippet)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagJSON, "json", false, i18n.T("Output as JSON", "以 JSON 格式输出"))
	cmd.Flags().IntVar(&flagLimit, "limit", 50, i18n.T("Max results to return", "最大返回条数"))
	cmd.Flags().BoolVar(&flagDesktop, "desktop", false, i18n.T("Search Antigravity Desktop sessions", "搜索 Antigravity Desktop 会话"))
	cmd.Flags().BoolVar(&flagAll, "all", false, i18n.T("Alias for --desktop", "等价于 --desktop"))
	_ = cmd.Flags().MarkHidden("all")
	return cmd
}

func newPathCmd() *cobra.Command {
	var flagCopy bool
	cmd := &cobra.Command{
		Use:   "path <id-prefix>",
		Short: i18n.T("Print or copy the project directory of a session", "输出或复制指定会话的项目目录"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			raw, err := agy.LoadAllSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome))
			if err != nil {
				return err
			}
			metaMap, _ := st.LoadAll()
			sessions := model.BuildSessions(raw, metaMap, cfg)

			prefix := strings.ToLower(args[0])
			for _, s := range sessions {
				if strings.HasPrefix(strings.ToLower(s.Raw.ID), prefix) {
					if s.EffectiveDir == "" {
						return fmt.Errorf(i18n.T("session %s has no workspace directory", "会话 %s 没有关联目录"), s.ShortID())
					}
					if flagCopy {
						if err := tui.CopyToClipboard(s.EffectiveDir); err != nil {
							return err
						}
					}
					fmt.Println(s.EffectiveDir)
					return nil
				}
			}
			return fmt.Errorf(i18n.T("no matching session ID: %s", "未找到匹配的会话 ID: %s"), args[0])
		},
	}
	cmd.Flags().BoolVar(&flagCopy, "copy", false, i18n.T("Also copy to clipboard", "同时复制到剪贴板"))
	return cmd
}

func newRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <id-prefix> <new-title>",
		Short: i18n.T("Rename a conversation (writes to native agy/Desktop storage)", "重命名对话标题（同步写入 agy/Desktop 原生存储）"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			raw, err := agy.LoadAllSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome))
			if err != nil {
				return err
			}
			prefix := strings.ToLower(args[0])
			var matched *agy.RawSession
			for i := range raw {
				if strings.HasPrefix(strings.ToLower(raw[i].ID), prefix) {
					matched = &raw[i]
					break
				}
			}
			if matched == nil {
				return fmt.Errorf(i18n.T("no matching session ID: %s", "未找到匹配的会话 ID: %s"), prefix)
			}
			targetHome := config.ExpandHome(cfg.CLIHome)
			if matched.AppDataDir != "antigravity-cli" && !(matched.AppDataDir == "" && matched.HasLocalDB) {
				targetHome = config.ExpandHome(cfg.AppHome)
			}
			if err := agy.RenameConversation(targetHome, matched.ID, args[1]); err != nil {
				return err
			}
			_ = st.SetAlias(matched.ID, "")
			fmt.Printf(i18n.T("✓ Renamed session %s -> %s\n", "✓ 已重命名会话 %s -> %s\n"), matched.ID[:min(8, len(matched.ID))], args[1])
			return nil
		},
	}
}

func newTagCmd() *cobra.Command {
	tagCmd := &cobra.Command{
		Use:   "tag",
		Short: i18n.T("Manage session tags", "管理会话标签"),
	}

	tagCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: i18n.T("List all tags in use", "列出所有已使用标签"),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			tags, err := st.ListAllTags()
			if err != nil {
				return err
			}
			for _, t := range tags {
				fmt.Printf("#%-20s %d\n", t.Tag, t.Count)
			}
			return nil
		},
	})

	tagCmd.AddCommand(&cobra.Command{
		Use:   "add <id-prefix> <tag>",
		Short: i18n.T("Add a tag to a session", "为会话添加标签"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			id, err := resolveSessionID(cfg, args[0])
			if err != nil {
				return err
			}
			return st.AddTag(id, args[1])
		},
	})

	tagCmd.AddCommand(&cobra.Command{
		Use:   "rm <id-prefix> <tag>",
		Short: i18n.T("Remove a tag from a session", "从会话移除标签"),
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			id, err := resolveSessionID(cfg, args[0])
			if err != nil {
				return err
			}
			return st.RemoveTag(id, args[1])
		},
	})

	return tagCmd
}

func newSectionCmd() *cobra.Command {
	secCmd := &cobra.Command{
		Use:     "section",
		Aliases: []string{"sections"},
		Short:   i18n.T("Manage sections (list / add / remove)", "管理分区（列出 / 新建 / 删除）"),
	}

	secCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: i18n.T("List all configured sections", "列出所有已配置分区"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			for _, sec := range cfg.Sections {
				fmt.Printf("%-14s %-10s %-9s %s\n", sec.ID, sec.Name, sec.Color, strings.Join(sec.MatchPaths, ", "))
			}
			return nil
		},
	})

	var (
		flagID    string
		flagColor string
		flagPaths []string
	)
	addCmd := &cobra.Command{
		Use:   "add <name>",
		Short: i18n.T("Create a new section", "新建分区"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, cfgPath, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			created, err := cfg.AddSection(cfgPath, config.SectionConfig{
				ID:         flagID,
				Name:       args[0],
				Color:      flagColor,
				MatchPaths: flagPaths,
			})
			if err != nil {
				return err
			}
			fmt.Printf(i18n.T("✓ Created section: %s (%s, %s)\n", "✓ 已新建分区: %s (%s, %s)\n"), created.Name, created.ID, created.Color)
			return nil
		},
	}
	addCmd.Flags().StringVar(&flagID, "id", "", i18n.T("Section ID (auto-generated if empty)", "分区 ID（留空自动生成）"))
	addCmd.Flags().StringVar(&flagColor, "color", "", i18n.T("Hex color (e.g. #A78BFA)", "颜色十六进制值（如 #A78BFA）"))
	addCmd.Flags().StringSliceVar(&flagPaths, "path", nil, i18n.T("Directory glob rules (repeatable)", "自动匹配目录 Glob 规则（可多次指定）"))
	secCmd.AddCommand(addCmd)

	secCmd.AddCommand(&cobra.Command{
		Use:   "rm <id>",
		Short: i18n.T("Remove a section", "删除分区"),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, cfgPath, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := cfg.DeleteSection(cfgPath, args[0]); err != nil {
				return err
			}
			fmt.Printf(i18n.T("✓ Removed section: %s\n", "✓ 已删除分区: %s\n"), args[0])
			return nil
		},
	})

	return secCmd
}

func newConfigCmd() *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: i18n.T("Inspect or initialize agys config and shell wrapper", "查看或初始化 agys 配置与 shell wrapper"),
	}

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: i18n.T("Show config and metadata file paths", "显示配置与元数据文件路径"),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, cfgPath, st, err := loadAppContext()
			if err != nil {
				return err
			}
			st.Close()
			dir, _ := config.ConfigDir()
			fmt.Println("config:", cfgPath)
			fmt.Println("meta:  ", filepath.Join(dir, "meta.db"))
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "init",
		Short: i18n.T("Ensure default config.toml and meta.db exist", "确保默认 config.toml 与 meta.db 已创建"),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, cfgPath, st, err := loadAppContext()
			if err != nil {
				return err
			}
			st.Close()
			fmt.Println(i18n.T("Ready:", "已就绪:"), cfgPath)
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "shell-init",
		Short: i18n.T("Print zsh wrapper function (cd parent shell on exit)", "输出 zsh wrapper 函数（在父终端 cd 并启动 agy，终端侧边栏路径实时同步）"),
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Print(`# Add to ~/.zshrc: eval "$(agys config shell-init)"
agys() {
  local launch_file work_dir session_id add_dir
  launch_file=$(mktemp -t agys-launch)
  command agys --launch-file "$launch_file" "$@"
  local rc=$?
  if [[ -s "$launch_file" ]]; then
    {
      IFS= read -r work_dir
      IFS= read -r session_id
      IFS= read -r add_dir
    } < "$launch_file"
  fi
  rm -f "$launch_file"
  if [[ -n "$work_dir" && -d "$work_dir" ]]; then
    cd "$work_dir" || return $?
  fi
  if [[ -n "$session_id" ]]; then
    if [[ -n "$add_dir" ]]; then
      agy --resume "$session_id" --add-dir "$add_dir"
    else
      agy --resume "$session_id"
    fi
    return $?
  fi
  return $rc
}
`)
		},
	})

	return cfgCmd
}

func newRollbackCmd() *cobra.Command {
	var flagLatest bool
	cmd := &cobra.Command{
		Use:   "rollback [backup-id]",
		Short: i18n.T("List or restore backups created before changing session directories", "列出或回滚修改会话目录前的自动备份"),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir, err := config.ConfigDir()
			if err != nil {
				return err
			}
			backupRoot := filepath.Join(cfgDir, "backups")
			backups, err := agy.ListBackups(backupRoot)
			if err != nil {
				return err
			}
			if len(args) == 0 && !flagLatest {
				if len(backups) == 0 {
					fmt.Println(i18n.T("No directory change backups found.", "暂无目录修改备份记录。"))
					return nil
				}
				for _, b := range backups {
					fmt.Printf(i18n.T("%-26s  %s  %d sessions  %s -> %s\n", "%-26s  %s  %d条  %s -> %s\n"),
						b.BackupID,
						b.CreatedAt.Local().Format("2006-01-02 15:04:05"),
						len(b.SessionIDs),
						config.ContractHome(b.OldDir),
						config.ContractHome(b.NewDir),
					)
				}
				return nil
			}
			targetID := ""
			if flagLatest {
				if len(backups) == 0 {
					return fmt.Errorf("%s", i18n.T("no backups available to restore", "暂无可回滚的备份"))
				}
				targetID = backups[0].BackupID
			} else {
				targetID = args[0]
			}
			m, err := agy.RollbackBackup(backupRoot, targetID)
			if err != nil {
				return err
			}
			fmt.Printf(i18n.T("✓ Restored backup %s (%d sessions reverted to %s)\n", "✓ 已回滚备份 %s (%d 条会话恢复至 %s)\n"), m.BackupID, len(m.SessionIDs), config.ContractHome(m.OldDir))
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagLatest, "latest", false, i18n.T("Restore the most recent backup", "回滚最近一次备份"))
	return cmd
}

func resolveSessionID(cfg *config.Config, prefix string) (string, error) {
	raw, err := agy.LoadAllSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome))
	if err != nil {
		return "", err
	}
	prefix = strings.ToLower(prefix)
	for _, r := range raw {
		if strings.HasPrefix(strings.ToLower(r.ID), prefix) {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf(i18n.T("no matching session ID: %s", "未找到匹配的会话 ID: %s"), prefix)
}

func printSessionsJSON(sessions []model.Session) error {
	type item struct {
		ID           string   `json:"id"`
		Title        string   `json:"title"`
		SectionID    string   `json:"section_id"`
		SectionName  string   `json:"section_name"`
		Tags         []string `json:"tags"`
		EffectiveDir string   `json:"effective_dir"`
		OriginalDir  string   `json:"original_dir"`
		DirExists    bool     `json:"dir_exists"`
		Pinned       bool     `json:"pinned"`
		Note         string   `json:"note"`
		Steps        int      `json:"steps"`
		SizeBytes    int64    `json:"size_bytes"`
		LastModified string   `json:"last_modified"`
		IsCLI        bool     `json:"is_cli"`
		Archived     bool     `json:"archived,omitempty"`
	}
	out := make([]item, 0, len(sessions))
	for _, s := range sessions {
		mod := ""
		if !s.Raw.LastModified.IsZero() {
			mod = s.Raw.LastModified.Format(time.RFC3339)
		}
		out = append(out, item{
			ID:           s.Raw.ID,
			Title:        s.DisplayTitle,
			SectionID:    s.SectionID,
			SectionName:  s.SectionName,
			Tags:          s.Meta.Tags,
			EffectiveDir:  s.EffectiveDir,
			OriginalDir:   s.OriginalDir,
			DirExists:     s.DirExists,
			Pinned:        s.Meta.Pinned,
			Note:          s.Meta.Note,
			Steps:         s.Raw.StepCount,
			SizeBytes:     s.Raw.DiskSizeBytes,
			LastModified:  mod,
			IsCLI:         s.IsCLI,
			Archived:      s.IsArchived,
		})
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
