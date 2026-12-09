package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalTag
	modalSection
	modalFilter
	modalDir
	modalInput
	modalPaths
	modalMaint
	modalSort
	modalHelp
)

type inputPurpose int

const (
	inputAlias inputPurpose = iota
	inputNote
)

// openTagModal initializes the Tag management modal for the selected session.
func (m *Model) openTagModal() {
	s, ok := m.selectedSession()
	if !ok {
		m.setToastImmediate("请先选中一条具体会话", true)
		return
	}
	allTags := m.activeTagCounts()
	selected := make(map[string]bool, len(s.Meta.Tags))
	for _, t := range s.Meta.Tags {
		selected[t] = true
	}

	items := make([]tagOption, 0, len(allTags)+len(s.Meta.Tags))
	seen := make(map[string]bool)
	for _, tc := range allTags {
		seen[tc.Tag] = true
		items = append(items, tagOption{Tag: tc.Tag, Count: tc.Count, Checked: selected[tc.Tag]})
	}
	for _, t := range s.Meta.Tags {
		if !seen[t] {
			items = append(items, tagOption{Tag: t, Count: 1, Checked: true})
		}
	}

	ti := textinput.New()
	ti.Placeholder = "输入新标签后按 Enter 添加..."
	ti.CharLimit = 40
	ti.Width = 36
	ti.Focus()

	m.activeModal = modalTag
	m.tagModal = tagModalState{
		SessionID: s.Raw.ID,
		Items:     items,
		Cursor:    0,
		Input:     ti,
	}
}

type tagOption struct {
	Tag     string
	Count   int
	Checked bool
}

type tagModalState struct {
	SessionID string
	Items     []tagOption
	Cursor    int
	Input     textinput.Model
}

func (m Model) updateTagModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.activeModal = modalNone
		return m, nil
	case "up", "ctrl+p":
		if m.tagModal.Cursor > 0 {
			m.tagModal.Cursor--
		}
		return m, nil
	case "down", "ctrl+n":
		if m.tagModal.Cursor < len(m.tagModal.Items)-1 {
			m.tagModal.Cursor++
		}
		return m, nil
	case " ":
		if len(m.tagModal.Items) > 0 && m.tagModal.Input.Value() == "" {
			idx := m.tagModal.Cursor
			m.tagModal.Items[idx].Checked = !m.tagModal.Items[idx].Checked
			m.persistModalTags()
			return m, nil
		}
	case "enter":
		newTag := strings.TrimSpace(strings.TrimPrefix(m.tagModal.Input.Value(), "#"))
		if newTag != "" {
			found := false
			for i := range m.tagModal.Items {
				if strings.EqualFold(m.tagModal.Items[i].Tag, newTag) {
					m.tagModal.Items[i].Checked = true
					found = true
					break
				}
			}
			if !found {
				m.tagModal.Items = append([]tagOption{{Tag: newTag, Count: 1, Checked: true}}, m.tagModal.Items...)
			}
			m.tagModal.Input.SetValue("")
			m.persistModalTags()
			return m, m.showToast("已添加标签 #"+newTag, false)
		}
		m.activeModal = modalNone
		return m, nil
	}
	var cmd tea.Cmd
	m.tagModal.Input, cmd = m.tagModal.Input.Update(msg)
	return m, cmd
}

func (m *Model) persistModalTags() {
	var tags []string
	for _, item := range m.tagModal.Items {
		if item.Checked {
			tags = append(tags, item.Tag)
		}
	}
	if err := m.metaStore.SetTags(m.tagModal.SessionID, tags); err != nil {
		m.setToastImmediate("保存标签失败: "+err.Error(), true)
		return
	}
	m.reloadMetaAndApply()
}

func (m Model) renderTagModal() (string, int) {
	w := min(58, max(40, m.width-8))
	var sb strings.Builder
	sb.WriteString(m.theme.SectionHeader.Render("管理标签") + "\n")
	sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n")
	inView, cursorOff := renderBarInputWithOffset(m.tagModal.Input, true, m.theme, m.cursorTracker != nil)
	sb.WriteString(inView + "\n\n")
	if len(m.tagModal.Items) == 0 {
		sb.WriteString(m.theme.MutedText.Render("暂无历史标签，直接输入名称按 Enter 创建") + "\n")
	} else {
		maxShow := 10
		start := 0
		if m.tagModal.Cursor >= maxShow {
			start = m.tagModal.Cursor - maxShow + 1
		}
		end := min(len(m.tagModal.Items), start+maxShow)
		for i := start; i < end; i++ {
			item := m.tagModal.Items[i]
			focused := i == m.tagModal.Cursor
			rail := "  "
			if focused {
				rail = m.theme.AccentRail.Render("┃") + " "
			}
			dot := m.theme.MutedText.Render("○")
			if item.Checked {
				dot = lipgloss.NewStyle().Foreground(m.theme.Success).Render("●")
			}
			label := fmt.Sprintf("#%s (%d)", item.Tag, item.Count)
			if focused {
				sb.WriteString(rail + dot + " " + m.theme.TitleSelected.Render(label) + "\n")
			} else {
				sb.WriteString(rail + dot + " " + m.theme.Title.Render(label) + "\n")
			}
		}
	}
	sb.WriteString("\n" + m.theme.MutedText.Render("Space 勾选 · Enter 新建/确认 · Esc 关闭"))
	return m.theme.ModalBox.Width(w).Render(sb.String()), cursorOff
}

// --- Section Modal ---

type sectionActionKind int

const (
	secActAssign sectionActionKind = iota
	secActAddRule
	secActCreate
	secActDelete
)

type sectionModalMode int

const (
	sectionModeList sectionModalMode = iota
	sectionModeCreate
	sectionModeDelete
)

type sectionAction struct {
	Kind  sectionActionKind
	Label string
	SecID string
	Color string
}

type sectionModalState struct {
	Mode       sectionModalMode
	SessionID  string
	Dir        string
	Options    []sectionAction
	Cursor     int
	NameInput  textinput.Model
	IDInput    textinput.Model
	Field      int // 0=Name, 1=ID, 2=Color, 3=AddDirRule
	ColorIdx   int
	AddDirRule bool
	ErrText    string
	DelCursor  int
	DelConfirm bool
}

func (m *Model) openSectionModal() {
	var sessionID, dir string
	var isUnassigned, isGroup bool

	if g, ok := m.selectedGroupHeader(); ok {
		dir = g.Dir
		isGroup = true
		isUnassigned = g.SectionID == model.SectionUnassigned
	} else if s, ok := m.selectedSession(); ok {
		sessionID = s.Raw.ID
		dir = s.EffectiveDir
		isUnassigned = s.SectionID == model.SectionUnassigned
	}

	opts := make([]sectionAction, 0, len(m.cfg.Sections)*2+4)
	if sessionID != "" {
		for _, sec := range m.cfg.Sections {
			opts = append(opts, sectionAction{
				Kind:  secActAssign,
				Label: fmt.Sprintf("%s (%s)", sec.Name, sec.ID),
				SecID: sec.ID,
				Color: sec.Color,
			})
		}
		opts = append(opts, sectionAction{
			Kind:  secActAssign,
			Label: "未分类",
			SecID: model.SectionUnassigned,
		})
		opts = append(opts, sectionAction{
			Kind:  secActAssign,
			Label: "↺ 清除手动覆盖（恢复目录规则自动匹配）",
			SecID: "",
		})
	}
	if dir != "" {
		for _, sec := range m.cfg.Sections {
			opts = append(opts, sectionAction{
				Kind:  secActAddRule,
				Label: fmt.Sprintf("加入 [%s] 目录规则", sec.Name),
				SecID: sec.ID,
				Color: sec.Color,
			})
		}
	}
	opts = append(opts, sectionAction{
		Kind:  secActCreate,
		Label: "+ 新建分区...",
	})
	if len(m.cfg.Sections) > 0 {
		opts = append(opts, sectionAction{
			Kind:  secActDelete,
			Label: "✕ 删除已有分区...",
		})
	}

	nameTI := textinput.New()
	nameTI.Placeholder = "例如: 学习 / 副业 / 研究"
	nameTI.CharLimit = 32
	nameTI.Width = 38

	idTI := textinput.New()
	idTI.Placeholder = "可选，留空自动生成 (如 study)"
	idTI.CharLimit = 24
	idTI.Width = 38

	m.activeModal = modalSection
	m.sectionModal = sectionModalState{
		Mode:       sectionModeList,
		SessionID:  sessionID,
		Dir:        dir,
		Options:    opts,
		Cursor:     0,
		NameInput:  nameTI,
		IDInput:    idTI,
		ColorIdx:   len(m.cfg.Sections) % len(config.SectionColors),
		AddDirRule: dir != "" && (isGroup || isUnassigned),
	}
}

func (m *Model) enterSectionCreateMode() {
	m.sectionModal.Mode = sectionModeCreate
	m.sectionModal.Field = 0
	m.sectionModal.ErrText = ""
	m.sectionModal.NameInput.SetValue("")
	m.sectionModal.IDInput.SetValue("")
	m.sectionModal.NameInput.Focus()
	m.sectionModal.IDInput.Blur()
}

func (m Model) updateSectionModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.sectionModal.Mode {
	case sectionModeCreate:
		return m.updateSectionCreate(msg)
	case sectionModeDelete:
		return m.updateSectionDelete(msg)
	default:
		return m.updateSectionList(msg)
	}
}

func (m Model) updateSectionList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.activeModal = modalNone
		return m, nil
	case "up", "k":
		if m.sectionModal.Cursor > 0 {
			m.sectionModal.Cursor--
		}
		return m, nil
	case "down", "j":
		if m.sectionModal.Cursor < len(m.sectionModal.Options)-1 {
			m.sectionModal.Cursor++
		}
		return m, nil
	case "enter":
		opt := m.sectionModal.Options[m.sectionModal.Cursor]
		switch opt.Kind {
		case secActCreate:
			(&m).enterSectionCreateMode()
			return m, nil
		case secActDelete:
			m.sectionModal.Mode = sectionModeDelete
			m.sectionModal.DelCursor = 0
			m.sectionModal.DelConfirm = false
			return m, nil
		case secActAddRule:
			if m.sectionModal.Dir != "" {
				pattern := config.ContractHome(m.sectionModal.Dir) + "/**"
				added, err := m.cfg.AddPathRule(m.cfgPath, opt.SecID, pattern)
				if err != nil {
					m.activeModal = modalNone
					return m, m.showToast("写入规则失败: "+err.Error(), true)
				}
				if m.sectionModal.SessionID != "" {
					_ = m.metaStore.SetSectionOverride(m.sectionModal.SessionID, "")
				}
				m.reloadMetaAndApply()
				m.activeModal = modalNone
				if added {
					return m, m.showToast("已添加目录规则: "+pattern, false)
				}
				return m, m.showToast("该目录规则已存在", false)
			}
		default:
			if m.sectionModal.SessionID != "" {
				if err := m.metaStore.SetSectionOverride(m.sectionModal.SessionID, opt.SecID); err != nil {
					m.activeModal = modalNone
					return m, m.showToast("更新分区失败: "+err.Error(), true)
				}
				m.reloadMetaAndApply()
			}
			m.activeModal = modalNone
			return m, m.showToast("已更新分区归属", false)
		}
	}
	return m, nil
}

func (m Model) updateSectionCreate(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxField := 2
	if m.sectionModal.Dir != "" {
		maxField = 3
	}

	switch msg.String() {
	case "esc":
		m.sectionModal.Mode = sectionModeList
		m.sectionModal.ErrText = ""
		m.sectionModal.NameInput.Blur()
		m.sectionModal.IDInput.Blur()
		return m, nil
	case "up", "shift+tab":
		if m.sectionModal.Field > 0 {
			m.sectionModal.Field--
		} else {
			m.sectionModal.Field = maxField
		}
		(&m).syncSectionCreateFocus()
		return m, nil
	case "down", "tab":
		if m.sectionModal.Field < maxField {
			m.sectionModal.Field++
		} else {
			m.sectionModal.Field = 0
		}
		(&m).syncSectionCreateFocus()
		return m, nil
	case "left":
		if m.sectionModal.Field == 2 {
			m.sectionModal.ColorIdx = (m.sectionModal.ColorIdx - 1 + len(config.SectionColors)) % len(config.SectionColors)
			return m, nil
		}
	case "right":
		if m.sectionModal.Field == 2 {
			m.sectionModal.ColorIdx = (m.sectionModal.ColorIdx + 1) % len(config.SectionColors)
			return m, nil
		}
	case " ":
		if m.sectionModal.Field == 3 && m.sectionModal.Dir != "" {
			m.sectionModal.AddDirRule = !m.sectionModal.AddDirRule
			return m, nil
		}
	case "enter":
		name := strings.TrimSpace(m.sectionModal.NameInput.Value())
		if name == "" {
			m.sectionModal.Field = 0
			(&m).syncSectionCreateFocus()
			m.sectionModal.ErrText = "请输入分区名称"
			return m, nil
		}
		var matchPaths []string
		if m.sectionModal.AddDirRule && m.sectionModal.Dir != "" {
			matchPaths = []string{config.ContractHome(m.sectionModal.Dir) + "/**"}
		}
		created, err := m.cfg.AddSection(m.cfgPath, config.SectionConfig{
			ID:         strings.TrimSpace(m.sectionModal.IDInput.Value()),
			Name:       name,
			Color:      config.SectionColors[m.sectionModal.ColorIdx],
			MatchPaths: matchPaths,
		})
		if err != nil {
			m.sectionModal.ErrText = err.Error()
			return m, nil
		}
		if m.sectionModal.SessionID != "" {
			if m.sectionModal.AddDirRule {
				_ = m.metaStore.SetSectionOverride(m.sectionModal.SessionID, "")
			} else {
				_ = m.metaStore.SetSectionOverride(m.sectionModal.SessionID, created.ID)
			}
		}
		m.buildTabs()
		m.reloadMetaAndApply()
		m.activeModal = modalNone
		return m, m.showToast("✓ 已新建分区 ["+created.Name+"]", false)
	}

	var cmd tea.Cmd
	if m.sectionModal.Field == 0 {
		m.sectionModal.NameInput, cmd = m.sectionModal.NameInput.Update(msg)
		m.sectionModal.ErrText = ""
	} else if m.sectionModal.Field == 1 {
		m.sectionModal.IDInput, cmd = m.sectionModal.IDInput.Update(msg)
		m.sectionModal.ErrText = ""
	}
	return m, cmd
}

func (m *Model) syncSectionCreateFocus() {
	if m.sectionModal.Field == 0 {
		m.sectionModal.NameInput.Focus()
	} else {
		m.sectionModal.NameInput.Blur()
	}
	if m.sectionModal.Field == 1 {
		m.sectionModal.IDInput.Focus()
	} else {
		m.sectionModal.IDInput.Blur()
	}
}

func (m Model) updateSectionDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.sectionModal.DelConfirm {
			m.sectionModal.DelConfirm = false
			return m, nil
		}
		m.sectionModal.Mode = sectionModeList
		return m, nil
	case "up", "k":
		if !m.sectionModal.DelConfirm && m.sectionModal.DelCursor > 0 {
			m.sectionModal.DelCursor--
		}
		return m, nil
	case "down", "j":
		if !m.sectionModal.DelConfirm && m.sectionModal.DelCursor < len(m.cfg.Sections)-1 {
			m.sectionModal.DelCursor++
		}
		return m, nil
	case "enter":
		if len(m.cfg.Sections) == 0 {
			m.sectionModal.Mode = sectionModeList
			return m, nil
		}
		if !m.sectionModal.DelConfirm {
			m.sectionModal.DelConfirm = true
			return m, nil
		}
		target := m.cfg.Sections[m.sectionModal.DelCursor]
		if err := m.cfg.DeleteSection(m.cfgPath, target.ID); err != nil {
			m.activeModal = modalNone
			return m, m.showToast("删除分区失败: "+err.Error(), true)
		}
		if m.filter.SectionID == target.ID {
			m.filter.SectionID = model.SectionAll
		}
		m.buildTabs()
		m.reloadMetaAndApply()
		m.activeModal = modalNone
		return m, m.showToast("✓ 已删除分区 ["+target.Name+"]", false)
	}
	return m, nil
}

func (m Model) renderSectionModal() (string, int, int) {
	w := min(68, max(46, m.width-8))
	switch m.sectionModal.Mode {
	case sectionModeCreate:
		var lines []string
		lines = append(lines, m.theme.SectionHeader.Render("新建分区"))
		lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))))
		lines = append(lines, "")

		inputLineRel := -1
		cursorOff := -1

		// Field 0: Name
		lines = append(lines, m.theme.MutedText.Render("分区名称"))
		nameRail := "  "
		if m.sectionModal.Field == 0 {
			nameRail = m.theme.AccentRail.Render("┃") + " "
		}
		nameView, nameOff := renderBarInputWithOffset(m.sectionModal.NameInput, m.sectionModal.Field == 0, m.theme, m.cursorTracker != nil)
		if m.sectionModal.Field == 0 {
			inputLineRel = len(lines)
			cursorOff = nameOff
		}
		lines = append(lines, nameRail+nameView)
		lines = append(lines, "")

		// Field 1: ID
		lines = append(lines, m.theme.MutedText.Render("分区 ID（英文标识，留空自动生成）"))
		idRail := "  "
		if m.sectionModal.Field == 1 {
			idRail = m.theme.AccentRail.Render("┃") + " "
		}
		idView, idOff := renderBarInputWithOffset(m.sectionModal.IDInput, m.sectionModal.Field == 1, m.theme, m.cursorTracker != nil)
		if m.sectionModal.Field == 1 {
			inputLineRel = len(lines)
			cursorOff = idOff
		}
		lines = append(lines, idRail+idView)
		lines = append(lines, "")

		// Field 2: Color Swatch
		lines = append(lines, m.theme.MutedText.Render("颜色标记（←/→ 切换）"))
		colRail := "  "
		if m.sectionModal.Field == 2 {
			colRail = m.theme.AccentRail.Render("┃") + " "
		}
		var swatches []string
		for i, hex := range config.SectionColors {
			dot := lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("●")
			if i == m.sectionModal.ColorIdx {
				swatches = append(swatches, lipgloss.NewStyle().Background(m.theme.AccentSoft).Padding(0, 1).Render(dot))
			} else {
				swatches = append(swatches, " "+dot+" ")
			}
		}
		lines = append(lines, colRail+strings.Join(swatches, ""))

		// Field 3: Optional Dir Rule
		if m.sectionModal.Dir != "" {
			lines = append(lines, "")
			ruleRail := "  "
			if m.sectionModal.Field == 3 {
				ruleRail = m.theme.AccentRail.Render("┃") + " "
			}
			dot := m.theme.MutedText.Render("○")
			if m.sectionModal.AddDirRule {
				dot = lipgloss.NewStyle().Foreground(m.theme.Success).Render("●")
			}
			ruleText := fmt.Sprintf("将目录 %s/** 加入该分区自动规则", truncateWidth(config.ContractHome(m.sectionModal.Dir), 30))
			if m.sectionModal.Field == 3 {
				lines = append(lines, ruleRail+dot+" "+m.theme.TitleSelected.Render(ruleText))
			} else {
				lines = append(lines, ruleRail+dot+" "+m.theme.Title.Render(ruleText))
			}
		}

		if m.sectionModal.ErrText != "" {
			lines = append(lines, "", lipgloss.NewStyle().Foreground(m.theme.Danger).Render("⚠ "+m.sectionModal.ErrText))
		}
		lines = append(lines, "", m.theme.MutedText.Render("Tab/↑/↓ 切换项 · Enter 创建 · Esc 返回"))
		return m.theme.ModalBox.Width(w).Render(strings.Join(lines, "\n")), inputLineRel, cursorOff

	case sectionModeDelete:
		var sb strings.Builder
		sb.WriteString(m.theme.SectionHeader.Render("删除已有分区") + "\n")
		sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n\n")
		if m.sectionModal.DelConfirm && m.sectionModal.DelCursor < len(m.cfg.Sections) {
			target := m.cfg.Sections[m.sectionModal.DelCursor]
			sb.WriteString(lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render(
				fmt.Sprintf("⚠ 确认删除分区 [%s] (%s)？不会删除会话，原规则将移至未分类。", target.Name, target.ID),
			) + "\n\n")
			sb.WriteString(m.theme.MutedText.Render("按 Enter 确认删除 · Esc 返回"))
			return m.theme.ModalBox.Width(w).Render(sb.String()), -1, -1
		}
		for i, sec := range m.cfg.Sections {
			focused := i == m.sectionModal.DelCursor
			rail := "  "
			if focused {
				rail = m.theme.AccentRail.Render("┃") + " "
			}
			dot := m.theme.SectionDot(sec.Name, sec.Color)
			info := fmt.Sprintf("(%s · %d 条规则)", sec.ID, len(sec.MatchPaths))
			if focused {
				sb.WriteString(rail + dot + " " + m.theme.TitleSelected.Render(info) + "\n")
			} else {
				sb.WriteString(rail + dot + " " + m.theme.MutedText.Render(info) + "\n")
			}
		}
		sb.WriteString("\n" + m.theme.MutedText.Render("↑/↓ 选择 · Enter 删除 · Esc 返回"))
		return m.theme.ModalBox.Width(w).Render(sb.String()), -1, -1

	default:
		var sb strings.Builder
		sb.WriteString(m.theme.SectionHeader.Render("调整与管理分区") + "\n")
		sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n\n")
		prevGroup := ""
		for i, opt := range m.sectionModal.Options {
			grp := "manage"
			switch opt.Kind {
			case secActAssign:
				grp = "assign"
			case secActAddRule:
				grp = "rule"
			}
			if grp != prevGroup {
				if prevGroup != "" {
					sb.WriteString("\n")
				}
				switch grp {
				case "assign":
					sb.WriteString(m.theme.MutedText.Render("仅调整当前会话") + "\n")
				case "rule":
					ruleDir := truncateWidth(config.ContractHome(m.sectionModal.Dir)+"/**", max(16, w-24))
					sb.WriteString(m.theme.MutedText.Render("按目录自动归类 · "+ruleDir) + "\n")
				case "manage":
					sb.WriteString(m.theme.MutedText.Render("管理分区") + "\n")
				}
				prevGroup = grp
			}

			focused := i == m.sectionModal.Cursor
			rail := "  "
			if focused {
				rail = m.theme.AccentRail.Render("┃") + " "
			}
			icon := ""
			if opt.Color != "" {
				icon = lipgloss.NewStyle().Foreground(lipgloss.Color(opt.Color)).Render("●") + " "
			} else if opt.Kind == secActAssign && opt.SecID == model.SectionUnassigned {
				icon = m.theme.MutedText.Render("○") + " "
			}
			if focused {
				sb.WriteString(rail + icon + m.theme.TitleSelected.Render(opt.Label) + "\n")
			} else {
				sb.WriteString(rail + icon + m.theme.Title.Render(opt.Label) + "\n")
			}
		}
		sb.WriteString("\n" + m.theme.MutedText.Render("↑/↓ 选择 · Enter 确认 · Esc 取消"))
		return m.theme.ModalBox.Width(w).Render(sb.String()), -1, -1
	}
}

// --- Filter Drawer Modal ---

type filterModalState struct {
	Cursor  int
	AllTags []store.TagCount
}

func (m *Model) openFilterModal() {
	tags := m.activeTagCounts()
	m.activeModal = modalFilter
	m.filterModal = filterModalState{
		Cursor:  0,
		AllTags: tags,
	}
}

func (m *Model) filterOptionCount() int {
	// 6 fixed rows (pinned, running, missingDir, includeApp, showEmpty, timeWindow) + tags + 1 reset
	return 7 + len(m.filterModal.AllTags)
}

func (m Model) updateFilterModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "f":
		m.activeModal = modalNone
		return m, nil
	case "up", "k":
		if m.filterModal.Cursor > 0 {
			m.filterModal.Cursor--
		}
		return m, nil
	case "down", "j":
		if m.filterModal.Cursor < m.filterOptionCount()-1 {
			m.filterModal.Cursor++
		}
		return m, nil
	case "left", "h":
		if m.filterModal.Cursor == 5 {
			switch m.filter.TimeWindow {
			case "":
				m.filter.TimeWindow = "30d"
			case "24h":
				m.filter.TimeWindow = ""
			case "7d":
				m.filter.TimeWindow = "24h"
			case "30d":
				m.filter.TimeWindow = "7d"
			}
			m.applyFilter()
		}
		return m, nil
	case "right", "l":
		if m.filterModal.Cursor == 5 {
			m.cycleTimeWindow()
			m.applyFilter()
		}
		return m, nil
	case "r":
		m.resetFilters()
		m.applyFilter()
		return m, nil
	case " ", "enter":
		idx := m.filterModal.Cursor
		switch idx {
		case 0:
			m.filter.PinnedOnly = !m.filter.PinnedOnly
		case 1:
			m.filter.RunningOnly = !m.filter.RunningOnly
		case 2:
			m.filter.MissingDirOnly = !m.filter.MissingDirOnly
		case 3:
			m.filter.IncludeApp = !m.filter.IncludeApp
			_ = m.reloadAllSessions()
		case 4:
			m.filter.ShowEmpty = !m.filter.ShowEmpty
			_ = m.reloadAllSessions()
		case 5:
			m.cycleTimeWindow()
		default:
			tagIdx := idx - 6
			if tagIdx >= 0 && tagIdx < len(m.filterModal.AllTags) {
				tag := m.filterModal.AllTags[tagIdx].Tag
				m.toggleSelectedTag(tag)
			} else {
				m.resetFilters()
			}
		}
		m.applyFilter()
		return m, nil
	}
	return m, nil
}

func (m *Model) cycleTimeWindow() {
	switch m.filter.TimeWindow {
	case "":
		m.filter.TimeWindow = "24h"
	case "24h":
		m.filter.TimeWindow = "7d"
	case "7d":
		m.filter.TimeWindow = "30d"
	default:
		m.filter.TimeWindow = ""
	}
}

func (m *Model) resetFilters() {
	m.filter.PinnedOnly = false
	m.filter.RunningOnly = false
	m.filter.MissingDirOnly = false
	m.filter.ShowEmpty = false
	m.filter.TimeWindow = ""
	m.filter.SelectedTags = nil
	m.counts = model.SectionCounts(m.allSessions, m.filter.IncludeApp, m.filter.ShowEmpty)
}

func (m *Model) toggleSelectedTag(tag string) {
	for i, t := range m.filter.SelectedTags {
		if t == tag {
			m.filter.SelectedTags = append(m.filter.SelectedTags[:i], m.filter.SelectedTags[i+1:]...)
			return
		}
	}
	m.filter.SelectedTags = append(m.filter.SelectedTags, tag)
}

func (m Model) renderFilterModal() string {
	w := min(58, max(42, m.width-8))
	var sb strings.Builder
	sb.WriteString(m.theme.SectionHeader.Render("高级筛选") + "\n")
	sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n\n")

	renderToggle := func(idx int, label string, active bool) string {
		focused := idx == m.filterModal.Cursor
		rail := "  "
		if focused {
			rail = m.theme.AccentRail.Render("┃") + " "
		}
		dot := m.theme.MutedText.Render("○")
		if active {
			dot = lipgloss.NewStyle().Foreground(m.theme.Accent).Render("●")
		}
		if focused {
			return rail + dot + " " + m.theme.TitleSelected.Render(label)
		}
		return rail + dot + " " + m.theme.Title.Render(label)
	}

	sb.WriteString(m.theme.MutedText.Render("状态与范围") + "\n")
	sb.WriteString(renderToggle(0, "仅显示置顶 (Pinned)", m.filter.PinnedOnly) + "\n")
	sb.WriteString(renderToggle(1, "仅显示运行中 (Running)", m.filter.RunningOnly) + "\n")
	sb.WriteString(renderToggle(2, "仅显示目录已失效", m.filter.MissingDirOnly) + "\n")
	sb.WriteString(renderToggle(3, "包含 Antigravity App 会话", m.filter.IncludeApp) + "\n")
	sb.WriteString(renderToggle(4, "显示空白会话 (0 步)", m.filter.ShowEmpty) + "\n\n")

	// Time window inline segmented pills
	sb.WriteString(m.theme.MutedText.Render("时间范围") + "\n")
	timeFocused := m.filterModal.Cursor == 5
	timeRail := "  "
	if timeFocused {
		timeRail = m.theme.AccentRail.Render("┃") + " "
	}
	windows := []struct{ val, label string }{
		{"", "全部"},
		{"24h", "24h"},
		{"7d", "7d"},
		{"30d", "30d"},
	}
	var pills []string
	for _, win := range windows {
		if m.filter.TimeWindow == win.val {
			pills = append(pills, m.theme.HeaderPillOn.Render(win.label))
		} else {
			pills = append(pills, m.theme.HeaderPill.Render(win.label))
		}
	}
	sb.WriteString(timeRail + strings.Join(pills, " ") + "\n")

	if len(m.filterModal.AllTags) > 0 {
		sb.WriteString("\n" + m.theme.MutedText.Render("标签筛选") + "\n")
		for ti, tc := range m.filterModal.AllTags {
			active := false
			for _, sel := range m.filter.SelectedTags {
				if sel == tc.Tag {
					active = true
					break
				}
			}
			sb.WriteString(renderToggle(6+ti, fmt.Sprintf("#%s (%d)", tc.Tag, tc.Count), active) + "\n")
		}
	}

	resetIdx := 6 + len(m.filterModal.AllTags)
	resetRail := "  "
	if m.filterModal.Cursor == resetIdx {
		resetRail = m.theme.AccentRail.Render("┃") + " "
		sb.WriteString("\n" + resetRail + m.theme.TitleSelected.Render("重置以上所有筛选条件") + "\n")
	} else {
		sb.WriteString("\n" + resetRail + m.theme.MutedText.Render("重置以上所有筛选条件") + "\n")
	}

	sb.WriteString("\n" + m.theme.MutedText.Render("Space/Enter 切换 · ←/→ 时间 · r 重置全部 · Esc 关闭"))
	return m.theme.ModalBox.Width(w).Render(sb.String())
}

// --- Directory Relocate / Logical Override Modal ---

type dirModalState struct {
	IsBatch      bool
	SessionIDs   []string
	Title        string
	OriginalDir  string
	HasOverride  bool
	IsCLI        bool
	Input        textinput.Model
	AllDirs      []string
	Candidates   []dirCandidate
	CommonPrefix string
	Cursor       int
	CursorMoved  bool
	Mode         int // 0=pick/type dir, 1=choose action
	ChosenDir    string
}

func (m *Model) openDirModal() {
	var state dirModalState
	if g, ok := m.selectedGroupHeader(); ok {
		var cliIDs []string
		for _, s := range g.Sessions {
			if s.IsCLI {
				cliIDs = append(cliIDs, s.Raw.ID)
			}
		}
		if len(cliIDs) == 0 {
			m.setToastImmediate("该项目组内没有可迁移的 CLI 会话", true)
			return
		}
		state = dirModalState{
			IsBatch:     true,
			SessionIDs:  cliIDs,
			Title:       fmt.Sprintf("项目组 %s (%d 条会话)", g.Name, len(cliIDs)),
			OriginalDir: g.Dir,
			IsCLI:       true,
		}
	} else if s, ok := m.selectedSession(); ok {
		state = dirModalState{
			IsBatch:     false,
			SessionIDs:  []string{s.Raw.ID},
			Title:       s.DisplayTitle,
			OriginalDir: s.OriginalDir,
			HasOverride: s.Meta.OverrideDir != "",
			IsCLI:       s.IsCLI,
		}
	} else {
		m.setToastImmediate("请先选中一条会话或项目组", true)
		return
	}

	dirSet := make(map[string]bool)
	var dirs []string
	for _, sess := range m.allSessions {
		for _, p := range []string{sess.EffectiveDir, sess.OriginalDir} {
			if p != "" && !dirSet[p] {
				dirSet[p] = true
				dirs = append(dirs, p)
			}
		}
	}

	ti := textinput.New()
	ti.Placeholder = "输入目录路径（支持 ~ 和 Tab 补全），或从下方选择..."
	initVal := state.OriginalDir
	if !state.IsBatch {
		if s, ok := m.selectedSession(); ok && s.EffectiveDir != "" {
			initVal = s.EffectiveDir
		}
	}
	ti.SetValue(config.ContractHome(initVal))
	ti.SetCursor(len([]rune(ti.Value())))
	ti.CharLimit = 240
	ti.Width = 58
	ti.Focus()

	cands, common := buildDirCandidates(ti.Value(), state.OriginalDir, dirs)
	state.Input = ti
	state.AllDirs = dirs
	state.Candidates = cands
	state.CommonPrefix = common

	m.activeModal = modalDir
	m.dirModal = state
}

func (m *Model) refreshDirCandidates() {
	cands, common := buildDirCandidates(m.dirModal.Input.Value(), m.dirModal.OriginalDir, m.dirModal.AllDirs)
	m.dirModal.Candidates = cands
	m.dirModal.CommonPrefix = common
	if m.dirModal.Cursor >= len(cands) {
		m.dirModal.Cursor = max(0, len(cands)-1)
	}
}

func (m Model) updateDirModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.dirModal.Mode == 1 {
		switch msg.String() {
		case "esc":
			m.dirModal.Mode = 0
			return m, nil
		case "1":
			if !m.dirModal.IsCLI {
				m.activeModal = modalNone
				return m, m.showToast("仅 CLI 会话支持原地迁移目录", true)
			}
			cfgDir, err := config.ConfigDir()
			if err != nil {
				return m, m.showToast("获取配置目录失败: "+err.Error(), true)
			}
			res, err := agy.RelocateSessions(agy.RelocateRequest{
				CLIHome:    config.ExpandHome(m.cfg.CLIHome),
				BackupRoot: filepath.Join(cfgDir, "backups"),
				SessionIDs: m.dirModal.SessionIDs,
				OldDir:     m.dirModal.OriginalDir,
				NewDir:     m.dirModal.ChosenDir,
			})
			if err != nil {
				return m, m.showToast("迁移失败: "+err.Error(), true)
			}
			for _, id := range res.RelocatedIDs {
				_ = m.metaStore.SetOverrideDir(id, "")
			}
			m.excerpts = make(map[string]string)
			_ = m.reloadAllSessions()
			m.lastDataFP = agy.DataFingerprint(config.ExpandHome(m.cfg.CLIHome), config.ExpandHome(m.cfg.AppHome), m.filter.IncludeApp)
			m.activeModal = modalNone
			return m, m.showToast(fmt.Sprintf("✓ 已原地迁移 %d 条会话 (备份: %s)", len(res.RelocatedIDs), res.BackupID), false)

		case "2":
			if m.dirModal.IsBatch {
				return m, nil
			}
			if err := m.metaStore.SetOverrideDir(m.dirModal.SessionIDs[0], m.dirModal.ChosenDir); err != nil {
				m.activeModal = modalNone
				return m, m.showToast("设置逻辑映射失败: "+err.Error(), true)
			}
			m.reloadMetaAndApply()
			m.activeModal = modalNone
			return m, m.showToast("✓ 已设置逻辑映射 (恢复时将附带 --add-dir)", false)

		case "3":
			if m.dirModal.IsBatch || !m.dirModal.HasOverride {
				return m, nil
			}
			_ = m.metaStore.SetOverrideDir(m.dirModal.SessionIDs[0], "")
			m.reloadMetaAndApply()
			m.activeModal = modalNone
			return m, m.showToast("✓ 已清除逻辑映射，恢复原始目录", false)
		}
		return m, nil
	}

	switch msg.String() {
	case "esc":
		m.activeModal = modalNone
		return m, nil
	case "up", "ctrl+p":
		if m.dirModal.Cursor > 0 {
			m.dirModal.Cursor--
			m.dirModal.CursorMoved = true
		}
		return m, nil
	case "down", "ctrl+n":
		if m.dirModal.Cursor < len(m.dirModal.Candidates)-1 {
			m.dirModal.Cursor++
			m.dirModal.CursorMoved = true
		}
		return m, nil
	case "tab":
		if len(m.dirModal.Candidates) == 0 {
			return m, nil
		}
		curVal := m.dirModal.Input.Value()
		if !m.dirModal.CursorMoved && len(m.dirModal.Candidates) > 1 && len(m.dirModal.CommonPrefix) > len(curVal) {
			m.dirModal.Input.SetValue(m.dirModal.CommonPrefix)
			m.dirModal.Input.SetCursor(len([]rune(m.dirModal.CommonPrefix)))
			(&m).refreshDirCandidates()
			return m, nil
		}
		chosen := m.dirModal.Candidates[m.dirModal.Cursor].Path
		nextVal := ensureTrailingSlash(config.ContractHome(chosen))
		m.dirModal.Input.SetValue(nextVal)
		m.dirModal.Input.SetCursor(len([]rune(nextVal)))
		m.dirModal.CursorMoved = false
		m.dirModal.Cursor = 0
		(&m).refreshDirCandidates()
		return m, nil
	case "enter":
		typedRaw := strings.TrimSpace(m.dirModal.Input.Value())
		typed := config.ExpandHome(typedRaw)
		var target string
		if m.dirModal.CursorMoved && len(m.dirModal.Candidates) > 0 {
			target = m.dirModal.Candidates[m.dirModal.Cursor].Path
		} else if typed != "" {
			if info, err := os.Stat(typed); err == nil && info.IsDir() {
				target = typed
			} else if len(m.dirModal.Candidates) > 0 {
				target = m.dirModal.Candidates[m.dirModal.Cursor].Path
			} else {
				target = typed
			}
		} else if len(m.dirModal.Candidates) > 0 {
			target = m.dirModal.Candidates[m.dirModal.Cursor].Path
		}
		m.dirModal.ChosenDir = filepath.Clean(target)
		m.dirModal.Mode = 1
		return m, nil
	}

	var cmd tea.Cmd
	m.dirModal.Input, cmd = m.dirModal.Input.Update(msg)
	m.dirModal.CursorMoved = false
	m.dirModal.Cursor = 0
	(&m).refreshDirCandidates()
	return m, cmd
}

func (m Model) renderDirModal() (string, int) {
	w := min(76, max(50, m.width-8))
	innerW := max(24, w-6)
	var sb strings.Builder
	if m.dirModal.Mode == 1 {
		sb.WriteString(m.theme.SectionHeader.Render("选择目录变更方式") + "\n")
		sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", innerW)) + "\n")
		sb.WriteString(m.theme.MutedText.Render("对象  ") + truncateWidth(m.dirModal.Title, max(20, innerW-6)) + "\n")
		targetLines := wrapWidth(config.ContractHome(m.dirModal.ChosenDir), max(20, innerW-6))
		for i, tl := range targetLines {
			if i == 0 {
				sb.WriteString(m.theme.MutedText.Render("目标  ") + m.theme.TitleSelected.Render(tl) + "\n")
			} else {
				sb.WriteString("      " + m.theme.TitleSelected.Render(tl) + "\n")
			}
		}
		sb.WriteString("\n")

		recPill := m.theme.HeaderPillOn.Render("推荐")
		if m.dirModal.IsBatch {
			sb.WriteString("  " + m.theme.Title.Render("[1] 批量原地迁移目录") + " " + recPill + "\n")
			sb.WriteString("      " + m.theme.MutedText.Render(fmt.Sprintf("重绑组内 %d 条对话的 agy 目录，自动备份可回滚", len(m.dirModal.SessionIDs))) + "\n\n")
			sb.WriteString(m.theme.MutedText.Render("按 1 执行 · Esc 返回"))
		} else {
			sb.WriteString("  " + m.theme.Title.Render("[1] 原地迁移目录") + " " + recPill + "\n")
			sb.WriteString("      " + m.theme.MutedText.Render("直接重绑 agy 目录，自动备份可回滚，不产生 fork") + "\n\n")
			sb.WriteString("  " + m.theme.Title.Render("[2] 仅逻辑映射") + "\n")
			sb.WriteString("      " + m.theme.MutedText.Render("不修改 agy 文件，恢复会话时自动附带 --add-dir") + "\n")
			if m.dirModal.HasOverride {
				sb.WriteString("\n  " + m.theme.Title.Render("[3] 清除逻辑映射") + "\n")
				sb.WriteString("      " + m.theme.MutedText.Render("移除覆盖记录，恢复显示 agy 原始目录") + "\n")
				sb.WriteString("\n" + m.theme.MutedText.Render("按 1 / 2 / 3 执行 · Esc 返回"))
			} else {
				sb.WriteString("\n" + m.theme.MutedText.Render("按 1 / 2 执行 · Esc 返回"))
			}
		}
		return m.theme.ModalBox.Width(w).Render(sb.String()), -1
	}

	sb.WriteString(m.theme.SectionHeader.Render("更改关联目录 — "+truncateWidth(m.dirModal.Title, max(16, innerW-16))) + "\n")
	sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", innerW)) + "\n")
	inView, cursorOff := renderBarInputWithOffset(m.dirModal.Input, true, m.theme, m.cursorTracker != nil)
	sb.WriteString(inView + "\n\n")

	if len(m.dirModal.Candidates) == 0 {
		sb.WriteString("  " + m.theme.MutedText.Render("无匹配目录（可直接输入路径按 Enter 继续）") + "\n")
	} else {
		maxShow := 8
		start := 0
		if m.dirModal.Cursor >= maxShow {
			start = m.dirModal.Cursor - maxShow + 1
		}
		end := min(len(m.dirModal.Candidates), start+maxShow)
		for i := start; i < end; i++ {
			cand := m.dirModal.Candidates[i]
			focused := i == m.dirModal.Cursor
			rail := "  "
			if focused {
				rail = m.theme.AccentRail.Render("┃") + " "
			}
			srcTag := m.theme.MutedText.Render(cand.Source)
			srcW := lipgloss.Width(srcTag)
			pathMax := max(12, innerW-lipgloss.Width(rail)-srcW-2)
			dirTxt := truncateWidth(config.ContractHome(cand.Path), pathMax)
			var leftStr string
			if focused {
				leftStr = rail + m.theme.TitleSelected.Render(dirTxt)
			} else {
				leftStr = rail + m.theme.SecondaryText.Render(dirTxt)
			}
			gap := max(1, innerW-lipgloss.Width(leftStr)-srcW)
			sb.WriteString(leftStr + strings.Repeat(" ", gap) + srcTag + "\n")
		}
	}
	sb.WriteString("\n" + m.theme.MutedText.Render("Tab 补全目录 · ↑/↓ 选择 · Enter 下一步 · Esc 取消"))
	return m.theme.ModalBox.Width(w).Render(sb.String()), cursorOff
}

// --- Single-line Input Modal (Rename / Alias / Note) ---

type inputModalState struct {
	SessionID    string
	Purpose      inputPurpose
	Title        string
	CurrentTitle string
	IsCLI        bool
	SyncNative   bool
	Input        textinput.Model
}

func (m *Model) openInputModal(purpose inputPurpose) {
	s, ok := m.selectedSession()
	if !ok {
		m.setToastImmediate("请先选中一条具体会话", true)
		return
	}
	ti := textinput.New()
	ti.CharLimit = 200
	ti.Width = 54
	ti.Focus()

	title := "重命名对话"
	if purpose == inputAlias {
		ti.SetValue(s.DisplayTitle)
		ti.SetCursor(len([]rune(s.DisplayTitle)))
		ti.Placeholder = "输入新的对话名称..."
	} else {
		title = "编辑会话备注（留空清除）"
		ti.SetValue(s.Meta.Note)
		ti.SetCursor(len([]rune(s.Meta.Note)))
		ti.Placeholder = "输入备注信息..."
	}

	m.activeModal = modalInput
	m.inputModal = inputModalState{
		SessionID:    s.Raw.ID,
		Purpose:      purpose,
		Title:        title,
		CurrentTitle: s.DisplayTitle,
		IsCLI:        s.IsCLI,
		SyncNative:   purpose == inputAlias && s.IsCLI,
		Input:        ti,
	}
}

func (m Model) updateInputModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.activeModal = modalNone
		return m, nil
	case "tab":
		if m.inputModal.Purpose == inputAlias && m.inputModal.IsCLI {
			m.inputModal.SyncNative = !m.inputModal.SyncNative
			return m, nil
		}
	case "enter":
		val := strings.TrimSpace(m.inputModal.Input.Value())
		if m.inputModal.Purpose == inputAlias {
			if m.inputModal.SyncNative {
				if val == "" {
					return m, m.showToast("原生重命名标题不能为空（按 Tab 切仅别名可留空清除）", true)
				}
				cliHome := config.ExpandHome(m.cfg.CLIHome)
				if err := agy.RenameConversation(cliHome, m.inputModal.SessionID, val); err != nil {
					return m, m.showToast("重命名失败: "+err.Error(), true)
				}
				_ = m.metaStore.SetAlias(m.inputModal.SessionID, "")
				m.excerpts = make(map[string]string)
				_ = m.reloadAllSessions()
				m.lastDataFP = agy.DataFingerprint(cliHome, config.ExpandHome(m.cfg.AppHome), m.filter.IncludeApp)
				m.activeModal = modalNone
				return m, m.showToast("✓ 已重命名对话: "+val, false)
			}
			err := m.metaStore.SetAlias(m.inputModal.SessionID, val)
			m.activeModal = modalNone
			if err != nil {
				return m, m.showToast("保存别名失败: "+err.Error(), true)
			}
			m.reloadMetaAndApply()
			if val == "" {
				return m, m.showToast("✓ 已清除显示别名", false)
			}
			return m, m.showToast("✓ 已设置显示别名", false)
		}

		err := m.metaStore.SetNote(m.inputModal.SessionID, val)
		m.activeModal = modalNone
		if err != nil {
			return m, m.showToast("保存失败: "+err.Error(), true)
		}
		m.reloadMetaAndApply()
		return m, m.showToast("✓ 已保存备注", false)
	}
	var cmd tea.Cmd
	m.inputModal.Input, cmd = m.inputModal.Input.Update(msg)
	return m, cmd
}

func (m Model) renderInputModal() (string, int, int) {
	w := min(68, max(46, m.width-8))
	innerW := max(24, w-6)
	var lines []string
	lines = append(lines, m.theme.SectionHeader.Render(m.inputModal.Title))
	lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", innerW)))

	if m.inputModal.Purpose == inputAlias && m.inputModal.CurrentTitle != "" {
		lines = append(lines, m.theme.MutedText.Render("当前标题  ")+truncateWidth(m.inputModal.CurrentTitle, max(12, innerW-10)))
	}
	lines = append(lines, "")

	inputLineRel := len(lines)
	inView, cursorOff := renderBarInputWithOffset(m.inputModal.Input, true, m.theme, m.cursorTracker != nil)
	lines = append(lines, m.theme.AccentRail.Render("┃")+" "+inView)

	if m.inputModal.Purpose == inputAlias {
		lines = append(lines, "")
		if m.inputModal.IsCLI {
			dotOn := lipgloss.NewStyle().Foreground(m.theme.Accent).Render("●")
			dotOff := m.theme.MutedText.Render("○")
			if m.inputModal.SyncNative {
				lines = append(lines, "  "+dotOn+" "+m.theme.TitleSelected.Render("同步修改 agy 原生标题（agy CLI 与 agys 保持一致）"))
				lines = append(lines, "  "+dotOff+" "+m.theme.MutedText.Render("仅在 agys 中设置显示别名（不修改 agy 文件）"))
			} else {
				lines = append(lines, "  "+dotOff+" "+m.theme.MutedText.Render("同步修改 agy 原生标题（agy CLI 与 agys 保持一致）"))
				lines = append(lines, "  "+dotOn+" "+m.theme.TitleSelected.Render("仅在 agys 中设置显示别名（不修改 agy 文件）"))
			}
		} else {
			lines = append(lines, m.theme.MutedText.Render("  ○ 当前为 App 会话，将仅在 agys 中设置显示别名"))
		}
		lines = append(lines, "", m.theme.MutedText.Render("Enter 保存 · Tab 切换方式 · Ctrl+U 清空 · Esc 取消"))
	} else {
		lines = append(lines, "", m.theme.MutedText.Render("Enter 保存 · Ctrl+U 清空 · Esc 取消"))
	}

	return m.theme.ModalBox.Width(w).Render(strings.Join(lines, "\n")), inputLineRel, cursorOff
}

// --- Multi-path Copy Modal ---

type pathsModalState struct {
	Paths  []string
	Cursor int
}

func (m *Model) openPathsModal() {
	s, ok := m.selectedSession()
	if !ok {
		m.setToastImmediate("请先选中一条具体会话", true)
		return
	}
	paths := append([]string{}, s.Raw.WorkspacePaths...)
	if s.Meta.OverrideDir != "" {
		paths = append([]string{config.ExpandHome(s.Meta.OverrideDir)}, paths...)
	}
	if len(paths) == 0 {
		m.setToastImmediate("该会话没有关联目录", true)
		return
	}
	m.activeModal = modalPaths
	m.pathsModal = pathsModalState{Paths: paths}
}

func (m Model) updatePathsModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.activeModal = modalNone
		return m, nil
	case "up", "k":
		if m.pathsModal.Cursor > 0 {
			m.pathsModal.Cursor--
		}
		return m, nil
	case "down", "j":
		if m.pathsModal.Cursor < len(m.pathsModal.Paths)-1 {
			m.pathsModal.Cursor++
		}
		return m, nil
	case "enter":
		chosen := m.pathsModal.Paths[m.pathsModal.Cursor]
		m.activeModal = modalNone
		if err := CopyToClipboard(chosen); err != nil {
			return m, m.showToast("复制失败: "+err.Error(), true)
		}
		return m, m.showToast("✓ 已复制路径: "+config.ContractHome(chosen), false)
	}
	return m, nil
}

func (m Model) renderPathsModal() string {
	w := min(74, max(44, m.width-8))
	var sb strings.Builder
	sb.WriteString(m.theme.SectionHeader.Render("选择要复制的路径") + "\n")
	sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n\n")
	for i, p := range m.pathsModal.Paths {
		focused := i == m.pathsModal.Cursor
		rail := "  "
		if focused {
			rail = m.theme.AccentRail.Render("┃") + " "
			sb.WriteString(rail + m.theme.TitleSelected.Render(config.ContractHome(p)) + "\n")
		} else {
			sb.WriteString(rail + m.theme.Title.Render(config.ContractHome(p)) + "\n")
		}
	}
	sb.WriteString("\n" + m.theme.MutedText.Render("Enter 复制 · Esc 取消"))
	return m.theme.ModalBox.Width(w).Render(sb.String())
}

// --- Maintenance Modal ---

type maintModalState struct {
	SessionID string
	Title     string
	Cursor    int
	Confirm   bool
}

func (m *Model) openMaintModal() {
	s, ok := m.selectedSession()
	if !ok {
		m.setToastImmediate("请先选中一条具体会话", true)
		return
	}
	m.activeModal = modalMaint
	m.maintModal = maintModalState{
		SessionID: s.Raw.ID,
		Title:     s.DisplayTitle,
	}
}

func (m Model) updateMaintModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.activeModal = modalNone
		return m, nil
	case "up", "k", "down", "j":
		if !m.maintModal.Confirm {
			m.maintModal.Cursor = 1 - m.maintModal.Cursor
		}
		return m, nil
	case "enter":
		if m.maintModal.Cursor == 1 && !m.maintModal.Confirm {
			m.maintModal.Confirm = true
			return m, nil
		}
		id := m.maintModal.SessionID
		cursor := m.maintModal.Cursor
		m.activeModal = modalNone
		return m, runMaintCmd(id, cursor == 1)
	}
	return m, nil
}

func (m Model) renderMaintModal() string {
	w := min(68, max(44, m.width-8))
	var sb strings.Builder
	sb.WriteString(m.theme.SectionHeader.Render("会话维护 (agy conversations)") + "\n")
	sb.WriteString(m.theme.Divider.Render(strings.Repeat("─", max(20, w-6))) + "\n")
	sb.WriteString(m.theme.MutedText.Render("目标: "+truncateWidth(m.maintModal.Title, 52)) + "\n\n")
	if m.maintModal.Confirm {
		sb.WriteString(lipgloss.NewStyle().Foreground(m.theme.Danger).Bold(true).Render("⚠ 确认永久删除此会话？按 Enter 确认，Esc 取消"))
		return m.theme.ModalBox.Width(w).Render(sb.String())
	}
	opts := []string{
		"压缩会话 (agy conversations compact -y <id>，保留备份)",
		"删除会话 (agy conversations clean -y <id>，不可撤销)",
	}
	for i, o := range opts {
		focused := i == m.maintModal.Cursor
		rail := "  "
		if focused {
			rail = m.theme.AccentRail.Render("┃") + " "
			sb.WriteString(rail + m.theme.TitleSelected.Render(o) + "\n")
		} else {
			sb.WriteString(rail + m.theme.Title.Render(o) + "\n")
		}
	}
	sb.WriteString("\n" + m.theme.MutedText.Render("Enter 执行 · Esc 取消"))
	return m.theme.ModalBox.Width(w).Render(sb.String())
}

// --- Sort Picker Modal ---

type sortModalState struct {
	Cursor int
	Asc    bool
}

func (m *Model) openSortModal() {
	m.activeModal = modalSort
	m.sortModal = sortModalState{
		Cursor: int(m.filter.Sort),
		Asc:    m.filter.SortAsc,
	}
}

func (m Model) updateSortModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	apply := func(idx int) (tea.Model, tea.Cmd) {
		if idx < 0 || idx > 3 {
			idx = 0
		}
		m.filter.Sort = model.SortField(idx)
		m.filter.SortAsc = m.sortModal.Asc
		m.applyFilter()
		m.persistSortState()
		m.activeModal = modalNone
		return m, m.showToast("排序: "+m.filter.Sort.LabelWithOrder(m.filter.SortAsc), false)
	}

	switch msg.String() {
	case "esc", "q", "s":
		m.activeModal = modalNone
		return m, nil
	case "up", "k":
		if m.sortModal.Cursor > 0 {
			m.sortModal.Cursor--
		}
		return m, nil
	case "down", "j":
		if m.sortModal.Cursor < 3 {
			m.sortModal.Cursor++
		}
		return m, nil
	case "left", "right", "h", "l", " ", "tab":
		m.sortModal.Asc = !m.sortModal.Asc
		return m, nil
	case "1":
		return apply(0)
	case "2":
		return apply(1)
	case "3":
		return apply(2)
	case "4":
		return apply(3)
	case "enter":
		return apply(m.sortModal.Cursor)
	}
	return m, nil
}

func (m Model) renderSortModal() string {
	type sortOpt struct {
		key  string
		name string
		desc string
	}
	opts := []sortOpt{
		{"[1]", "修改时间", "最近更新"},
		{"[2]", "用户输入", "最近提问"},
		{"[3]", "体积大小", "磁盘占用"},
		{"[4]", "对话步数", "交互轮次"},
	}

	w := min(60, max(44, m.width-8))
	innerW := w - 6
	var lines []string
	lines = append(lines, m.theme.SectionHeader.Render("排序方式"))
	lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", max(20, innerW))))
	lines = append(lines, "")
	lines = append(lines, m.theme.MutedText.Render("排序字段"))

	for i, opt := range opts {
		focused := i == m.sortModal.Cursor
		active := model.SortField(i) == m.filter.Sort
		rail := "  "
		if focused {
			rail = m.theme.AccentRail.Render("┃") + " "
		}
		dot := m.theme.MutedText.Render("○")
		if active {
			dot = lipgloss.NewStyle().Foreground(m.theme.Success).Render("●")
		}
		label := fmt.Sprintf("%s %-8s  %s", opt.key, opt.name, opt.desc)
		if focused {
			lines = append(lines, rail+dot+" "+m.theme.TitleSelected.Render(label))
		} else {
			lines = append(lines, rail+dot+" "+m.theme.Title.Render(label))
		}
	}

	lines = append(lines, "")
	lines = append(lines, m.theme.MutedText.Render("排序方向"))
	descDot := lipgloss.NewStyle().Foreground(m.theme.Success).Render("●")
	ascDot := m.theme.MutedText.Render("○")
	descTxt := m.theme.TitleSelected.Render("降序 ↓（大→小 / 新→旧）")
	ascTxt := m.theme.MutedText.Render("升序 ↑（小→大 / 旧→新）")
	if m.sortModal.Asc {
		descDot = m.theme.MutedText.Render("○")
		ascDot = lipgloss.NewStyle().Foreground(m.theme.Success).Render("●")
		descTxt = m.theme.MutedText.Render("降序 ↓（大→小 / 新→旧）")
		ascTxt = m.theme.TitleSelected.Render("升序 ↑（小→大 / 旧→新）")
	}
	lines = append(lines, "  "+descDot+" "+descTxt+"   "+ascDot+" "+ascTxt)
	lines = append(lines, "")
	lines = append(lines, m.theme.MutedText.Render("↑/↓ 或 1-4 选字段 · ←/→/Space 切升降序 · Enter 确认 · Esc 取消"))
	return m.theme.ModalBox.Width(w).Render(strings.Join(lines, "\n"))
}

// --- Help Modal ---

func (m Model) renderHelpModal() string {
	type helpItem struct {
		key  string
		desc string
	}
	renderRow := func(it helpItem, keyColW int) string {
		paddedKey := padRightWidth(it.key, keyColW)
		return "  " + m.theme.KeyCap.Render(paddedKey) + "  " + m.theme.SecondaryText.Render(it.desc)
	}

	navItems := []helpItem{
		{"↑↓ / jk", "上下选择项目或会话"},
		{"Home / G", "跳至顶部 / 底部"},
		{"^u / ^d", "向上 / 向下翻半页"},
		{"Space", "折叠 / 展开项目组"},
		{"← / →", "回项目组或折叠 / 展开"},
		{"m / M", "切换项目分组 / 时间线"},
		{"z / Z", "全部折叠 / 全部展开"},
		{"1..9 / Tab", "切换分区标签页"},
	}

	searchItems := []helpItem{
		{"/", "实时搜索（Tab 补全）"},
		{"Ctrl+F", "切换正文全文检索"},
		{"f", "打开高级筛选抽屉"},
		{"Ctrl+L", "清空搜索与筛选"},
		{"s / S", "选择排序 / 翻转升降序"},
		{"a", "切换 CLI / 全部范围"},
	}

	actionItems := []helpItem{
		{"Enter", "进入目录并恢复会话"},
		{"y / Y", "复制路径（Y 选多路径）"},
		{"c / C", "复制 cd / resume 命令"},
		{"o", "在 Finder 中打开目录"},
		{"R", "重命名对话 / 别名"},
		{"n", "编辑会话备注"},
		{"p", "置顶 / 取消置顶"},
		{"x", "压缩或删除会话"},
	}

	manageItems := []helpItem{
		{"t", "管理会话标签"},
		{"g", "调整 / 新建 / 删除分区"},
		{"d", "迁移目录（Tab 补全）"},
		{"v", "显隐右侧详情面板"},
		{"r", "刷新会话列表"},
		{"? / q", "关闭帮助 / 退出"},
	}

	syntaxLeft := []helpItem{
		{"#标签", "按标签筛选"},
		{"@路径", "按目录路径筛选"},
		{"<24h / >7d", "按时间筛选（支持 today）"},
	}
	syntaxRight := []helpItem{
		{"sec:work", "按分区精确筛选"},
		{"ft:关键词", "FTS5 正文全文检索"},
		{"Tab", "输入 #/@/sec: 自动补全"},
	}

	renderHeader := func(innerW int) []string {
		leftHdr := m.theme.SectionHeader.Render("agys 快捷键速查")
		rightHdr := m.theme.MutedText.Render("按 ? 或 Esc 关闭")
		gap := max(2, innerW-lipgloss.Width(leftHdr)-lipgloss.Width(rightHdr))
		return []string{
			leftHdr + strings.Repeat(" ", gap) + rightHdr,
			m.theme.Divider.Render(strings.Repeat("─", max(20, innerW))),
		}
	}

	if m.width >= 96 {
		w := min(98, max(90, m.width-6))
		innerW := w - 6
		sep := "  " + m.theme.Divider.Render("│") + "  "
		sepW := lipgloss.Width(sep)
		leftColW := (innerW - sepW + 3) / 2
		rightColW := innerW - sepW - leftColW
		const (
			leftKeyW        = 10
			rightKeyW       = 6
			rightSyntaxKeyW = 9
		)

		leftLines := []string{m.theme.SectionHeader.Render("导航与视图")}
		for _, it := range navItems {
			leftLines = append(leftLines, truncateWidth(renderRow(it, leftKeyW), leftColW))
		}
		leftLines = append(leftLines, "", m.theme.SectionHeader.Render("搜索与筛选"))
		for _, it := range searchItems {
			leftLines = append(leftLines, truncateWidth(renderRow(it, leftKeyW), leftColW))
		}

		rightLines := []string{m.theme.SectionHeader.Render("会话操作")}
		for _, it := range actionItems {
			rightLines = append(rightLines, truncateWidth(renderRow(it, rightKeyW), rightColW))
		}
		rightLines = append(rightLines, "", m.theme.SectionHeader.Render("整理与界面"))
		for _, it := range manageItems {
			rightLines = append(rightLines, truncateWidth(renderRow(it, rightKeyW), rightColW))
		}

		for len(leftLines) < len(rightLines) {
			leftLines = append(leftLines, "")
		}
		for len(rightLines) < len(leftLines) {
			rightLines = append(rightLines, "")
		}

		bodyLines := make([]string, 0, len(leftLines))
		for i := range leftLines {
			bodyLines = append(bodyLines, padRightWidth(leftLines[i], leftColW)+sep+rightLines[i])
		}

		syntaxLines := []string{m.theme.SectionHeader.Render("行内搜索语法")}
		for i := range syntaxLeft {
			l := truncateWidth(renderRow(syntaxLeft[i], leftKeyW), leftColW)
			r := truncateWidth(renderRow(syntaxRight[i], rightSyntaxKeyW), rightColW)
			syntaxLines = append(syntaxLines, padRightWidth(l, leftColW)+sep+r)
		}

		lines := renderHeader(innerW)
		lines = append(lines, "")
		lines = append(lines, bodyLines...)
		lines = append(lines, "")
		lines = append(lines, m.theme.Divider.Render(strings.Repeat("─", max(20, innerW))))
		lines = append(lines, syntaxLines...)
		return m.theme.ModalBox.Width(w).Render(strings.Join(lines, "\n"))
	}

	w := min(72, max(48, m.width-6))
	innerW := w - 6
	const keyColW = 10
	lines := renderHeader(innerW)

	addSection := func(title string, items []helpItem) {
		lines = append(lines, "", m.theme.SectionHeader.Render(title))
		for _, it := range items {
			lines = append(lines, truncateWidth(renderRow(it, keyColW), innerW))
		}
	}
	addSection("导航与视图", navItems)
	addSection("搜索与筛选", searchItems)
	addSection("会话操作", actionItems)
	addSection("整理与界面", manageItems)
	addSection("行内搜索语法", append(append([]helpItem{}, syntaxLeft...), syntaxRight...))

	return m.theme.ModalBox.Width(w).Render(strings.Join(lines, "\n"))
}
