package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// LaunchKind indicates what action main.go should execute after TUI exits.
type LaunchKind int

const (
	LaunchNone LaunchKind = iota
	LaunchResume
)

// LaunchAction carries parameters for exec-ing agy after restoring the terminal.
type LaunchAction struct {
	Kind    LaunchKind
	ID      string
	WorkDir string
	AddDir  string
}

type tabItem struct {
	ID    string
	Label string
	Color string
}

type tabRegion struct {
	StartX int
	EndX   int
	ID     string
}

type listEntryKind int

const (
	entryGroupHeader listEntryKind = iota
	entrySession
)

type listEntry struct {
	Kind       listEntryKind
	GroupIdx   int
	SessionIdx int
	Height     int
}

type renderedHitbox struct {
	EntryIdx int
	StartY   int
	EndY     int
}

type toastExpiredMsg struct{ seq int }

type autoRefreshTickMsg struct{}

type maintDoneMsg struct {
	id      string
	isClean bool
	out     string
	err     error
}

const (
	usageFetchTimeout    = 20 * time.Second
	usageRefreshCooldown = 20 * time.Second
)

type usageStartMsg struct{}

type usageFetchedMsg struct {
	snap   *agy.UsageSnapshot
	err    error
	manual bool
}

type usageRegion struct {
	StartX int
	EndX   int
	Active bool
}

// Model is the root Bubble Tea model for agys.
type Model struct {
	cfg       *config.Config
	cfgPath   string
	metaStore *store.Store
	theme     Theme

	allSessions []model.Session
	filtered    []model.Session
	groups      []model.ProjectGroup
	entries     []listEntry
	collapsed   map[string]bool
	hitboxes    []renderedHitbox

	metaMap         map[string]store.SessionMeta
	desktopProjects map[string]agy.DesktopProject
	ftsHits         map[string]agy.FTSHit
	excerpts   map[string]string
	counts     map[string]int
	tabs       []tabItem
	tabRegions []tabRegion

	filter        model.FilterState
	searchInput   textinput.Model
	searchFocused bool
	showPreview   bool

	suggestKind     suggestKind
	suggestItems    []suggestItem
	suggestCursor   int
	suggestTokStart int
	suggestTokEnd   int
	suggestBoxH     int

	cursor       int
	scrollOffset int
	width        int
	height       int

	activeModal  modalKind
	tagModal     tagModalState
	sectionModal sectionModalState
	filterModal  filterModalState
	dirModal     dirModalState
	projectModal projectModalState
	inputModal   inputModalState
	pathsModal   pathsModalState
	maintModal   maintModalState
	sortModal    sortModalState

	toastText string
	toastErr  bool
	toastSeq  int

	lastDataFP    string
	cursorTracker *CursorTracker

	usageSnap    *agy.UsageSnapshot
	usageLoading bool
	usageErr     string
	usageLastTry time.Time
	usageRegion  usageRegion
	usageFetcher   func(context.Context) (*agy.UsageSnapshot, error)
	openDesktopApp func() error

	launchDir     string
	pendingLaunch *LaunchAction
}

// SetCursorTracker attaches a CursorTracker to synchronize the terminal hardware cursor for IME.
func (m *Model) SetCursorTracker(ct *CursorTracker) {
	m.cursorTracker = ct
}

// NewModel constructs the TUI model with initial loaded sessions.
func NewModel(cfg *config.Config, cfgPath string, metaStore *store.Store, initialFilter model.FilterState) (Model, error) {
	ti := textinput.New()
	ti.Placeholder = i18n.T("Search title / path / #tag / sec:work / @path / ft:body...", "搜索标题 / 路径 / #标签 / sec:work / @路径 / ft:正文...")
	ti.CharLimit = 200
	ti.Width = 50

	collapsed, err := metaStore.LoadCollapsedGroups()
	if err != nil || collapsed == nil {
		collapsed = make(map[string]bool)
	}
	if val, ok, err := metaStore.GetUIState("group_by_project"); err == nil && ok {
		initialFilter.GroupByProject = (val == "true")
	}
	if val, ok, err := metaStore.GetUIState("sort_field"); err == nil && ok {
		if sf, valid := model.ParseSortField(val); valid {
			initialFilter.Sort = sf
		}
	}
	if val, ok, err := metaStore.GetUIState("sort_asc"); err == nil && ok {
		initialFilter.SortAsc = (val == "true")
	}

	launchDir := ""
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		launchDir = config.CanonicalCasePath(cwd)
	}

	m := Model{
		cfg:            cfg,
		cfgPath:        cfgPath,
		metaStore:      metaStore,
		theme:          DefaultTheme(),
		filter:         initialFilter,
		searchInput:    ti,
		showPreview:    true,
		collapsed:      collapsed,
		excerpts:       make(map[string]string),
		usageFetcher:   agy.FetchUsage,
		openDesktopApp: agy.OpenDesktopApp,
		launchDir:      launchDir,
	}
	if metaStore != nil && cfg.UsageEnabled() {
		if raw, ok, err := metaStore.GetUIState("usage_cache"); err == nil && ok && raw != "" {
			var cached agy.UsageSnapshot
			if json.Unmarshal([]byte(raw), &cached) == nil && len(cached.Groups) > 0 {
				m.usageSnap = &cached
			}
		}
	}
	(&m).buildTabs()
	if err := (&m).reloadAllSessions(); err != nil {
		return Model{}, err
	}
	m.lastDataFP = agy.DataFingerprint(config.ExpandHome(cfg.CLIHome), config.ExpandHome(cfg.AppHome), m.filter.DesktopMode)
	return m, nil
}

func (m Model) activeHome() string {
	if m.cfg == nil {
		return ""
	}
	if m.filter.DesktopMode {
		return config.ExpandHome(m.cfg.AppHome)
	}
	return config.ExpandHome(m.cfg.CLIHome)
}

// PendingLaunch returns any action requested by the user upon TUI exit.
func (m Model) PendingLaunch() *LaunchAction {
	return m.pendingLaunch
}

func (m *Model) buildTabs() {
	tabs := []tabItem{{ID: model.SectionAll, Label: i18n.T("All", "全部")}}
	for _, sec := range m.cfg.Sections {
		tabs = append(tabs, tabItem{ID: sec.ID, Label: sec.Name, Color: sec.Color})
	}
	tabs = append(tabs, tabItem{ID: model.SectionUnassigned, Label: i18n.T("Unassigned", "未分类")})
	m.tabs = tabs
}

func (m *Model) reloadAllSessions() error {
	cliHome := config.ExpandHome(m.cfg.CLIHome)
	appHome := config.ExpandHome(m.cfg.AppHome)
	raw, err := agy.LoadSessions(cliHome, appHome, m.filter.DesktopMode)
	if err != nil {
		return err
	}
	metaMap, err := m.metaStore.LoadAll()
	if err != nil {
		return err
	}
	m.metaMap = metaMap
	m.allSessions = model.BuildSessions(raw, metaMap, m.cfg)
	if appHome != "" {
		m.desktopProjects = agy.LoadDesktopProjectMap(agy.DefaultProjectsDir(appHome))
		model.AttachDesktopProjects(m.allSessions, m.desktopProjects)
	}
	m.counts = model.SectionCounts(m.allSessions, m.filter.DesktopMode, m.filter.ShowEmpty)
	m.applyFilter()
	return nil
}

func (m *Model) reloadMetaAndApply() {
	metaMap, err := m.metaStore.LoadAll()
	if err != nil {
		return
	}
	m.metaMap = metaMap
	raw := make([]agy.RawSession, len(m.allSessions))
	for i, s := range m.allSessions {
		raw[i] = s.Raw
	}
	m.allSessions = model.BuildSessions(raw, metaMap, m.cfg)
	model.AttachDesktopProjects(m.allSessions, m.desktopProjects)
	m.counts = model.SectionCounts(m.allSessions, m.filter.DesktopMode, m.filter.ShowEmpty)
	m.applyFilter()
}

func (m *Model) applyFilter() {
	m.filter.Query = m.searchInput.Value()
	ftQuery := model.EffectiveFullTextQuery(m.filter)
	if ftQuery != "" {
		dbPath := filepath.Join(m.activeHome(), "conversation_summaries.db")
		hits, err := agy.SearchFullText(dbPath, ftQuery, 200)
		if err == nil {
			m.ftsHits = hits
		}
	} else {
		m.ftsHits = nil
	}

	m.filtered = model.ApplyFilter(m.allSessions, m.filter, m.ftsHits, time.Now())
	m.rebuildEntries()
}

func (m *Model) persistSortState() {
	if m.metaStore == nil {
		return
	}
	_ = m.metaStore.SetUIState("sort_field", m.filter.Sort.Key())
	val := "false"
	if m.filter.SortAsc {
		val = "true"
	}
	_ = m.metaStore.SetUIState("sort_asc", val)
}

func (m *Model) rebuildEntries() {
	var prevSessionID string
	var prevGroupKey string
	if s, ok := m.selectedSession(); ok {
		prevSessionID = s.Raw.ID
	} else if g, ok := m.selectedGroupHeader(); ok {
		prevGroupKey = g.Key
	}

	m.entries = m.entries[:0]
	if m.filter.GroupByProject {
		m.groups = model.PrioritizeCurrentDirGroup(model.BuildProjectGroups(m.filtered, m.filter.Sort, m.filter.SortAsc), m.launchDir)
		for gi := range m.groups {
			h := 1
			if gi > 0 {
				h = 2 // top spacer line before subsequent groups
			}
			m.entries = append(m.entries, listEntry{
				Kind:       entryGroupHeader,
				GroupIdx:   gi,
				SessionIdx: -1,
				Height:     h,
			})
			if !m.collapsed[m.groups[gi].Key] {
				for si := range m.groups[gi].Sessions {
					m.entries = append(m.entries, listEntry{
						Kind:       entrySession,
						GroupIdx:   gi,
						SessionIdx: si,
						Height:     1,
					})
				}
			}
		}
	} else {
		m.groups = nil
		for si := range m.filtered {
			m.entries = append(m.entries, listEntry{
				Kind:       entrySession,
				GroupIdx:   -1,
				SessionIdx: si,
				Height:     3, // 2-line card + 1 spacer
			})
		}
	}

	// Restore selection if still visible; otherwise land on first session row.
	restored := false
	if prevSessionID != "" {
		for idx, e := range m.entries {
			if e.Kind == entrySession {
				if s, ok := m.entrySession(e); ok && s.Raw.ID == prevSessionID {
					m.cursor = idx
					restored = true
					break
				}
			}
		}
	} else if prevGroupKey != "" {
		for idx, e := range m.entries {
			if e.Kind == entryGroupHeader && m.groups[e.GroupIdx].Key == prevGroupKey {
				m.cursor = idx
				restored = true
				break
			}
		}
	}
	if !restored {
		m.cursor = 0
		if m.filter.GroupByProject && len(m.groups) > 0 && m.groups[0].IsCurrentDir && m.collapsed[m.groups[0].Key] {
			// Keep cursor on the collapsed current-directory group header.
		} else {
			for idx, e := range m.entries {
				if e.Kind == entrySession {
					m.cursor = idx
					break
				}
			}
		}
	}
	if m.cursor >= len(m.entries) {
		m.cursor = max(0, len(m.entries)-1)
	}
	m.ensureVisible()
	m.loadSelectedExcerpt()
}

func (m Model) entrySession(e listEntry) (model.Session, bool) {
	if e.Kind != entrySession {
		return model.Session{}, false
	}
	if m.filter.GroupByProject {
		if e.GroupIdx >= 0 && e.GroupIdx < len(m.groups) && e.SessionIdx >= 0 && e.SessionIdx < len(m.groups[e.GroupIdx].Sessions) {
			return m.groups[e.GroupIdx].Sessions[e.SessionIdx], true
		}
		return model.Session{}, false
	}
	if e.SessionIdx >= 0 && e.SessionIdx < len(m.filtered) {
		return m.filtered[e.SessionIdx], true
	}
	return model.Session{}, false
}

func (m Model) selectedEntry() (listEntry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.entries) {
		return listEntry{}, false
	}
	return m.entries[m.cursor], true
}

func (m Model) selectedSession() (model.Session, bool) {
	e, ok := m.selectedEntry()
	if !ok {
		return model.Session{}, false
	}
	return m.entrySession(e)
}

func (m Model) selectedGroupHeader() (model.ProjectGroup, bool) {
	e, ok := m.selectedEntry()
	if !ok || e.Kind != entryGroupHeader {
		return model.ProjectGroup{}, false
	}
	if e.GroupIdx < 0 || e.GroupIdx >= len(m.groups) {
		return model.ProjectGroup{}, false
	}
	return m.groups[e.GroupIdx], true
}

func (m *Model) loadSelectedExcerpt() {
	s, ok := m.selectedSession()
	if !ok {
		return
	}
	if _, exists := m.excerpts[s.Raw.ID]; exists {
		return
	}
	dbPath := s.Raw.OriginDBPath
	if dbPath == "" {
		dbPath = filepath.Join(m.activeHome(), "conversation_summaries.db")
	}
	if excerpt, err := agy.FetchPromptExcerpt(dbPath, s.Raw.ID); err == nil {
		m.excerpts[s.Raw.ID] = excerpt
	} else {
		m.excerpts[s.Raw.ID] = ""
	}
}

func autoRefreshTickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return autoRefreshTickMsg{}
	})
}

func (m *Model) triggerUsageFetch(force bool) tea.Cmd {
	if !force && m.cfg != nil && !m.cfg.UsageEnabled() {
		return nil
	}
	if m.usageFetcher == nil || m.usageLoading {
		return nil
	}
	if !force && !m.usageLastTry.IsZero() && time.Since(m.usageLastTry) < usageRefreshCooldown {
		return nil
	}
	m.usageLoading = true
	m.usageLastTry = time.Now()
	fetcher := m.usageFetcher
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), usageFetchTimeout)
		defer cancel()
		snap, err := fetcher(ctx)
		return usageFetchedMsg{snap: snap, err: err, manual: force}
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(autoRefreshTickCmd(), func() tea.Msg {
		return usageStartMsg{}
	})
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.searchInput.Width = max(20, min(72, m.width-34))
		m.ensureVisible()
		return m, nil

	case toastExpiredMsg:
		if msg.seq == m.toastSeq {
			m.toastText = ""
		}
		return m, nil

	case autoRefreshTickMsg:
		if m.activeModal == modalNone && m.cfg != nil {
			fp := agy.DataFingerprint(config.ExpandHome(m.cfg.CLIHome), config.ExpandHome(m.cfg.AppHome), m.filter.DesktopMode)
			if fp != "" && fp != m.lastDataFP {
				m.lastDataFP = fp
				m.excerpts = make(map[string]string)
				if err := (&m).reloadAllSessions(); err == nil {
					return m, tea.Batch(autoRefreshTickCmd(), m.showToast(i18n.T("↻ Synced latest sessions", "↻ 已同步最新会话"), false))
				}
			}
		}
		return m, autoRefreshTickCmd()

	case maintDoneMsg:
		if msg.err != nil {
			return m, m.showToast(i18n.T("Action failed: ", "维护执行失败: ")+msg.err.Error(), true)
		}
		if msg.isClean && m.metaStore != nil {
			_ = m.metaStore.DeleteSession(msg.id)
		}
		m.excerpts = make(map[string]string)
		_ = m.reloadAllSessions()
		if m.cfg != nil {
			m.lastDataFP = agy.DataFingerprint(config.ExpandHome(m.cfg.CLIHome), config.ExpandHome(m.cfg.AppHome), m.filter.DesktopMode)
		}
		if msg.isClean {
			return m, m.showToast(i18n.T("✓ Session deleted", "✓ 已删除会话"), false)
		}
		return m, m.showToast(i18n.T("✓ Session compacted", "✓ 已压缩会话"), false)

	case usageStartMsg:
		if m.filter.SectionID != model.SectionAll {
			m.syncTabTitle()
		}
		return m, m.triggerUsageFetch(false)

	case usageFetchedMsg:
		m.usageLoading = false
		if msg.err == nil && msg.snap != nil {
			m.usageSnap = msg.snap
			m.usageErr = ""
			if m.metaStore != nil {
				if b, err := json.Marshal(msg.snap); err == nil {
					_ = m.metaStore.SetUIState("usage_cache", string(b))
				}
			}
		} else if msg.err != nil {
			m.usageErr = msg.err.Error()
		}
		return m, nil

	case tea.MouseMsg:
		if m.activeModal != modalNone {
			return m, nil
		}
		return (&m).handleMouse(msg)

	case tea.KeyMsg:
		if m.activeModal != modalNone {
			return m.updateModal(msg)
		}
		if m.searchFocused {
			return m.updateSearchInput(msg)
		}
		return m.updateNormal(msg)

	default:
		// Forward blink and internal ticks to whichever textinput is currently active.
		var cmd tea.Cmd
		if m.activeModal == modalSection && m.sectionModal.Mode == sectionModeCreate {
			if m.sectionModal.Field == 0 {
				m.sectionModal.NameInput, cmd = m.sectionModal.NameInput.Update(msg)
				return m, cmd
			}
			if m.sectionModal.Field == 1 {
				m.sectionModal.IDInput, cmd = m.sectionModal.IDInput.Update(msg)
				return m, cmd
			}
		}
		if m.activeModal == modalTag {
			m.tagModal.Input, cmd = m.tagModal.Input.Update(msg)
			return m, cmd
		}
		if m.activeModal == modalDir && m.dirModal.Mode == 0 {
			m.dirModal.Input, cmd = m.dirModal.Input.Update(msg)
			return m, cmd
		}
		if m.activeModal == modalInput {
			m.inputModal.Input, cmd = m.inputModal.Input.Update(msg)
			return m, cmd
		}
		if m.searchFocused {
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.activeModal {
	case modalTag:
		return m.updateTagModal(msg)
	case modalSection:
		return m.updateSectionModal(msg)
	case modalFilter:
		return m.updateFilterModal(msg)
	case modalDir:
		return m.updateDirModal(msg)
	case modalProject:
		return m.updateProjectModal(msg)
	case modalInput:
		return m.updateInputModal(msg)
	case modalPaths:
		return m.updatePathsModal(msg)
	case modalMaint:
		return m.updateMaintModal(msg)
	case modalSort:
		return m.updateSortModal(msg)
	case modalUsage:
		return m.updateUsageModal(msg)
	case modalHelp:
		if msg.String() == "esc" || msg.String() == "?" || msg.String() == "？" || msg.String() == "q" {
			m.activeModal = modalNone
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateSearchInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searchFocused = false
		m.searchInput.Blur()
		m.clearSuggestions()
		return m, nil
	case "up", "ctrl+p":
		if m.suggestKind != suggestNone && len(m.suggestItems) > 0 {
			if m.suggestCursor > 0 {
				m.suggestCursor--
			}
			return m, nil
		}
	case "down", "ctrl+n":
		if m.suggestKind != suggestNone && len(m.suggestItems) > 0 {
			if m.suggestCursor < len(m.suggestItems)-1 {
				m.suggestCursor++
			}
			return m, nil
		}
	case "tab":
		if m.acceptSuggestion() {
			return m, nil
		}
	case "enter":
		if m.suggestKind != suggestNone && len(m.suggestItems) > 0 {
			runes := []rune(m.searchInput.Value())
			curTok := ""
			if m.suggestTokStart >= 0 && m.suggestTokEnd <= len(runes) && m.suggestTokStart <= m.suggestTokEnd {
				curTok = string(runes[m.suggestTokStart:m.suggestTokEnd])
			}
			if curTok != m.suggestItems[m.suggestCursor].Insert && m.acceptSuggestion() {
				return m, nil
			}
		}
		m.searchFocused = false
		m.searchInput.Blur()
		m.clearSuggestions()
		m.applyFilter()
		return m, nil
	case "ctrl+f":
		m.filter.FullTextMode = !m.filter.FullTextMode
		m.applyFilter()
		m.refreshSuggestions()
		return m, nil
	case "ctrl+l":
		m.searchInput.SetValue("")
		m.applyFilter()
		m.refreshSuggestions()
		return m, nil
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.applyFilter()
	m.refreshSuggestions()
	return m, cmd
}

func (m Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "up", "k":
		m.moveCursor(-1)
		return m, nil
	case "down", "j":
		m.moveCursor(1)
		return m, nil
	case "home":
		m.cursor = 0
		m.ensureVisible()
		m.loadSelectedExcerpt()
		return m, nil
	case "G", "end":
		m.cursor = max(0, len(m.entries)-1)
		m.ensureVisible()
		m.loadSelectedExcerpt()
		return m, nil
	case "ctrl+u", "pgup":
		m.moveCursor(-max(1, m.listViewportHeight()/3))
		return m, nil
	case "ctrl+d", "pgdown":
		m.moveCursor(max(1, m.listViewportHeight()/3))
		return m, nil

	case "left", "h":
		if !m.filter.GroupByProject {
			return m, nil
		}
		e, ok := m.selectedEntry()
		if !ok {
			return m, nil
		}
		if e.Kind == entrySession {
			// Jump to parent group header.
			for i := m.cursor - 1; i >= 0; i-- {
				if m.entries[i].Kind == entryGroupHeader && m.entries[i].GroupIdx == e.GroupIdx {
					m.cursor = i
					m.ensureVisible()
					break
				}
			}
			return m, nil
		}
		if e.Kind == entryGroupHeader {
			key := m.groups[e.GroupIdx].Key
			if !m.collapsed[key] {
				m.collapsed[key] = true
				m.persistCollapseState()
				m.rebuildEntries()
			}
		}
		return m, nil

	case "right", "l", " ":
		if !m.filter.GroupByProject {
			return m, nil
		}
		if g, ok := m.selectedGroupHeader(); ok {
			if msg.String() == " " {
				m.collapsed[g.Key] = !m.collapsed[g.Key]
			} else {
				m.collapsed[g.Key] = false
			}
			m.persistCollapseState()
			m.rebuildEntries()
		}
		return m, nil

	case "m", "M":
		m.filter.GroupByProject = !m.filter.GroupByProject
		if m.metaStore != nil {
			val := "false"
			if m.filter.GroupByProject {
				val = "true"
			}
			_ = m.metaStore.SetUIState("group_by_project", val)
		}
		m.rebuildEntries()
		if m.filter.GroupByProject {
			return m, m.showToast(i18n.T("View: Grouped by project", "视图: 按项目目录汇集"), false)
		}
		return m, m.showToast(i18n.T("View: Timeline", "视图: 按时间线平铺"), false)

	case "z", "Z":
		if !m.filter.GroupByProject {
			return m, m.showToast(i18n.T("Press m to switch to Project view first", "请先按 m 切换到项目分组视图"), true)
		}
		if len(m.groups) == 0 {
			return m, nil
		}
		allCollapsed := true
		for _, g := range m.groups {
			if !m.collapsed[g.Key] {
				allCollapsed = false
				break
			}
		}
		for _, g := range m.groups {
			if !allCollapsed {
				m.collapsed[g.Key] = true
			} else {
				delete(m.collapsed, g.Key)
			}
		}
		m.persistCollapseState()
		m.rebuildEntries()
		if !allCollapsed {
			return m, m.showToast(i18n.Tf("Folded all %d project groups", "已折叠全部 %d 个项目组", len(m.groups)), false)
		}
		return m, m.showToast(i18n.Tf("Unfolded all %d project groups", "已展开全部 %d 个项目组", len(m.groups)), false)

	case "/", "／", "、":
		m.searchFocused = true
		blinkCmd := m.searchInput.Focus()
		m.refreshSuggestions()
		return m, blinkCmd

	case "ctrl+f":
		m.filter.FullTextMode = !m.filter.FullTextMode
		m.searchFocused = true
		blinkCmd := m.searchInput.Focus()
		m.applyFilter()
		m.refreshSuggestions()
		if m.filter.FullTextMode {
			return m, tea.Batch(blinkCmd, m.showToast(i18n.T("Switched to FTS5 full-text search", "已切换到 FTS5 对话正文全文检索"), false))
		}
		return m, tea.Batch(blinkCmd, m.showToast(i18n.T("Switched to fuzzy title/path search", "已切换到模糊标题/路径搜索"), false))

	case "ctrl+l":
		m.searchInput.SetValue("")
		m.filter.PinnedOnly = false
		m.filter.RunningOnly = false
		m.filter.MissingDirOnly = false
		m.filter.TimeWindow = ""
		m.filter.ArchivedFilter = ""
		m.filter.SelectedTags = nil
		m.applyFilter()
		return m, m.showToast(i18n.T("Cleared search and filters", "已清空搜索与筛选"), false)

	case "tab":
		m.cycleTab(1)
		return m, nil
	case "shift+tab":
		m.cycleTab(-1)
		return m, nil
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(msg.String()[0]-'0') - 1
		if idx >= 0 && idx < len(m.tabs) {
			m.filter.SectionID = m.tabs[idx].ID
			m.applyFilter()
			m.syncTabTitle()
		}
		return m, nil

	case "enter":
		if g, ok := m.selectedGroupHeader(); ok {
			m.collapsed[g.Key] = !m.collapsed[g.Key]
			m.persistCollapseState()
			m.rebuildEntries()
			return m, nil
		}
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		if !s.IsCLI {
			copyText := s.DisplayTitle
			if copyText == "" {
				copyText = s.Raw.ID
			}
			_ = CopyToClipboard(copyText)
			if m.openDesktopApp != nil {
				if err := m.openDesktopApp(); err == nil {
					return m, m.showToast(i18n.T("✓ Opened Antigravity App (title copied for search)", "✓ 已打开 Antigravity App，并复制标题便于搜索"), false)
				}
			}
			return m, m.showToast(i18n.T("✓ Copied session title (open in Antigravity App)", "✓ 已复制会话标题（请在 Antigravity App 中打开）"), false)
		}
		var addDir string
		if s.Meta.OverrideDir != "" {
			addDir = config.ExpandHome(s.Meta.OverrideDir)
		}
		m.pendingLaunch = &LaunchAction{
			Kind:    LaunchResume,
			ID:      s.Raw.ID,
			WorkDir: s.EffectiveDir,
			AddDir:  addDir,
		}
		return m, tea.Quit

	case "y":
		dir := m.activeDir()
		if dir == "" {
			return m, m.showToast(i18n.T("No workspace directory for this item", "当前选中项没有关联目录"), true)
		}
		if err := CopyToClipboard(dir); err != nil {
			return m, m.showToast(i18n.T("Copy failed: ", "复制失败: ")+err.Error(), true)
		}
		return m, m.showToast(i18n.T("✓ Copied path: ", "✓ 已复制路径: ")+config.ContractHome(dir), false)

	case "Y":
		m.openPathsModal()
		return m, nil

	case "c":
		dir := m.activeDir()
		if dir == "" {
			return m, m.showToast(i18n.T("No workspace directory for this item", "当前选中项没有关联目录"), true)
		}
		cmdStr := fmt.Sprintf("cd '%s'", strings.ReplaceAll(dir, "'", `'\''`))
		if err := CopyToClipboard(cmdStr); err != nil {
			return m, m.showToast(i18n.T("Copy failed: ", "复制失败: ")+err.Error(), true)
		}
		return m, m.showToast(i18n.T("✓ Copied cd command", "✓ 已复制 cd 命令"), false)

	case "C":
		s, ok := m.selectedSession()
		if !ok {
			return m, m.showToast(i18n.T("Select a session first", "请先选中一条具体会话"), true)
		}
		if !s.IsCLI {
			if err := CopyToClipboard(s.Raw.ID); err != nil {
				return m, m.showToast(i18n.T("Copy failed: ", "复制失败: ")+err.Error(), true)
			}
			return m, m.showToast(i18n.T("✓ Copied session ID: ", "✓ 已复制会话 ID: ")+s.Raw.ID, false)
		}
		cmdStr := "agy --resume " + s.Raw.ID
		if err := CopyToClipboard(cmdStr); err != nil {
			return m, m.showToast(i18n.T("Copy failed: ", "复制失败: ")+err.Error(), true)
		}
		return m, m.showToast(i18n.T("✓ Copied command: ", "✓ 已复制命令: ")+cmdStr, false)

	case "o":
		dir := m.activeDir()
		if dir == "" {
			return m, m.showToast(i18n.T("No workspace directory for this item", "当前选中项没有关联目录"), true)
		}
		if err := agy.OpenDirectory(dir, m.cfg.OpenCommand); err != nil {
			return m, m.showToast(i18n.T("Open directory failed: ", "打开目录失败: ")+err.Error(), true)
		}
		return m, m.showToast(i18n.T("✓ Opened directory", "✓ 已打开目录"), false)

	case "p":
		s, ok := m.selectedSession()
		if !ok {
			return m, m.showToast(i18n.T("Select a session first", "请先选中一条具体会话"), true)
		}
		pinned, err := m.metaStore.TogglePin(s.Raw.ID)
		if err != nil {
			return m, m.showToast(i18n.T("Pin failed: ", "置顶失败: ")+err.Error(), true)
		}
		m.reloadMetaAndApply()
		if pinned {
			return m, m.showToast(i18n.T("★ Session pinned", "★ 已置顶会话"), false)
		}
		return m, m.showToast(i18n.T("Unpinned session", "已取消置顶"), false)

	case "P":
		m.openProjectModal()
		return m, nil

	case "t":
		m.openTagModal()
		return m, nil
	case "g":
		m.openSectionModal()
		return m, nil
	case "f":
		m.openFilterModal()
		return m, nil
	case "d":
		m.openDirModal()
		return m, nil
	case "R":
		return m, m.openInputModal(inputAlias)
	case "n", "N":
		return m, m.openInputModal(inputNote)
	case "x":
		m.openMaintModal()
		return m, nil
	case "?", "？":
		m.activeModal = modalHelp
		return m, nil

	case "s":
		m.openSortModal()
		return m, nil

	case "S":
		m.filter.SortAsc = !m.filter.SortAsc
		m.applyFilter()
		m.persistSortState()
		return m, m.showToast(i18n.T("Sort: ", "排序: ")+m.filter.Sort.LabelWithOrder(m.filter.SortAsc), false)

	case "a":
		m.filter.DesktopMode = !m.filter.DesktopMode
		m.excerpts = make(map[string]string)
		_ = m.reloadAllSessions()
		if m.cfg != nil {
			m.lastDataFP = agy.DataFingerprint(config.ExpandHome(m.cfg.CLIHome), config.ExpandHome(m.cfg.AppHome), m.filter.DesktopMode)
		}
		if m.filter.DesktopMode {
			return m, m.showToast(i18n.T("Switched to Desktop sessions", "已切换到 Desktop 会话"), false)
		}
		return m, m.showToast(i18n.T("Switched to CLI sessions", "已切换到 CLI 会话"), false)

	case "v":
		m.showPreview = !m.showPreview
		return m, nil

	case "u":
		m.activeModal = modalUsage
		if m.usageSnap == nil && !m.usageLoading {
			return m, m.triggerUsageFetch(true)
		}
		return m, nil

	case "r":
		m.excerpts = make(map[string]string)
		if err := m.reloadAllSessions(); err != nil {
			return m, m.showToast(i18n.T("Refresh failed: ", "刷新失败: ")+err.Error(), true)
		}
		if m.cfg != nil {
			m.lastDataFP = agy.DataFingerprint(config.ExpandHome(m.cfg.CLIHome), config.ExpandHome(m.cfg.AppHome), m.filter.DesktopMode)
		}
		return m, tea.Batch(m.showToast(i18n.T("✓ Session list refreshed", "✓ 已刷新会话列表"), false), m.triggerUsageFetch(false))
	}
	return m, nil
}

func (m Model) activeDir() string {
	if g, ok := m.selectedGroupHeader(); ok {
		return g.Dir
	}
	if s, ok := m.selectedSession(); ok {
		return s.EffectiveDir
	}
	return ""
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.moveCursor(-1)
		return m, nil
	case tea.MouseButtonWheelDown:
		m.moveCursor(1)
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		// Click on top tab bar (y == 0)
		if msg.Y == 0 {
			for _, tr := range m.tabRegions {
				if msg.X >= tr.StartX && msg.X <= tr.EndX {
					m.filter.SectionID = tr.ID
					m.applyFilter()
					m.syncTabTitle()
					return m, nil
				}
			}
			if m.usageRegion.Active && msg.X >= m.usageRegion.StartX && msg.X <= m.usageRegion.EndX {
				m.activeModal = modalUsage
				if m.usageSnap == nil && !m.usageLoading {
					return m, m.triggerUsageFetch(true)
				}
				return m, nil
			}
		}
		// Click inside list pane using exact rendered entry hitboxes
		for _, hb := range m.hitboxes {
			if msg.Y >= hb.StartY && msg.Y <= hb.EndY {
				wasSelected := m.cursor == hb.EntryIdx
				m.cursor = hb.EntryIdx
				m.ensureVisible()
				m.loadSelectedExcerpt()
				if e, ok := m.selectedEntry(); ok && e.Kind == entryGroupHeader && wasSelected {
					key := m.groups[e.GroupIdx].Key
					m.collapsed[key] = !m.collapsed[key]
					m.persistCollapseState()
					m.rebuildEntries()
				}
				return m, nil
			}
		}
	}
	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if len(m.entries) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.entries) {
		m.cursor = len(m.entries) - 1
	}
	m.ensureVisible()
	m.loadSelectedExcerpt()
}

func (m *Model) cycleTab(dir int) {
	if len(m.tabs) == 0 {
		return
	}
	cur := 0
	for i, t := range m.tabs {
		if t.ID == m.filter.SectionID {
			cur = i
			break
		}
	}
	next := (cur + dir + len(m.tabs)) % len(m.tabs)
	m.filter.SectionID = m.tabs[next].ID
	m.applyFilter()
	m.syncTabTitle()
}

func (m Model) syncTabTitle() {
	if !agy.IsTerminalFile(os.Stdout) {
		return
	}
	if m.filter.SectionID == model.SectionAll {
		agy.SetTerminalTitle(os.Stdout, i18n.T("agys · Sessions", "agys · 会话"))
		return
	}
	for _, t := range m.tabs {
		if t.ID == m.filter.SectionID {
			agy.SetTerminalTitle(os.Stdout, "agys · "+t.Label)
			return
		}
	}
	agy.SetTerminalTitle(os.Stdout, i18n.T("agys · Sessions", "agys · 会话"))
}

func (m Model) listViewportHeight() int {
	// topbar(1) + search(3) + suggestBoxH + footer(1) + panel borders(2) + panel header(1) + divider(1)
	return max(2, m.height-9-m.suggestBoxH)
}

func (m *Model) ensureVisible() {
	if len(m.entries) == 0 {
		m.scrollOffset = 0
		return
	}
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	}
	availH := m.listViewportHeight()
	for m.scrollOffset < m.cursor {
		used := 0
		for i := m.scrollOffset; i <= m.cursor; i++ {
			used += m.entryRenderedHeight(i)
		}
		if used <= availH {
			break
		}
		m.scrollOffset++
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

func (m Model) entryRenderedHeight(idx int) int {
	e := m.entries[idx]
	if m.filter.GroupByProject && e.Kind == entryGroupHeader && idx == m.scrollOffset {
		return 1 // top item never needs a leading blank spacer
	}
	return e.Height
}

func (m *Model) persistCollapseState() {
	if m.metaStore != nil {
		_ = m.metaStore.SaveCollapsedGroups(m.collapsed)
	}
}

func (m *Model) setToastImmediate(msg string, isErr bool) {
	m.toastText = msg
	m.toastErr = isErr
	m.toastSeq++
}

func (m *Model) showToast(msg string, isErr bool) tea.Cmd {
	m.setToastImmediate(msg, isErr)
	seq := m.toastSeq
	return tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg {
		return toastExpiredMsg{seq: seq}
	})
}

func runMaintCmd(id string, isClean bool) tea.Cmd {
	return func() tea.Msg {
		var out string
		var err error
		if isClean {
			out, err = agy.RunClean(id)
		} else {
			out, err = agy.RunCompact(id)
		}
		return maintDoneMsg{id: id, isClean: isClean, out: out, err: err}
	}
}

func (m Model) activeTagCounts() []store.TagCount {
	if m.metaStore == nil {
		return nil
	}
	validIDs := make(map[string]bool, len(m.allSessions))
	for _, s := range m.allSessions {
		if m.filter.DesktopMode == s.IsCLI {
			continue
		}
		if !m.filter.ShowEmpty && model.IsEmptyGhostSession(s) {
			continue
		}
		validIDs[s.Raw.ID] = true
	}
	tags, err := m.metaStore.ListTagsForSessions(validIDs)
	if err != nil {
		return nil
	}
	return tags
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return i18n.T("Loading...", "加载中...")
	}

	if m.activeModal != modalNone {
		return m.renderWithModalOverlay()
	}

	topBar := m.renderTopBar()
	searchBar := m.renderSearchBar()
	suggestBox, suggestH := m.renderSuggestBox()
	m.suggestBoxH = suggestH
	m.ensureVisible()
	body := m.renderBody()
	footer := m.renderFooter()

	if suggestH > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topBar, searchBar, suggestBox, body, footer)
	}
	return lipgloss.JoinVertical(lipgloss.Left, topBar, searchBar, body, footer)
}

func (m Model) renderWithModalOverlay() string {
	var modalStr string
	inputLineRel := -1
	cursorOff := -1
	colPad := 3
	switch m.activeModal {
	case modalTag:
		modalStr, cursorOff = m.renderTagModal()
		inputLineRel = 2
	case modalSection:
		modalStr, inputLineRel, cursorOff = m.renderSectionModal()
		colPad = 5 // border(1) + padLeft(2) + rail("┃ ", 2)
	case modalFilter:
		modalStr = m.renderFilterModal()
	case modalDir:
		modalStr, cursorOff = m.renderDirModal()
		inputLineRel = 2
	case modalProject:
		modalStr = m.renderProjectModal()
	case modalInput:
		modalStr, inputLineRel, cursorOff = m.renderInputModal()
		colPad = 5 // border(1) + padLeft(2) + rail("┃ ", 2)
	case modalPaths:
		modalStr = m.renderPathsModal()
	case modalMaint:
		modalStr = m.renderMaintModal()
	case modalSort:
		modalStr = m.renderSortModal()
	case modalUsage:
		modalStr = m.renderUsageModal()
	case modalHelp:
		modalStr = m.renderHelpModal()
	}

	content := modalStr
	if m.toastText != "" {
		maxToastW := max(24, min(m.width-6, max(lipgloss.Width(modalStr), 64)))
		toastMsg := truncateWidth(m.toastText, maxToastW)
		toastPill := m.theme.ToastOK.Render(toastMsg)
		if m.toastErr {
			toastPill = m.theme.ToastErr.Render(toastMsg)
		}
		content = lipgloss.JoinVertical(lipgloss.Center, modalStr, "", toastPill)
	}

	if m.cursorTracker != nil {
		if cursorOff >= 0 && inputLineRel >= 0 {
			modalW := lipgloss.Width(modalStr)
			totalH := lipgloss.Height(content)
			topRow := max(1, (m.height-totalH)/2+1)
			leftCol := max(1, (m.width-modalW)/2+1)
			row := min(m.height, topRow+2+inputLineRel)
			col := min(m.width, max(1, leftCol+colPad+cursorOff))
			m.cursorTracker.Set(true, row, col)
		} else {
			m.cursorTracker.Set(false, 0, 0)
		}
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m *Model) renderTopBar() string {
	brand := m.theme.BrandText.Render("◆ agys")
	x := lipgloss.Width(brand) + 2
	var parts []string
	parts = append(parts, brand)

	m.tabRegions = m.tabRegions[:0]
	for i, t := range m.tabs {
		cnt := m.counts[t.ID]
		label := fmt.Sprintf("%d %s · %d", i+1, t.Label, cnt)
		var rendered string
		if t.ID == m.filter.SectionID {
			rendered = m.theme.TabActive.Render(label)
		} else {
			rendered = m.theme.TabInactive.Render(label)
		}
		w := lipgloss.Width(rendered)
		m.tabRegions = append(m.tabRegions, tabRegion{StartX: x, EndX: x + w - 1, ID: t.ID})
		x += w + 1
		parts = append(parts, rendered)
	}

	left := strings.Join(parts, " ")
	viewPill := i18n.T("Projects", "项目分组")
	if !m.filter.GroupByProject {
		viewPill = i18n.T("Timeline", "时间线")
	}
	srcPill := m.theme.HeaderPill.Render("CLI")
	if m.filter.DesktopMode {
		srcPill = m.theme.HeaderPillOn.Render("Desktop")
	}
	baseRight := strings.Join([]string{
		m.theme.HeaderPill.Render(viewPill),
		srcPill,
		m.theme.HeaderPill.Render(m.filter.Sort.LabelWithOrder(m.filter.SortAsc)),
	}, " ")

	availW := m.width
	trailing := ""
	if m.width > 1 {
		availW = m.width - 1
		trailing = " "
	}

	right := baseRight
	m.usageRegion = usageRegion{}
	hasUsagePill := false
	if m.cfg == nil || m.cfg.UsageEnabled() {
		for tier := 0; tier <= 2; tier++ {
			pill, ok := m.buildUsagePill(tier)
			if !ok {
				break
			}
			if availW <= 0 || lipgloss.Width(left)+1+lipgloss.Width(baseRight)+1+lipgloss.Width(pill) <= availW {
				right = baseRight + " " + pill
				hasUsagePill = true
				break
			}
		}
	}

	gap := availW - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return truncateWidth(left+" "+right, availW) + trailing
	}
	if hasUsagePill {
		rightStartX := lipgloss.Width(left) + gap
		m.usageRegion = usageRegion{
			StartX: rightStartX + lipgloss.Width(baseRight) + 1,
			EndX:   rightStartX + lipgloss.Width(right) - 1,
			Active: true,
		}
	}
	return left + strings.Repeat(" ", gap) + right + trailing
}

func (m Model) buildUsagePill(tier int) (string, bool) {
	if m.usageSnap == nil {
		return "", false
	}
	fiveH, weekly, minPct, ok := m.usageSnap.GeminiSummary()
	if !ok {
		return "", false
	}

	var text string
	switch tier {
	case 0:
		if fiveH != nil && weekly != nil {
			text = fmt.Sprintf("u Gemini %d%%/%d%%", fiveH.RemainingPercent(), weekly.RemainingPercent())
		} else {
			text = fmt.Sprintf("u Gemini %d%%", minPct)
		}
	case 1:
		if fiveH != nil && weekly != nil {
			text = fmt.Sprintf("u G %d%%/%d%%", fiveH.RemainingPercent(), weekly.RemainingPercent())
		} else {
			text = fmt.Sprintf("u G %d%%", minPct)
		}
	default:
		text = fmt.Sprintf("u G %d%%", minPct)
	}

	style := m.theme.HeaderPill
	switch {
	case minPct < 20:
		style = m.theme.UsageDanger
	case minPct < 50:
		style = m.theme.UsageWarn
	}
	return style.Render(text), true
}

func (m Model) renderSearchBar() string {
	modeBadge := m.theme.HeaderPill.Render(i18n.T("Fuzzy", "模糊"))
	if m.filter.FullTextMode || strings.Contains(m.searchInput.Value(), "ft:") {
		modeBadge = m.theme.HeaderPillOn.Render("FTS5")
	}

	var chips []string
	if m.filter.PinnedOnly {
		chips = append(chips, i18n.T("★ Pinned", "★ 置顶"))
	}
	if m.filter.RunningOnly {
		chips = append(chips, i18n.T("● Running", "● 运行中"))
	}
	if m.filter.MissingDirOnly {
		chips = append(chips, i18n.T("✗ Missing Dir", "✗ 缺目录"))
	}
	if m.filter.TimeWindow != "" {
		chips = append(chips, "<"+m.filter.TimeWindow)
	}
	switch m.filter.ArchivedFilter {
	case "active":
		chips = append(chips, i18n.T("Active only", "仅未归档"))
	case "archived":
		chips = append(chips, i18n.T("Archived only", "仅已归档"))
	}
	for _, t := range m.filter.SelectedTags {
		chips = append(chips, "#"+t)
	}

	chipStr := ""
	if len(chips) > 0 {
		chipStr = " " + m.theme.TagChip.Render(strings.Join(chips, " · "))
	}

	icon := m.theme.MutedText.Render("⌕ ")
	if m.searchFocused {
		icon = m.theme.AccentRail.Render("⌕ ")
	}
	prefix := icon + modeBadge + "  "
	inputView, cursorOff := renderBarInputWithOffset(m.searchInput, m.searchFocused, m.theme, m.cursorTracker != nil)
	left := prefix + inputView + chipStr

	if m.cursorTracker != nil {
		if m.searchFocused && m.activeModal == modalNone {
			col := min(m.width, max(1, 3+lipgloss.Width(prefix)+cursorOff))
			m.cursorTracker.Set(true, 3, col)
		} else {
			m.cursorTracker.Set(false, 0, 0)
		}
	}

	boxW := max(20, m.width-2)
	innerW := max(16, boxW-4) // border(2) + padding(2)

	content := left
	if m.toastText != "" {
		maxToastW := max(12, innerW/2)
		toastMsg := truncateWidth(m.toastText, maxToastW)
		var toastPill string
		if m.toastErr {
			toastPill = m.theme.ToastErr.Render(toastMsg)
		} else {
			toastPill = m.theme.ToastOK.Render(toastMsg)
		}
		availLeft := max(10, innerW-lipgloss.Width(toastPill)-2)
		if lipgloss.Width(left) > availLeft {
			left = truncateWidth(left, availLeft)
		}
		gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(toastPill))
		content = left + strings.Repeat(" ", gap) + toastPill
	}

	boxStyle := m.theme.SearchBox
	if m.searchFocused {
		boxStyle = m.theme.SearchBoxOn
	}
	return boxStyle.Width(boxW).Render(content)
}

func (m *Model) renderBody() string {
	bodyHeight := max(6, m.height-5-m.suggestBoxH)
	split := m.width >= 96 && m.showPreview

	if !split {
		listW := max(24, m.width-2)
		if !m.showPreview && m.width >= 96 {
			return m.renderListPane(listW, bodyHeight)
		}
		if m.width < 96 && !m.showPreview {
			return m.renderDetailPane(listW, bodyHeight)
		}
		return m.renderListPane(listW, bodyHeight)
	}

	leftW := int(float64(m.width) * 0.52)
	rightW := m.width - leftW
	left := m.renderListPane(leftW-2, bodyHeight)
	right := m.renderDetailPane(rightW-2, bodyHeight)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m *Model) renderListPane(innerW, outerH int) string {
	now := time.Now()
	contentW := max(16, innerW-2)

	var headerText string
	if m.filter.GroupByProject {
		headerText = i18n.Tf("Projects (%d groups · %d)", "项目目录 (%d 组 · %d 条)", len(m.groups), len(m.filtered))
	} else {
		headerText = i18n.Tf("All Sessions (%d)", "全部会话 (%d)", len(m.filtered))
	}
	headerLeft := m.theme.SectionHeader.Render(headerText)
	header := headerLeft
	if !m.showPreview || m.width < 96 {
		hint := m.theme.MutedText.Render(i18n.T("v details", "v 显示详情"))
		if gap := contentW - lipgloss.Width(headerLeft) - lipgloss.Width(hint); gap >= 2 {
			header = headerLeft + strings.Repeat(" ", gap) + hint
		}
	}
	divider := m.theme.Divider.Render(strings.Repeat("─", contentW))

	var lines []string
	lines = append(lines, header, divider)

	m.hitboxes = m.hitboxes[:0]
	// topbar(1) + search(3) + suggestBoxH + border(1) + header(1) + divider(1)
	curScreenY := 7 + m.suggestBoxH
	availH := m.listViewportHeight()
	usedH := 0

	if len(m.entries) == 0 {
		lines = append(lines, "", m.theme.MutedText.Render(i18n.T("  No matching sessions (press Ctrl+L to clear filters)", "  没有匹配的会话（按 Ctrl+L 清空筛选）")))
	} else {
		for idx := m.scrollOffset; idx < len(m.entries); idx++ {
			e := m.entries[idx]
			selected := idx == m.cursor
			var rendered []string

			if m.filter.GroupByProject {
				if e.Kind == entryGroupHeader {
					g := m.groups[e.GroupIdx]
					if idx > m.scrollOffset {
						rendered = append(rendered, "")
					}
					rendered = append(rendered, m.renderGroupHeaderLine(g, selected, contentW, now))
				} else if s, ok := m.entrySession(e); ok {
					rendered = append(rendered, m.renderGroupedSessionLine(s, selected, contentW, now))
				}
			} else {
				if s, ok := m.entrySession(e); ok {
					rendered = append(rendered, m.renderFlatCard(s, selected, contentW, now)...)
				}
			}

			if usedH+len(rendered) > availH {
				break
			}
			startY := curScreenY
			if len(rendered) > 0 && rendered[0] == "" {
				startY++
			}
			endY := curScreenY + len(rendered) - 1
			m.hitboxes = append(m.hitboxes, renderedHitbox{
				EntryIdx: idx,
				StartY:   startY,
				EndY:     endY,
			})
			lines = append(lines, rendered...)
			usedH += len(rendered)
			curScreenY += len(rendered)
		}
	}

	maxInner := max(2, outerH-2)
	if len(lines) > maxInner {
		lines = lines[:maxInner]
	}

	style := m.theme.Panel
	if !m.searchFocused {
		style = m.theme.PanelFocused
	}
	return style.Width(innerW).Height(maxInner).MaxHeight(outerH).Render(strings.Join(lines, "\n"))
}

func isSameLocalDay(t, now time.Time) bool {
	if t.IsZero() {
		return false
	}
	y1, m1, d1 := t.In(now.Location()).Date()
	y2, m2, d2 := now.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func (m Model) sessionRightMetric(s model.Session, now time.Time) (string, bool) {
	switch m.filter.Sort {
	case model.SortUserInput:
		return model.FormatSessionTime(s.Raw.LastUserInput, now), isSameLocalDay(s.Raw.LastUserInput, now)
	case model.SortSize:
		return s.HumanSize(), s.Raw.DiskSizeBytes >= 10*1024*1024
	case model.SortSteps:
		if s.Raw.StepCount <= 0 {
			return "-", false
		}
		return i18n.Tf("%d steps", "%d 步", s.Raw.StepCount), s.Raw.StepCount >= 100
	default:
		return model.FormatSessionTime(s.Raw.LastModified, now), isSameLocalDay(s.Raw.LastModified, now)
	}
}

func (m Model) groupRightMetric(g model.ProjectGroup, now time.Time) (string, bool) {
	switch m.filter.Sort {
	case model.SortUserInput:
		return model.FormatSessionTime(g.LatestUserInput, now), isSameLocalDay(g.LatestUserInput, now)
	case model.SortSize:
		return g.HumanSize(), g.TotalSizeBytes >= 10*1024*1024
	case model.SortSteps:
		if g.MaxSteps <= 0 {
			return "-", false
		}
		return i18n.Tf("%d steps", "%d 步", g.MaxSteps), g.MaxSteps >= 100
	default:
		return model.FormatSessionTime(g.LatestModified, now), isSameLocalDay(g.LatestModified, now)
	}
}

func (m Model) renderMetricStyle(emphasize, selected bool, bg lipgloss.AdaptiveColor) lipgloss.Style {
	if emphasize {
		return withBg(m.theme.SecondaryText, bg, selected)
	}
	return withBg(m.theme.MutedText, bg, selected)
}

func (m Model) renderGroupHeaderLine(g model.ProjectGroup, selected bool, contentW int, now time.Time) string {
	bg := m.theme.SelectBg
	chevron := "▾"
	if m.collapsed[g.Key] {
		chevron = "▸"
	}
	pinIcon := ""
	if g.HasPinned {
		pinIcon = withBg(lipgloss.NewStyle().Foreground(m.theme.Warning), bg, selected).Render("★ ")
	}
	secDot := m.theme.SectionDotBg(g.SectionName, g.SectionColor, bg, selected)

	nameStyle := withBg(m.theme.GroupTitle, bg, selected)
	prefix := bgStr("  ", bg, selected)
	if selected {
		nameStyle = withBg(m.theme.GroupSelected, bg, true)
		prefix = withBg(m.theme.AccentRail, bg, true).Render("┃") + bgStr(" ", bg, true)
	}

	countPart := bgStr(" ", bg, selected) + withBg(m.theme.MutedText, bg, selected).Render(fmt.Sprintf("(%d)", len(g.Sessions)))
	curPart := ""
	if g.IsCurrentDir {
		curPart = bgStr(" ", bg, selected) + withBg(lipgloss.NewStyle().Foreground(m.theme.Accent), bg, selected).Render(i18n.T("current", "当前"))
	}

	rightPart := ""
	rightW := 0
	rightReserve := 2
	if m.collapsed[g.Key] {
		metricText, emphasize := m.groupRightMetric(g, now)
		rightPart = m.renderMetricStyle(emphasize, selected, bg).Render(metricText)
		rightW = lipgloss.Width(rightPart)
		rightReserve = rightW + 2
	}

	fixedLeft := lipgloss.Width(prefix) + lipgloss.Width(chevron) + 1 + lipgloss.Width(pinIcon) + lipgloss.Width(countPart) + lipgloss.Width(curPart) + 2 + lipgloss.Width(secDot)
	availLeft := max(10, contentW-fixedLeft-rightReserve)

	parentPart := ""
	nameMaxW := availLeft
	if g.ParentDir != "" && availLeft >= 24 {
		parentMaxW := min(max(8, availLeft/2), 44)
		nameMaxW = max(10, availLeft-parentMaxW-2)
		if nameW := lipgloss.Width(g.Name); nameW < nameMaxW {
			parentMaxW = min(44, max(parentMaxW, availLeft-nameW-2))
		}
		if used := min(lipgloss.Width(g.Name), nameMaxW) + 2 + parentMaxW; used > availLeft {
			parentMaxW = max(8, availLeft-min(lipgloss.Width(g.Name), nameMaxW)-2)
		}
		parentPart = bgStr("  ", bg, selected) + withBg(m.theme.MutedText, bg, selected).Render(truncateWidth(g.ParentDir, parentMaxW))
	}
	nameStr := nameStyle.Render(truncateWidth(g.Name, nameMaxW))

	left := prefix + withBg(m.theme.MutedText, bg, selected).Render(chevron) + bgStr(" ", bg, selected) + pinIcon + nameStr + countPart + curPart + bgStr("  ", bg, selected) + secDot + parentPart
	if rightPart != "" {
		gap := max(1, contentW-lipgloss.Width(left)-rightW)
		line := left + bgStr(strings.Repeat(" ", gap), bg, selected) + rightPart
		if pad := contentW - lipgloss.Width(line); pad > 0 {
			line += bgStr(strings.Repeat(" ", pad), bg, selected)
		}
		return line
	}
	if pad := contentW - lipgloss.Width(left); pad > 0 {
		left += bgStr(strings.Repeat(" ", pad), bg, selected)
	}
	return left
}

func (m Model) renderGroupedSessionLine(s model.Session, selected bool, contentW int, now time.Time) string {
	bg := m.theme.SelectBg
	prefix := "  " + m.theme.Divider.Render("│") + " "
	if selected {
		prefix = bgStr("  ", bg, true) + withBg(m.theme.AccentRail, bg, true).Render("┃") + bgStr(" ", bg, true)
	}

	statusIcon := ""
	if s.IsRunning {
		statusIcon = withBg(lipgloss.NewStyle().Foreground(m.theme.Success), bg, selected).Render("● ")
	} else if s.Meta.Pinned {
		statusIcon = withBg(lipgloss.NewStyle().Foreground(m.theme.Warning), bg, selected).Render("★ ")
	}

	var tagParts []string
	for idx, t := range s.Meta.Tags {
		if idx >= 2 {
			tagParts = append(tagParts, fmt.Sprintf("+%d", len(s.Meta.Tags)-2))
			break
		}
		tagParts = append(tagParts, "#"+t)
	}
	tagChipBg := m.theme.Surface
	if selected {
		tagChipBg = bg
	}
	tagStr := ""
	if len(tagParts) > 0 {
		tagStr = bgStr(" ", bg, selected) + m.theme.TagChip.Background(tagChipBg).Render(strings.Join(tagParts, " "))
	}
	if s.Meta.OverrideDir != "" {
		tagStr += bgStr(" ", bg, selected) + m.theme.TagChip.Background(tagChipBg).Render(i18n.T("Moved", "改目录"))
	}
	if s.IsArchived {
		tagStr += bgStr(" ", bg, selected) + withBg(m.theme.MutedText, tagChipBg, false).Padding(0, 1).Render(i18n.T("Archived", "已归档"))
	}

	metricText, emphasize := m.sessionRightMetric(s, now)
	rightPart := m.renderMetricStyle(emphasize, selected, bg).Render(metricText)
	rightW := lipgloss.Width(rightPart)

	titleMaxW := max(10, contentW-lipgloss.Width(prefix)-lipgloss.Width(statusIcon)-lipgloss.Width(tagStr)-rightW-2)
	titleStyle := withBg(m.theme.Title, bg, selected)
	if selected {
		titleStyle = withBg(m.theme.TitleSelected, bg, true)
	} else if s.IsArchived {
		titleStyle = withBg(m.theme.MutedText, bg, false)
	}
	titleText := titleStyle.Render(truncateWidth(s.DisplayTitle, titleMaxW))

	left := prefix + statusIcon + titleText + tagStr
	gap := max(1, contentW-lipgloss.Width(left)-rightW)
	line := left + bgStr(strings.Repeat(" ", gap), bg, selected) + rightPart
	if pad := contentW - lipgloss.Width(line); pad > 0 {
		line += bgStr(strings.Repeat(" ", pad), bg, selected)
	}
	return line
}

func (m Model) renderFlatCard(s model.Session, selected bool, contentW int, now time.Time) []string {
	bg := m.theme.SelectBg
	prefix := "  "
	if selected {
		prefix = withBg(m.theme.AccentRail, bg, true).Render("┃") + bgStr(" ", bg, true)
	}
	icon := ""
	if s.Meta.Pinned {
		icon += withBg(lipgloss.NewStyle().Foreground(m.theme.Warning), bg, selected).Render("★ ")
	}
	if s.IsRunning {
		icon += withBg(lipgloss.NewStyle().Foreground(m.theme.Success), bg, selected).Render("● ")
	}
	metricText, emphasize := m.sessionRightMetric(s, now)
	rightPart := m.renderMetricStyle(emphasize, selected, bg).Render(metricText)
	rightW := lipgloss.Width(rightPart)

	titleMaxW := max(10, contentW-lipgloss.Width(prefix)-lipgloss.Width(icon)-rightW-2)
	titleText := truncateWidth(s.DisplayTitle, titleMaxW)

	titleStyle := withBg(m.theme.Title, bg, selected)
	if selected {
		titleStyle = withBg(m.theme.TitleSelected, bg, true)
	} else if s.IsArchived {
		titleStyle = withBg(m.theme.MutedText, bg, false)
	}
	leftPart := prefix + icon + titleStyle.Render(titleText)
	gap := max(1, contentW-lipgloss.Width(leftPart)-rightW)
	line1 := leftPart + bgStr(strings.Repeat(" ", gap), bg, selected) + rightPart
	if pad := contentW - lipgloss.Width(line1); pad > 0 {
		line1 += bgStr(strings.Repeat(" ", pad), bg, selected)
	}

	secDot := m.theme.SectionDot(s.SectionName, s.SectionColor)
	var tagParts []string
	for idx, t := range s.Meta.Tags {
		if idx >= 2 {
			tagParts = append(tagParts, fmt.Sprintf("+%d", len(s.Meta.Tags)-2))
			break
		}
		tagParts = append(tagParts, "#"+t)
	}
	tagStr := ""
	if len(tagParts) > 0 {
		tagStr = " " + m.theme.TagChip.Render(strings.Join(tagParts, " "))
	}
	if s.Meta.OverrideDir != "" {
		tagStr += " " + m.theme.TagChip.Render(i18n.T("Moved", "改目录"))
	}
	if s.IsArchived {
		tagStr += " " + lipgloss.NewStyle().Foreground(m.theme.Muted).Background(m.theme.Surface).Padding(0, 1).Render(i18n.T("Archived", "已归档"))
	}

	dirDisplay := config.ContractHome(s.EffectiveDir)
	if dirDisplay == "" {
		dirDisplay = i18n.T("(No workspace)", "(无项目目录)")
	}
	usedW := 2 + lipgloss.Width(secDot) + lipgloss.Width(tagStr) + 2
	dirTrunc := truncateWidth(dirDisplay, max(8, contentW-usedW))
	line2 := "  " + secDot + tagStr + " " + m.theme.MutedText.Render(dirTrunc)

	return []string{line1, line2, ""}
}

func (m Model) renderDetailPane(innerW, outerH int) string {
	w := max(20, innerW-2)
	if g, ok := m.selectedGroupHeader(); ok {
		return m.renderGroupInspector(g, innerW, outerH, w)
	}
	s, ok := m.selectedSession()
	if !ok {
		return m.theme.Panel.Width(innerW).Height(outerH - 2).Render(m.theme.MutedText.Render(i18n.T("No session selected", "未选中会话")))
	}
	return m.renderSessionInspector(s, innerW, outerH, w)
}

func (m Model) renderGroupInspector(g model.ProjectGroup, innerW, outerH, w int) string {
	now := time.Now()
	var lines []string
	hdrLeft := m.theme.SectionHeader.Render(i18n.T("Project Overview", "项目概览"))
	hdrRight := m.theme.MutedText.Render(i18n.T("v hide", "v 隐藏"))
	hdr := hdrLeft
	if gap := w - lipgloss.Width(hdrLeft) - lipgloss.Width(hdrRight); gap >= 2 {
		hdr = hdrLeft + strings.Repeat(" ", gap) + hdrRight
	}
	lines = append(lines, hdr)
	lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", w)))
	lines = append(lines, m.theme.GroupSelected.Render(truncateWidth(g.Name, w)))

	pills := []string{
		m.theme.SectionBadge(g.SectionName, g.SectionColor),
		m.theme.HeaderPill.Render(i18n.Tf("%d sessions", "%d 个会话", len(g.Sessions))),
		m.theme.HeaderPill.Render(g.HumanSize()),
	}
	lines = append(lines, strings.Join(pills, " "))
	lines = append(lines, "")

	// Path sub-card
	dirBadge := lipgloss.NewStyle().Foreground(m.theme.Danger).Render(i18n.T("✗ Directory missing", "✗ 磁盘目录不存在"))
	if g.Dir == "" {
		dirBadge = m.theme.MutedText.Render(i18n.T("○ No workspace", "○ 无关联目录"))
	} else if g.DirExists {
		dirBadge = lipgloss.NewStyle().Foreground(m.theme.Success).Render(i18n.T("✓ Directory exists", "✓ 目录存在"))
	}
	pathDisplay := g.Dir
	if pathDisplay == "" {
		pathDisplay = i18n.T("(No workspace)", "(无项目目录)")
	}
	pathBlock := append([]string{dirBadge}, wrapWidth(pathDisplay, max(12, w-4))...)
	lines = append(lines, m.theme.SubCard.Width(w).Render(strings.Join(pathBlock, "\n")))
	lines = append(lines, "")

	lines = append(lines, m.theme.SectionHeader.Render(i18n.T("Recent Activity · ", "最近活动 · ")+g.HumanAge(now)))
	maxSessions := max(3, outerH-16)
	for i, s := range g.Sessions {
		if i >= maxSessions {
			lines = append(lines, m.theme.MutedText.Render(i18n.Tf("  ... and %d more", "  ... 还有 %d 条会话", len(g.Sessions)-maxSessions)))
			break
		}
		meta := fmt.Sprintf("%s · %s", s.HumanAge(now), s.HumanSize())
		tMax := max(10, w-lipgloss.Width(meta)-4)
		lines = append(lines, "  · "+truncateWidth(s.DisplayTitle, tMax)+"  "+m.theme.MutedText.Render(meta))
	}

	lines = append(lines, "")
	lines = append(lines, m.theme.MutedText.Render(i18n.T("Space/Enter fold · y copy path · o open · g section · d change dir", "Space/Enter 折叠展开 · y 复制目录 · o 打开 · g 分区 · d 改目录")))

	maxLines := max(2, outerH-2)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return m.theme.Panel.Width(innerW).Height(maxLines).MaxHeight(outerH).Render(strings.Join(lines, "\n"))
}

func (m Model) renderSessionInspector(s model.Session, innerW, outerH, w int) string {
	var lines []string
	hdrLeft := m.theme.SectionHeader.Render(i18n.T("Session Details", "会话详情"))
	hdrRight := m.theme.MutedText.Render(i18n.T("v hide", "v 隐藏"))
	hdr := hdrLeft
	if gap := w - lipgloss.Width(hdrLeft) - lipgloss.Width(hdrRight); gap >= 2 {
		hdr = hdrLeft + strings.Repeat(" ", gap) + hdrRight
	}
	lines = append(lines, hdr)
	lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", w)))

	// Hero title (wrap up to 2 lines cleanly)
	for i, tl := range wrapWidth(s.DisplayTitle, w) {
		if i >= 2 {
			break
		}
		lines = append(lines, m.theme.TitleSelected.Render(tl))
	}
	if s.Meta.Alias != "" && s.Raw.Title != "" {
		lines = append(lines, m.theme.MutedText.Render(i18n.T("Original: ", "原标题: ")+truncateWidth(s.Raw.Title, w-10)))
	}

	// Status & Section Pill bar
	pills := []string{
		m.theme.StatusBadge(s.IsRunning),
		m.theme.SectionBadge(s.SectionName, s.SectionColor),
	}
	if s.IsArchived {
		pills = append(pills, m.theme.HeaderPill.Render(i18n.T("Archived", "已归档")))
	}
	if s.Meta.Pinned {
		pills = append(pills, lipgloss.NewStyle().Foreground(m.theme.Warning).Background(m.theme.Surface).Padding(0, 1).Render(i18n.T("★ Pinned", "★ 置顶")))
	}
	lines = append(lines, strings.Join(pills, " "))
	lines = append(lines, "")

	// Project Path Sub-card
	dirBadge := lipgloss.NewStyle().Foreground(m.theme.Danger).Render(i18n.T("✗ Directory missing", "✗ 磁盘目录不存在"))
	if s.EffectiveDir == "" {
		dirBadge = m.theme.MutedText.Render(i18n.T("○ No workspace", "○ 无关联目录"))
	} else if s.DirExists {
		dirBadge = lipgloss.NewStyle().Foreground(m.theme.Success).Render(i18n.T("✓ Directory exists", "✓ 目录存在"))
	}
	var pathLines []string
	if !s.IsCLI {
		projVal := m.theme.MutedText.Render(i18n.T("None (outside-of-project)", "无项目 (outside-of-project)"))
		if s.DesktopProjectName != "" {
			projVal = m.theme.TitleSelected.Render(truncateWidth(s.DesktopProjectName, max(12, w-15)))
		}
		pathLines = append(pathLines, m.theme.MutedText.Render(i18n.T("Project    ", "所属项目  "))+projVal)
	}
	pathLines = append(pathLines, m.theme.MutedText.Render(i18n.T("Workspace  ", "项目目录  "))+dirBadge)
	if s.EffectiveDir != "" {
		pathLines = append(pathLines, wrapWidth(s.EffectiveDir, max(12, w-4))...)
	}
	if s.Meta.OverrideDir != "" && s.OriginalDir != "" && s.OriginalDir != s.EffectiveDir {
		pathLines = append(pathLines, m.theme.MutedText.Render(i18n.T("Original: ", "原目录: ")+truncateWidth(config.ContractHome(s.OriginalDir), max(10, w-12))))
	}
	lines = append(lines, m.theme.SubCard.Width(w).Render(strings.Join(pathLines, "\n")))
	lines = append(lines, "")

	// Metadata key-value lines
	modTime := "-"
	if !s.Raw.LastModified.IsZero() {
		modTime = s.Raw.LastModified.Format("2006-01-02 15:04")
	}
	lines = append(lines, fmt.Sprintf("%s %s   %s %s   %s %s",
		m.theme.MutedText.Render(i18n.T("Modified:", "修改:")), modTime,
		m.theme.MutedText.Render(i18n.T("Steps:", "步数:")), i18n.Tf("%d", "%d 步", s.Raw.StepCount),
		m.theme.MutedText.Render(i18n.T("Size:", "体积:")), s.HumanSize(),
	))

	secDetail := s.SectionName
	switch s.SectionSource {
	case "override":
		secDetail += i18n.T(" (manual)", " (手动指定)")
	case "rule":
		secDetail += i18n.Tf(" (rule: %s)", " (规则: %s)", s.MatchedRule)
	default:
		secDetail += i18n.T(" (unmatched)", " (未匹配规则)")
	}
	lines = append(lines, m.theme.MutedText.Render(i18n.T("Section: ", "分区: "))+truncateWidth(secDetail, w-9))
	lines = append(lines, m.theme.MutedText.Render("ID:   "+s.Raw.ID))

	if len(s.Meta.Tags) > 0 {
		var chips []string
		for _, t := range s.Meta.Tags {
			chips = append(chips, m.theme.TagChip.Render("#"+t))
		}
		lines = append(lines, m.theme.MutedText.Render(i18n.T("Tags: ", "标签: "))+strings.Join(chips, " "))
	} else {
		lines = append(lines, m.theme.MutedText.Render(i18n.T("Tags: (none, press t to add)", "标签: (无，按 t 添加)")))
	}

	if s.Meta.Note != "" {
		lines = append(lines, m.theme.MutedText.Render(i18n.T("Note: ", "备注: "))+truncateWidth(s.Meta.Note, w-6))
	}

	lines = append(lines, "")
	rail := m.theme.AccentRail.Render("│") + " "
	if hit, ok := m.ftsHits[s.Raw.ID]; ok {
		lines = append(lines, m.theme.SectionHeader.Render(i18n.Tf("Full-text Hit (%s)", "全文命中 (%s)", hit.Field)))
		for _, l := range wrapWidth(hit.Snippet, max(12, w-3)) {
			lines = append(lines, rail+highlightTerm(l, hit.MatchedTerm, m.theme.MatchHighlight))
		}
	} else if ex := m.excerpts[s.Raw.ID]; ex != "" {
		lines = append(lines, m.theme.SectionHeader.Render(i18n.T("First Prompt", "首条提问摘要")))
		for _, l := range wrapWidth(ex, max(12, w-3)) {
			lines = append(lines, rail+m.theme.SecondaryText.Render(l))
		}
	} else if s.Raw.Preview != "" {
		lines = append(lines, m.theme.SectionHeader.Render(i18n.T("Preview", "预览")))
		for _, l := range wrapWidth(s.Raw.Preview, max(12, w-3)) {
			lines = append(lines, rail+m.theme.SecondaryText.Render(l))
		}
	}

	maxLines := max(2, outerH-2)
	secHint := m.theme.MutedText.Render(i18n.T("R rename · p pin · o open · x maint", "R 重命名 · p 置顶 · o 打开 · x 压缩/删除"))
	if len(lines)+2 <= maxLines {
		lines = append(lines, "", secHint)
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return m.theme.Panel.Width(innerW).Height(maxLines).MaxHeight(outerH).Render(strings.Join(lines, "\n"))
}

func highlightTerm(line, term string, style lipgloss.Style) string {
	if term == "" {
		return line
	}
	lowerLine := strings.ToLower(line)
	lowerTerm := strings.ToLower(term)
	idx := strings.Index(lowerLine, lowerTerm)
	if idx < 0 || idx+len(term) > len(line) {
		return line
	}
	return line[:idx] + style.Render(line[idx:idx+len(term)]) + line[idx+len(term):]
}

func (m Model) renderFooter() string {
	type hint struct{ k, d string }
	var hints []hint

	_, onGroup := m.selectedGroupHeader()
	switch {
	case onGroup:
		hints = []hint{
			{"Enter", i18n.T("fold", "展开/折叠")},
			{"y", i18n.T("path", "路径")},
			{"c", "cd"},
			{"o", i18n.T("open", "打开")},
			{"g", i18n.T("section", "分区")},
			{"d", i18n.T("dir", "改目录")},
		}
		if m.filter.DesktopMode {
			hints = append(hints, hint{"P", i18n.T("project", "项目")})
		}
		hints = append(hints,
			hint{"m", i18n.T("timeline", "时间线")},
			hint{"z", i18n.T("fold all", "全折叠")},
			hint{"r", i18n.T("refresh", "刷新")},
			hint{"/", i18n.T("search", "搜索")},
			hint{"f", i18n.T("filter", "筛选")},
			hint{"s", i18n.T("sort", "排序")},
			hint{"q", i18n.T("quit", "退出")},
		)
	case m.filter.GroupByProject:
		enterDesc := i18n.T("resume", "恢复")
		if m.filter.DesktopMode {
			enterDesc = i18n.T("open app", "打开 App")
		}
		hints = []hint{
			{"Enter", enterDesc},
			{"y", i18n.T("path", "路径")},
			{"c", "cd"},
			{"m", i18n.T("timeline", "时间线")},
			{"z", i18n.T("fold all", "全折叠")},
			{"t", i18n.T("tags", "标签")},
			{"g", i18n.T("section", "分区")},
			{"n", i18n.T("note", "备注")},
			{"d", i18n.T("dir", "目录")},
		}
		if m.filter.DesktopMode {
			hints = append(hints, hint{"P", i18n.T("project", "项目")})
		} else {
			hints = append(hints, hint{"x", i18n.T("maint", "维护")})
		}
		hints = append(hints,
			hint{"r", i18n.T("refresh", "刷新")},
			hint{"/", i18n.T("search", "搜索")},
			hint{"f", i18n.T("filter", "筛选")},
			hint{"s", i18n.T("sort", "排序")},
			hint{"q", i18n.T("quit", "退出")},
		)
	default:
		enterDesc := i18n.T("resume", "恢复")
		if m.filter.DesktopMode {
			enterDesc = i18n.T("open app", "打开 App")
		}
		hints = []hint{
			{"Enter", enterDesc},
			{"y", i18n.T("path", "路径")},
			{"c", "cd"},
			{"m", i18n.T("grouped", "分组")},
			{"t", i18n.T("tags", "标签")},
			{"g", i18n.T("section", "分区")},
			{"n", i18n.T("note", "备注")},
			{"d", i18n.T("dir", "目录")},
		}
		if m.filter.DesktopMode {
			hints = append(hints, hint{"P", i18n.T("project", "项目")})
		} else {
			hints = append(hints, hint{"x", i18n.T("maint", "维护")})
		}
		hints = append(hints,
			hint{"r", i18n.T("refresh", "刷新")},
			hint{"/", i18n.T("search", "搜索")},
			hint{"f", i18n.T("filter", "筛选")},
			hint{"s", i18n.T("sort", "排序")},
			hint{"q", i18n.T("quit", "退出")},
		)
	}

	sep := m.theme.FooterSep.Render(" · ")
	helpItem := m.theme.KeyCap.Render("?") + " " + m.theme.KeyDesc.Render(i18n.T("help", "帮助"))
	helpW := lipgloss.Width(helpItem)

	avail := m.width
	if avail > 0 && avail > helpW+lipgloss.Width(sep) {
		avail -= helpW + lipgloss.Width(sep)
	}

	var line string
	for _, h := range hints {
		item := m.theme.KeyCap.Render(h.k) + " " + m.theme.KeyDesc.Render(h.d)
		next := item
		if line != "" {
			next = line + sep + item
		}
		if m.width > 0 && lipgloss.Width(next) > avail {
			break
		}
		line = next
	}
	if m.width == 0 || lipgloss.Width(line)+lipgloss.Width(sep)+helpW <= m.width {
		if line != "" {
			line += sep + helpItem
		} else {
			line = helpItem
		}
	}
	return line
}

func wrapWidth(s string, width int) []string {
	if width <= 4 {
		return []string{s}
	}
	var lines []string
	var cur strings.Builder
	curW := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if curW+rw > width {
			lines = append(lines, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}
