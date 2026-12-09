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

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var (
		flagAll     bool
		flagSection string
		flagDirFile string
	)

	ver, _, _ := resolveVersionInfo()
	root := &cobra.Command{
		Use:     "agys",
		Version: ver,
		Short:   "Antigravity CLI (agy) 终端会话管理器",
		Long:    "agys — 高效检索、筛选、分组并恢复 agy CLI 历史会话的终端 TUI 与 CLI 工具。",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI(flagAll, flagSection, flagDirFile)
		},
	}

	root.Flags().BoolVar(&flagAll, "all", false, "同时显示 Antigravity App 会话")
	root.Flags().StringVarP(&flagSection, "section", "s", "", "初始选中的分区 ID")
	root.Flags().StringVar(&flagDirFile, "dir-file", "", "退出恢复会话前将目标目录写入该文件（供 shell wrapper 使用）")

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
		Short: "显示版本与构建信息",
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

func runTUI(includeApp bool, sectionID, dirFile string) error {
	cfg, cfgPath, st, err := loadAppContext()
	if err != nil {
		return err
	}
	defer st.Close()

	if !includeApp && cfg.DefaultSource == "all" {
		includeApp = true
	}

	initial := model.FilterState{
		SectionID:      sectionID,
		IncludeApp:     includeApp,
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

	// Close sidecar DB before exec-ing into agy.
	_ = st.Close()

	switch launch.Kind {
	case tui.LaunchResume:
		return agy.ExecResume(launch.ID, launch.WorkDir, launch.AddDir)
	}
	return nil
}

func newListCmd() *cobra.Command {
	var (
		flagJSON  bool
		flagSec   string
		flagTags  []string
		flagQuery string
		flagAll   bool
		flagSort  string
		flagAsc   bool
		flagLimit int
	)

	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "非交互列出并筛选会话",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			includeApp := flagAll || cfg.DefaultSource == "all"
			raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), includeApp)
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
				IncludeApp:   includeApp,
				SelectedTags: flagTags,
				Query:        flagQuery,
				Sort:         sortField,
				SortAsc:      flagAsc,
			}

			var ftsHits map[string]agy.FTSHit
			if ftQ := model.EffectiveFullTextQuery(state); ftQ != "" {
				dbPath := filepath.Join(config.ExpandHome(cfg.CLIHome), "conversation_summaries.db")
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

	cmd.Flags().BoolVar(&flagJSON, "json", false, "以 JSON 格式输出")
	cmd.Flags().StringVarP(&flagSec, "section", "s", "", "按分区 ID 筛选")
	cmd.Flags().StringSliceVar(&flagTags, "tag", nil, "按标签筛选（可多次指定）")
	cmd.Flags().StringVarP(&flagQuery, "query", "q", "", "搜索关键字或行内筛选语法")
	cmd.Flags().BoolVar(&flagAll, "all", false, "包含 App 会话")
	cmd.Flags().StringVar(&flagSort, "sort", "modified", "排序方式: modified|user|size|steps")
	cmd.Flags().BoolVar(&flagAsc, "asc", false, "升序排列（默认降序）")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "最多显示条数")
	return cmd
}

func newSearchCmd() *cobra.Command {
	var (
		flagJSON  bool
		flagLimit int
		flagAll   bool
	)
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "全文检索对话正文与元数据 (FTS5)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			query := strings.Join(args, " ")
			dbPath := filepath.Join(config.ExpandHome(cfg.CLIHome), "conversation_summaries.db")
			hits, err := agy.SearchFullText(dbPath, query, flagLimit)
			if err != nil {
				return err
			}
			raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), flagAll)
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
				fmt.Println("未找到匹配的对话内容。")
				return nil
			}
			for _, s := range matched {
				h := hits[s.Raw.ID]
				fmt.Printf("%s  [%s]  %s\n", s.ShortID(), s.SectionName, s.DisplayTitle)
				if s.EffectiveDir != "" {
					fmt.Printf("  目录: %s\n", config.ContractHome(s.EffectiveDir))
				}
				fmt.Printf("  命中(%s): %s\n\n", h.Field, h.Snippet)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagJSON, "json", false, "以 JSON 格式输出")
	cmd.Flags().IntVar(&flagLimit, "limit", 50, "最大返回条数")
	cmd.Flags().BoolVar(&flagAll, "all", false, "包含 App 会话")
	return cmd
}

func newPathCmd() *cobra.Command {
	var flagCopy bool
	cmd := &cobra.Command{
		Use:   "path <id-prefix>",
		Short: "输出或复制指定会话的项目目录",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, st, err := loadAppContext()
			if err != nil {
				return err
			}
			defer st.Close()

			raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), true)
			if err != nil {
				return err
			}
			metaMap, _ := st.LoadAll()
			sessions := model.BuildSessions(raw, metaMap, cfg)

			prefix := strings.ToLower(args[0])
			for _, s := range sessions {
				if strings.HasPrefix(strings.ToLower(s.Raw.ID), prefix) {
					if s.EffectiveDir == "" {
						return fmt.Errorf("会话 %s 没有关联目录", s.ShortID())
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
			return fmt.Errorf("未找到匹配的会话 ID: %s", args[0])
		},
	}
	cmd.Flags().BoolVar(&flagCopy, "copy", false, "同时复制到剪贴板")
	return cmd
}

func newRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <id-prefix> <new-title>",
		Short: "重命名 CLI 对话标题（同步写入 agy 原生存储）",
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
			if err := agy.RenameConversation(config.ExpandHome(cfg.CLIHome), id, args[1]); err != nil {
				return err
			}
			_ = st.SetAlias(id, "")
			fmt.Printf("✓ 已重命名会话 %s -> %s\n", id[:min(8, len(id))], args[1])
			return nil
		},
	}
}

func newTagCmd() *cobra.Command {
	tagCmd := &cobra.Command{
		Use:   "tag",
		Short: "管理会话标签",
	}

	tagCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "列出所有已使用标签",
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
		Short: "为会话添加标签",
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
		Short: "从会话移除标签",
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
		Short:   "管理分区（列出 / 新建 / 删除）",
	}

	secCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "列出所有已配置分区",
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
		Short: "新建分区",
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
			fmt.Printf("✓ 已新建分区: %s (%s, %s)\n", created.Name, created.ID, created.Color)
			return nil
		},
	}
	addCmd.Flags().StringVar(&flagID, "id", "", "分区 ID（留空自动生成）")
	addCmd.Flags().StringVar(&flagColor, "color", "", "颜色十六进制值（如 #A78BFA）")
	addCmd.Flags().StringSliceVar(&flagPaths, "path", nil, "自动匹配目录 Glob 规则（可多次指定）")
	secCmd.AddCommand(addCmd)

	secCmd.AddCommand(&cobra.Command{
		Use:   "rm <id>",
		Short: "删除分区",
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
			fmt.Printf("✓ 已删除分区: %s\n", args[0])
			return nil
		},
	})

	return secCmd
}

func newConfigCmd() *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "查看或初始化 agys 配置与 shell wrapper",
	}

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "显示配置与元数据文件路径",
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
		Short: "确保默认 config.toml 与 meta.db 已创建",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, cfgPath, st, err := loadAppContext()
			if err != nil {
				return err
			}
			st.Close()
			fmt.Println("已就绪:", cfgPath)
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "shell-init",
		Short: "输出 zsh wrapper 函数（退出 agy 后父终端留在目标项目目录）",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Print(`# Add to ~/.zshrc: eval "$(agys config shell-init)"
agys() {
  local dir_file target
  dir_file=$(mktemp -t agys-dir)
  command agys --dir-file "$dir_file" "$@"
  local rc=$?
  target=$(cat "$dir_file" 2>/dev/null)
  rm -f "$dir_file"
  [[ -n "$target" && -d "$target" ]] && cd "$target"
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
		Short: "列出或回滚原地迁移目录前的自动备份",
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
					fmt.Println("暂无目录迁移备份记录。")
					return nil
				}
				for _, b := range backups {
					fmt.Printf("%-26s  %s  %d条  %s -> %s\n",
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
					return fmt.Errorf("暂无可回滚的备份")
				}
				targetID = backups[0].BackupID
			} else {
				targetID = args[0]
			}
			m, err := agy.RollbackBackup(backupRoot, targetID)
			if err != nil {
				return err
			}
			fmt.Printf("✓ 已回滚备份 %s (%d 条会话恢复至 %s)\n", m.BackupID, len(m.SessionIDs), config.ContractHome(m.OldDir))
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagLatest, "latest", false, "回滚最近一次备份")
	return cmd
}

func resolveSessionID(cfg *config.Config, prefix string) (string, error) {
	raw, err := agy.LoadSessions(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), true)
	if err != nil {
		return "", err
	}
	prefix = strings.ToLower(prefix)
	for _, r := range raw {
		if strings.HasPrefix(strings.ToLower(r.ID), prefix) {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("未找到匹配的会话 ID: %s", prefix)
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
		})
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
