package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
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
	LaunchHandoff
)

// LaunchAction carries parameters for exec-ing agy after restoring the terminal.
type LaunchAction struct {
	Kind    LaunchKind
	ID      string
	WorkDir string
	AddDir  string
	Title   string
	OldDir  string
	Note    string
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

type toastExpiredMsg struct{ seq int }

type maintDoneMsg struct {
	isClean bool
	out     string
	err     error
}

// Model is the root Bubble Tea model for agys.
type Model struct {
	cfg       *config.Config
	cfgPath   string
	metaStore *store.Store
	theme     Theme

	allSessions []model.Session
	filtered    []model.Session
	metaMap     map[string]store.SessionMeta
	ftsHits     map[string]agy.FTSHit
	excerpts    map[string]string
	counts      map[string]int
	tabs        []tabItem
	tabRegions  []tabRegion

	filter        model.FilterState
	searchInput   textinput.Model
	searchFocused bool
	showPreview   bool

	cursor       int
	scrollOffset int
	width        int
	height       int

	activeModal  modalKind
	tagModal     tagModalState
	sectionModal sectionModalState
	filterModal  filterModalState
	dirModal    dirModalState
	inputModal  inputModalState
	pathsModal  pathsModalState
	maintModal  maintModalState

	toastText string
	toastErr  bool
	toastSeq  int

	pendingLaunch *LaunchAction
}

// NewModel constructs the TUI model with initial loaded sessions.
func NewModel(cfg *config.Config, cfgPath string, metaStore *store.Store, initialFilter model.FilterState) (Model, error) {
	ti := textinput.New()
	ti.Placeholder = "搜索标题 / 路径 / #标签 / sec:work / @路径 / ft:正文..."
	ti.CharLimit = 200
	ti.Width = 50

	m := Model{
		cfg:         cfg,
		cfgPath:     cfgPath,
		metaStore:   metaStore,
		theme:       DefaultTheme(),
		filter:      initialFilter,
		searchInput: ti,
		showPreview: true,
		excerpts:    make(map[string]string),
	}
	(&m).buildTabs()
	if err := (&m).reloadAllSessions(); err != nil {
		return Model{}, err
	}
	return m, nil
}

// PendingLaunch returns any action requested by the user upon TUI exit.
func (m Model) PendingLaunch() *LaunchAction {
	return m.pendingLaunch
}

func (m *Model) buildTabs() {
	tabs := []tabItem{{ID: model.SectionAll, Label: "全部"}}
	for _, sec := range m.cfg.Sections {
		tabs = append(tabs, tabItem{ID: sec.ID, Label: sec.Name, Color: sec.Color})
	}
	tabs = append(tabs, tabItem{ID: model.SectionUnassigned, Label: "未分类"})
	m.tabs = tabs
}

func (m *Model) reloadAllSessions() error {
	cliHome := config.ExpandHome(m.cfg.CLIHome)
	appHome := config.ExpandHome(m.cfg.AppHome)
	raw, err := agy.LoadSessions(cliHome, appHome, m.filter.IncludeApp)
	if err != nil {
		return err
	}
	metaMap, err := m.metaStore.LoadAll()
	if err != nil {
		return err
	}
	m.metaMap = metaMap
	m.allSessions = model.BuildSessions(raw, metaMap, m.cfg)
	m.counts = model.SectionCounts(m.allSessions, m.filter.IncludeApp)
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
	m.counts = model.SectionCounts(m.allSessions, m.filter.IncludeApp)
	m.applyFilter()
}

func (m *Model) applyFilter() {
	m.filter.Query = m.searchInput.Value()
	ftQuery := model.EffectiveFullTextQuery(m.filter)
	if ftQuery != "" {
		dbPath := filepath.Join(config.ExpandHome(m.cfg.CLIHome), "conversation_summaries.db")
		hits, err := agy.SearchFullText(dbPath, ftQuery, 200)
		if err == nil {
			m.ftsHits = hits
		}
	} else {
		m.ftsHits = nil
	}

	m.filtered = model.ApplyFilter(m.allSessions, m.filter, m.ftsHits, time.Now())
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
	m.ensureVisible()
	m.loadSelectedExcerpt()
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
		dbPath = filepath.Join(config.ExpandHome(m.cfg.CLIHome), "conversation_summaries.db")
	}
	if excerpt, err := agy.FetchPromptExcerpt(dbPath, s.Raw.ID); err == nil {
		m.excerpts[s.Raw.ID] = excerpt
	} else {
		m.excerpts[s.Raw.ID] = ""
	}
}

func (m Model) selectedSession() (model.Session, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return model.Session{}, false
	}
	return m.filtered[m.cursor], true
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.searchInput.Width = max(24, min(70, m.width-28))
		m.ensureVisible()
		return m, nil

	case toastExpiredMsg:
		if msg.seq == m.toastSeq {
			m.toastText = ""
		}
		return m, nil

	case maintDoneMsg:
		if msg.err != nil {
			return m, m.showToast("维护执行失败: "+msg.err.Error(), true)
		}
		_ = m.reloadAllSessions()
		if msg.isClean {
			return m, m.showToast("✓ 已删除会话", false)
		}
		return m, m.showToast("✓ 已压缩会话", false)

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
	case modalInput:
		return m.updateInputModal(msg)
	case modalPaths:
		return m.updatePathsModal(msg)
	case modalMaint:
		return m.updateMaintModal(msg)
	case modalHelp:
		if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" {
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
		return m, nil
	case "enter":
		m.searchFocused = false
		m.searchInput.Blur()
		m.applyFilter()
		return m, nil
	case "ctrl+f":
		m.filter.FullTextMode = !m.filter.FullTextMode
		m.applyFilter()
		return m, nil
	case "ctrl+l":
		m.searchInput.SetValue("")
		m.applyFilter()
		return m, nil
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.applyFilter()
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
		m.cursor = max(0, len(m.filtered)-1)
		m.ensureVisible()
		m.loadSelectedExcerpt()
		return m, nil
	case "ctrl+u", "pgup":
		m.moveCursor(-max(1, m.visibleCardCount()/2))
		return m, nil
	case "ctrl+d", "pgdown":
		m.moveCursor(max(1, m.visibleCardCount()/2))
		return m, nil

	case "/":
		m.searchFocused = true
		m.searchInput.Focus()
		return m, textinput.Blink

	case "ctrl+f":
		m.filter.FullTextMode = !m.filter.FullTextMode
		m.searchFocused = true
		m.searchInput.Focus()
		m.applyFilter()
		if m.filter.FullTextMode {
			return m, m.showToast("已切换到 FTS5 对话正文全文检索", false)
		}
		return m, m.showToast("已切换到模糊标题/路径搜索", false)

	case "ctrl+l":
		m.searchInput.SetValue("")
		m.filter.PinnedOnly = false
		m.filter.RunningOnly = false
		m.filter.MissingDirOnly = false
		m.filter.TimeWindow = ""
		m.filter.SelectedTags = nil
		m.applyFilter()
		return m, m.showToast("已清空搜索与筛选", false)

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
		}
		return m, nil

	case "enter":
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		if !s.IsCLI {
			return m, m.showToast("此会话为 App 会话，暂不支持直接用 agy --resume 启动", true)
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
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		if s.EffectiveDir == "" {
			return m, m.showToast("该会话没有关联目录", true)
		}
		if err := CopyToClipboard(s.EffectiveDir); err != nil {
			return m, m.showToast("复制失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已复制路径: "+config.ContractHome(s.EffectiveDir), false)

	case "Y":
		m.openPathsModal()
		return m, nil

	case "c":
		s, ok := m.selectedSession()
		if !ok || s.EffectiveDir == "" {
			return m, m.showToast("该会话没有关联目录", true)
		}
		cmdStr := fmt.Sprintf("cd '%s'", strings.ReplaceAll(s.EffectiveDir, "'", `'\''`))
		if err := CopyToClipboard(cmdStr); err != nil {
			return m, m.showToast("复制失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已复制 cd 命令", false)

	case "C":
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		cmdStr := "agy --resume " + s.Raw.ID
		if err := CopyToClipboard(cmdStr); err != nil {
			return m, m.showToast("复制失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已复制命令: "+cmdStr, false)

	case "o":
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		if err := agy.OpenDirectory(s.EffectiveDir, m.cfg.OpenCommand); err != nil {
			return m, m.showToast("打开目录失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已打开目录", false)

	case "p":
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		pinned, err := m.metaStore.TogglePin(s.Raw.ID)
		if err != nil {
			return m, m.showToast("置顶失败: "+err.Error(), true)
		}
		m.reloadMetaAndApply()
		if pinned {
			return m, m.showToast("★ 已置顶会话", false)
		}
		return m, m.showToast("已取消置顶", false)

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
	case "r":
		m.openInputModal(inputAlias)
		return m, nil
	case "n":
		m.openInputModal(inputNote)
		return m, nil
	case "x":
		m.openMaintModal()
		return m, nil
	case "?":
		m.activeModal = modalHelp
		return m, nil

	case "s":
		m.filter.Sort = m.filter.Sort.Next()
		m.applyFilter()
		return m, m.showToast("排序: "+m.filter.Sort.Label(), false)

	case "a":
		m.filter.IncludeApp = !m.filter.IncludeApp
		_ = m.reloadAllSessions()
		if m.filter.IncludeApp {
			return m, m.showToast("显示范围: CLI + App 全部会话", false)
		}
		return m, m.showToast("显示范围: 仅 CLI 会话", false)

	case "v":
		m.showPreview = !m.showPreview
		return m, nil

	case "R":
		if err := m.reloadAllSessions(); err != nil {
			return m, m.showToast("刷新失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已刷新会话列表", false)
	}
	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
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
					return m, nil
				}
			}
		}
		// Click inside list pane (starts around y=4: topbar(1) + search(3) + border(1))
		listStartY := 5
		if msg.Y >= listStartY && msg.Y < m.height-2 {
			relY := msg.Y - listStartY
			cardIdx := m.scrollOffset + relY/3
			if cardIdx >= 0 && cardIdx < len(m.filtered) {
				m.cursor = cardIdx
				m.ensureVisible()
				m.loadSelectedExcerpt()
			}
		}
	}
	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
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
}

func (m *Model) visibleCardCount() int {
	// header(1) + search(3) + footer(1) + panel borders(2) + title(1)
	avail := m.height - 8
	if avail < 3 {
		return 1
	}
	// Each card takes 2 lines + 1 spacer line = 3 lines.
	return max(1, avail/3)
}

func (m *Model) ensureVisible() {
	capCards := m.visibleCardCount()
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	}
	if m.cursor >= m.scrollOffset+capCards {
		m.scrollOffset = m.cursor - capCards + 1
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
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
		return maintDoneMsg{isClean: isClean, out: out, err: err}
	}
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "加载中..."
	}

	if m.activeModal != modalNone {
		return m.renderWithModalOverlay()
	}

	topBar := m.renderTopBar()
	searchBar := m.renderSearchBar()
	body := m.renderBody()
	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, topBar, searchBar, body, footer)
}

func (m Model) renderWithModalOverlay() string {
	var modalStr string
	switch m.activeModal {
	case modalTag:
		modalStr = m.renderTagModal()
	case modalSection:
		modalStr = m.renderSectionModal()
	case modalFilter:
		modalStr = m.renderFilterModal()
	case modalDir:
		modalStr = m.renderDirModal()
	case modalInput:
		modalStr = m.renderInputModal()
	case modalPaths:
		modalStr = m.renderPathsModal()
	case modalMaint:
		modalStr = m.renderMaintModal()
	case modalHelp:
		modalStr = m.renderHelpModal()
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modalStr)
}

func (m *Model) renderTopBar() string {
	badge := m.theme.BrandBadge.Render("agys")
	x := lipgloss.Width(badge) + 1
	var parts []string
	parts = append(parts, badge)

	m.tabRegions = m.tabRegions[:0]
	for i, t := range m.tabs {
		cnt := m.counts[t.ID]
		label := fmt.Sprintf("%d:%s %d", i+1, t.Label, cnt)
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
	srcLabel := "CLI"
	if m.filter.IncludeApp {
		srcLabel = "CLI+App"
	}
	right := m.theme.MutedText.Render(fmt.Sprintf("范围:%s  排序:%s", srcLabel, m.filter.Sort.Label()))
	gap := max(1, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) renderSearchBar() string {
	modeBadge := m.theme.TagChip.Render("模糊")
	if m.filter.FullTextMode || strings.Contains(m.searchInput.Value(), "ft:") {
		modeBadge = m.theme.TabActive.Render("FTS5正文")
	}

	var chips []string
	if m.filter.PinnedOnly {
		chips = append(chips, "★置顶")
	}
	if m.filter.RunningOnly {
		chips = append(chips, "●运行中")
	}
	if m.filter.MissingDirOnly {
		chips = append(chips, "✗缺目录")
	}
	if m.filter.TimeWindow != "" {
		chips = append(chips, "<"+m.filter.TimeWindow)
	}
	for _, t := range m.filter.SelectedTags {
		chips = append(chips, "#"+t)
	}

	chipStr := ""
	if len(chips) > 0 {
		chipStr = " " + m.theme.TagChip.Render(strings.Join(chips, " "))
	}

	promptPrefix := m.theme.KeyHint.Render("/ ")
	content := modeBadge + " " + promptPrefix + m.searchInput.View() + chipStr
	boxStyle := m.theme.SearchBox
	if m.searchFocused {
		boxStyle = m.theme.SearchBoxOn
	}
	return boxStyle.Width(max(20, m.width-2)).Render(content)
}

func (m Model) renderBody() string {
	bodyHeight := max(6, m.height-6)
	split := m.width >= 96 && m.showPreview

	if !split {
		listW := max(24, m.width-2)
		if !m.showPreview && m.width >= 96 {
			return m.renderListPane(listW, bodyHeight)
		}
		if m.showPreview && m.width < 96 {
			// Narrow screen defaults to list; pressing 'v' toggles inspector.
			return m.renderListPane(listW, bodyHeight)
		}
		return m.renderListPane(listW, bodyHeight)
	}

	leftW := int(float64(m.width) * 0.52)
	rightW := m.width - leftW
	left := m.renderListPane(leftW-2, bodyHeight)
	right := m.renderDetailPane(rightW-2, bodyHeight)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m Model) renderListPane(innerW, outerH int) string {
	now := time.Now()
	header := m.theme.SectionHeader.Render(fmt.Sprintf("会话列表 (%d)", len(m.filtered)))
	var lines []string
	lines = append(lines, header)

	if len(m.filtered) == 0 {
		lines = append(lines, "", m.theme.MutedText.Render("  没有匹配的会话（按 Ctrl+L 清空筛选）"))
	} else {
		capCards := m.visibleCardCount()
		end := min(len(m.filtered), m.scrollOffset+capCards)
		for i := m.scrollOffset; i < end; i++ {
			s := m.filtered[i]
			selected := i == m.cursor
			lines = append(lines, m.renderCard(s, selected, innerW-2, now)...)
		}
	}

	style := m.theme.Panel
	if !m.searchFocused {
		style = m.theme.PanelFocused
	}
	return style.Width(innerW).Height(outerH - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderCard(s model.Session, selected bool, contentW int, now time.Time) []string {
	prefix := "  "
	if selected {
		prefix = "▶ "
	}
	icon := ""
	if s.Meta.Pinned {
		icon += "★ "
	}
	if s.IsRunning {
		icon += "● "
	}
	rightMeta := fmt.Sprintf("%s · %s", s.HumanAge(now), s.HumanSize())
	rightW := lipgloss.Width(rightMeta)

	titleMaxW := max(10, contentW-lipgloss.Width(prefix)-lipgloss.Width(icon)-rightW-2)
	titleText := truncateWidth(s.DisplayTitle, titleMaxW)

	titleStyle := m.theme.Title
	if selected {
		titleStyle = m.theme.TitleSelected
	}
	leftPart := prefix + icon + titleStyle.Render(titleText)
	gap := max(1, contentW-lipgloss.Width(leftPart)-rightW)
	line1 := leftPart + strings.Repeat(" ", gap) + m.theme.MutedText.Render(rightMeta)

	// Second line: section badge + tags + contracted path
	secBadge := m.theme.SectionBadge(s.SectionName, s.SectionColor)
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
		tagStr += " " + m.theme.TagChip.Render("改目录")
	}

	dirDisplay := config.ContractHome(s.EffectiveDir)
	if dirDisplay == "" {
		dirDisplay = "(无项目目录)"
	}
	usedW := 2 + lipgloss.Width(secBadge) + lipgloss.Width(tagStr) + 2
	dirTrunc := truncateWidth(dirDisplay, max(8, contentW-usedW))
	line2 := "  " + secBadge + tagStr + " " + m.theme.MutedText.Render(dirTrunc)

	if selected {
		line1 = m.theme.CardSelected.Render(padRightWidth(line1, contentW))
	}
	return []string{line1, line2, ""}
}

func (m Model) renderDetailPane(innerW, outerH int) string {
	s, ok := m.selectedSession()
	if !ok {
		return m.theme.Panel.Width(innerW).Height(outerH - 2).Render(m.theme.MutedText.Render("未选中会话"))
	}

	w := max(20, innerW-2)
	var lines []string
	lines = append(lines, m.theme.SectionHeader.Render("会话详情"))
	lines = append(lines, m.theme.TitleSelected.Render(truncateWidth(s.DisplayTitle, w)))
	if s.Meta.Alias != "" && s.Raw.Title != "" {
		lines = append(lines, m.theme.MutedText.Render("原标题: "+truncateWidth(s.Raw.Title, w-8)))
	}
	lines = append(lines, m.theme.MutedText.Render("ID: "+s.Raw.ID))

	srcTag := "CLI"
	if !s.IsCLI {
		srcTag = "App"
	}
	status := "IDLE"
	if s.IsRunning {
		status = "RUNNING"
	}
	modTime := "-"
	if !s.Raw.LastModified.IsZero() {
		modTime = s.Raw.LastModified.Format("2006-01-02 15:04")
	}
	lines = append(lines, fmt.Sprintf("状态: %s · %d 步 · %s · %s", status, s.Raw.StepCount, s.HumanSize(), srcTag))
	lines = append(lines, m.theme.MutedText.Render("修改: "+modTime))
	lines = append(lines, "")

	// Directory section
	dirState := lipgloss.NewStyle().Foreground(m.theme.Danger).Render("✗ 不存在")
	if s.DirExists {
		dirState = lipgloss.NewStyle().Foreground(m.theme.Success).Render("✓ 存在")
	}
	if s.EffectiveDir == "" {
		lines = append(lines, "项目目录: "+m.theme.MutedText.Render("(无)"))
	} else {
		lines = append(lines, "项目目录 ("+dirState+"):")
		lines = append(lines, "  "+truncateWidth(s.EffectiveDir, w-2))
		if s.Meta.OverrideDir != "" && s.OriginalDir != "" && s.OriginalDir != s.EffectiveDir {
			lines = append(lines, m.theme.MutedText.Render("  原目录: "+truncateWidth(config.ContractHome(s.OriginalDir), w-10)))
		}
	}

	lines = append(lines, "")
	secInfo := s.SectionName
	switch s.SectionSource {
	case "override":
		secInfo += " (手动指定)"
	case "rule":
		secInfo += " (规则: " + s.MatchedRule + ")"
	default:
		secInfo += " (未匹配规则)"
	}
	lines = append(lines, "分区: "+secInfo)

	if len(s.Meta.Tags) > 0 {
		var chips []string
		for _, t := range s.Meta.Tags {
			chips = append(chips, m.theme.TagChip.Render("#"+t))
		}
		lines = append(lines, "标签: "+strings.Join(chips, " "))
	} else {
		lines = append(lines, "标签: "+m.theme.MutedText.Render("(无，按 t 添加)"))
	}

	if s.Meta.Note != "" {
		lines = append(lines, "备注: "+truncateWidth(s.Meta.Note, w-6))
	}

	lines = append(lines, "")
	if hit, ok := m.ftsHits[s.Raw.ID]; ok {
		lines = append(lines, m.theme.SectionHeader.Render(fmt.Sprintf("── 全文命中 (%s) ──", hit.Field)))
		lines = append(lines, wrapWidth(hit.Snippet, w)...)
	} else if ex := m.excerpts[s.Raw.ID]; ex != "" {
		lines = append(lines, m.theme.SectionHeader.Render("── 首条提问摘要 ──"))
		lines = append(lines, wrapWidth(ex, w)...)
	} else if s.Raw.Preview != "" {
		lines = append(lines, m.theme.SectionHeader.Render("── 预览 ──"))
		lines = append(lines, wrapWidth(s.Raw.Preview, w)...)
	}

	maxLines := max(4, outerH-2)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return m.theme.Panel.Width(innerW).Height(outerH - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	if m.toastText != "" {
		msg := truncateWidth(m.toastText, max(10, m.width-4))
		if m.toastErr {
			return m.toastErrStyle().Render(" " + msg + " ")
		}
		return m.theme.ToastOK.Render(" " + msg + " ")
	}
	hints := []struct{ k, d string }{
		{"Enter", "恢复"},
		{"y", "复制路径"},
		{"c", "复制cd"},
		{"t", "标签"},
		{"g", "分区"},
		{"d", "改目录"},
		{"/", "搜索"},
		{"^F", "全文"},
		{"f", "筛选"},
		{"s", "排序"},
		{"?", "帮助"},
		{"q", "退出"},
	}
	var line string
	for _, h := range hints {
		item := m.theme.KeyHint.Render(h.k) + " " + m.theme.KeyDesc.Render(h.d)
		next := item
		if line != "" {
			next = line + "  " + item
		}
		if m.width > 0 && lipgloss.Width(next) > m.width {
			break
		}
		line = next
	}
	return line
}

func (m Model) toastErrStyle() lipgloss.Style {
	return m.theme.ToastErr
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
