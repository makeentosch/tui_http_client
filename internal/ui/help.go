package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

// helpRow — одна строка горячей клавиши.
type helpRow struct {
	key  string
	desc string
}

// helpSection — секция в таблице помощи.
type helpSection struct {
	title string
	rows  []helpRow
}

// BindingSection — публичный тип для передачи реальных key.Binding в NewHelpModel.
type BindingSection struct {
	Title    string
	Bindings []key.Binding
}

// HelpModel — модель экрана помощи.
type HelpModel struct {
	sections []helpSection
}

// NewHelpModel создаёт HelpModel из реальных key.Binding-секций.
func NewHelpModel(sections []BindingSection) HelpModel {
	var internal []helpSection
	for _, s := range sections {
		rows := make([]helpRow, 0, len(s.Bindings))
		for _, b := range s.Bindings {
			h := b.Help()
			if h.Key != "" {
				rows = append(rows, helpRow{key: h.Key, desc: h.Desc})
			}
		}
		if len(rows) > 0 {
			internal = append(internal, helpSection{title: s.Title, rows: rows})
		}
	}
	return HelpModel{sections: internal}
}

// View рендерит содержимое overlay (без рамки — рамка добавляется в RenderHelpOverlay).
func (m HelpModel) View() string {
	var sb strings.Builder

	sb.WriteString(Theme.Bold.Render("Keyboard Shortcuts") + "\n\n")

	// Рендерим секции в два столбца
	half := (len(m.sections) + 1) / 2
	left := m.sections[:half]
	right := m.sections[half:]

	leftStr := renderSections(left, 38)
	rightStr := renderSections(right, 38)

	combined := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(42).Render(leftStr),
		lipgloss.NewStyle().Width(42).Render(rightStr),
	)
	sb.WriteString(combined)

	sb.WriteString("\n\n" + Theme.Muted.Render("Press ? or esc to close"))
	return sb.String()
}

func renderSections(sections []helpSection, width int) string {
	var sb strings.Builder
	for _, sec := range sections {
		sb.WriteString(Theme.Highlight.Render(sec.title) + "\n")
		for _, row := range sec.rows {
			keyStr := Theme.Bold.Render(fmt.Sprintf("  %-16s", row.key))
			descStr := Theme.Muted.Render(row.desc)
			sb.WriteString(keyStr + descStr + "\n")
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// RenderHelpOverlay накладывает overlay поверх base layout.
// Использует lipgloss.Place для центрирования, затемняет фон.
func RenderHelpOverlay(base, content string, w, h int) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1, 3).
		Background(lipgloss.Color("235")).
		Render(content)

	// Накладываем overlay по центру экрана
	return lipgloss.Place(
		w, h,
		lipgloss.Center,
		lipgloss.Center,
		box,
		lipgloss.WithWhitespaceBackground(lipgloss.Color("236")),
	)
}
