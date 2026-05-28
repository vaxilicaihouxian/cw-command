package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type fuzzyItem struct {
	name   string
	prefix string // coding-worker- 之后的短名
}

type fuzzyModel struct {
	items    []fuzzyItem
	filtered []fuzzyItem
	input    textinput.Model
	cursor   int
	selected string
	quit     bool
}

func newFuzzyModel(items []string) fuzzyModel {
	fi := make([]fuzzyItem, len(items))
	for i, name := range items {
		prefix := name
		if strings.HasPrefix(name, workflowPrefix) {
			prefix = name[len(workflowPrefix):]
		}
		fi[i] = fuzzyItem{name: name, prefix: prefix}
	}

	ti := textinput.New()
	ti.Placeholder = "输入关键字过滤..."
	ti.Focus()
	ti.CharLimit = 100
	ti.Width = 40

	return fuzzyModel{
		items:    fi,
		filtered: fi,
		input:    ti,
	}
}

func (m fuzzyModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m fuzzyModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEnter:
			if len(m.filtered) > 0 {
				m.selected = m.filtered[m.cursor].name
			}
			m.quit = true
			return m, tea.Quit

		case tea.KeyCtrlC, tea.KeyEsc:
			m.quit = true
			return m, tea.Quit

		case tea.KeyUp:
			if m.cursor > 0 {
				m.cursor--
			}

		case tea.KeyDown:
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}

		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			m.filter()
			if m.cursor >= len(m.filtered) {
				m.cursor = max(len(m.filtered)-1, 0)
			}
			return m, cmd
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *fuzzyModel) filter() {
	q := strings.ToLower(m.input.Value())
	if q == "" {
		m.filtered = m.items
		return
	}
	var result []fuzzyItem
	for _, item := range m.items {
		if strings.Contains(strings.ToLower(item.prefix), q) || strings.Contains(strings.ToLower(item.name), q) {
			result = append(result, item)
		}
	}
	m.filtered = result
}

func (m fuzzyModel) View() string {
	var b strings.Builder

	b.WriteString("  " + brand.Render("选择工作流") + "\n")
	b.WriteString("  " + m.input.View() + "\n\n")

	if len(m.filtered) == 0 {
		b.WriteString("  " + dim.Render("无匹配结果") + "\n")
	}

	maxShow := 10
	show := m.filtered
	if len(show) > maxShow {
		show = show[:maxShow]
	}

	for i, item := range show {
		cursor := "  "
		style := valueStyle
		if i == m.cursor {
			cursor = highlight.Render("› ")
			style = highlight.Bold(true)
		}
		b.WriteString(fmt.Sprintf("  %s%s\n", cursor, style.Render(item.prefix)))
	}

	if len(m.filtered) > maxShow {
		b.WriteString("  " + dim.Render(fmt.Sprintf("  ... 还有 %d 项", len(m.filtered)-maxShow)) + "\n")
	}

	b.WriteString("\n  " + dim.Render("↑↓ 选择 · 输入过滤 · Enter 确认 · Esc 取消"))

	return b.String()
}

// runFuzzyFinder 启动交互式 fuzzy finder 选择工作流，返回选中的工作流名。
// 如果用户取消或无匹配，返回空字符串。
func runFuzzyFinder(workflows []string) string {
	if len(workflows) == 0 {
		return ""
	}

	if len(workflows) == 1 {
		name := workflows[0]
		fmt.Printf("  %s %s\n", tagOK(), infoLine("自动选择工作流", name))
		return name
	}

	p := tea.NewProgram(newFuzzyModel(workflows), tea.WithAltScreen())
	m, err := p.Run()
	if err != nil {
		// fallback 到简单选择
		fmt.Fprintf(os.Stderr, "Fuzzy finder 启动失败: %v\n", err)
		return fallbackSelect(workflows)
	}

	result := m.(fuzzyModel)
	if result.quit && result.selected == "" {
		fmt.Fprintln(os.Stderr, "已取消")
		os.Exit(1)
	}

	return result.selected
}

// fallbackSelect 在 bubbletea 不可用时回退到简单编号选择
func fallbackSelect(workflows []string) string {
	fmt.Println("  " + brand.Render("可用工作流:"))
	for i, w := range workflows {
		short := w
		if strings.HasPrefix(w, workflowPrefix) {
			short = w[len(workflowPrefix):]
		}
		fmt.Printf("    %s %d. %s\n", listItemStyle.Render("›"), i+1, valueStyle.Render(short))
	}
	fmt.Print("  " + labelStyle.Render("选择工作流 [1]: "))
	var choice string
	fmt.Scanln(&choice)
	idx := 0
	if choice != "" {
		fmt.Sscanf(choice, "%d", &idx)
		idx--
	}
	if idx < 0 || idx >= len(workflows) {
		idx = 0
	}
	return workflows[idx]
}
