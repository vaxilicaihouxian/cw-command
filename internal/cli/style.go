package cli

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	brand    = lipgloss.NewStyle().Foreground(lipgloss.Color("#7C4DFF")).Bold(true)
	success  = lipgloss.NewStyle().Foreground(lipgloss.Color("#4CAF50")).Bold(true)
	warning  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF9800")).Bold(true)
	danger   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F44336")).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9E9E9E"))
	highlight = lipgloss.NewStyle().Foreground(lipgloss.Color("#42A5F5"))
	dim      = lipgloss.NewStyle().Foreground(lipgloss.Color("#616161"))

	sectionStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7C4DFF")).
			Bold(true).
			MarginTop(1)

	listItemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#B0BEC5"))

	labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#78909C"))

	valueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ECEFF1"))
)

func tagOK() string     { return success.Render("✓") }
func tagFail() string   { return danger.Render("✗") }
func tagWarn() string   { return warning.Render("!") }
func tagFound() string  { return success.Render("●") }
func tagMiss() string   { return danger.Render("○") }

func sectionHeader(title string) {
	w := lipgloss.Width(title) + 4
	line := strings.Repeat("─", max(w, 40))
	fmt.Fprintf(colorWriter{}, "\n%s\n  %s\n%s\n",
		brand.Render(line),
		brand.Render(title),
		brand.Render(line),
	)
}

func statusTag(ok bool, text string) string {
	if ok {
		return fmt.Sprintf("%s %s", tagOK(), text)
	}
	return fmt.Sprintf("%s %s", tagFail(), text)
}

func foundTag(found bool, text string) string {
	if found {
		return fmt.Sprintf("%s %s", tagFound(), text)
	}
	return fmt.Sprintf("%s %s", tagMiss(), text)
}

func infoLine(label, value string) string {
	return fmt.Sprintf("  %s  %s", labelStyle.Render(label+":"), valueStyle.Render(value))
}

func actionLine(action, target string) string {
	return fmt.Sprintf("  %s %s", highlight.Render(action), valueStyle.Render(target))
}

type colorWriter struct{}

func (colorWriter) Write(p []byte) (int, error) {
	fmt.Print(string(p))
	return len(p), nil
}

func printBanner() {
	banner := `
   ██████╗██╗   ██╗██████╗ ███████╗
  ██╔════╝╚██╗ ██╔╝██╔══██╗██╔════╝
  ██║      ╚████╔╝ ██████╔╝███████╗
  ██║       ╚██╔╝  ██╔══██╗╚════██║
  ╚██████╗   ██║   ██████╔╝███████║
   ╚═════╝   ╚═╝   ╚═════╝ ╚══════╝
`
	fmt.Println(brand.Render(banner))
	fmt.Println(dim.Render("  基于 Hatchet 工作流的命令行工具"))
	fmt.Println()
}
