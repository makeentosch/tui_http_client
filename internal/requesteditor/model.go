package requesteditor

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"htui/internal/types"
	"htui/internal/ui"
)

// EditorTab — вкладка в редакторе запроса.
type EditorTab int

const (
	TabBody EditorTab = iota
	TabHeaders
	TabParams
	TabAuth
)

var tabNames = []string{"Body", "Headers", "Params", "Auth"}

// FocusField — текущий активный элемент внутри editor.
type FocusField int

const (
	FieldMethod FocusField = iota
	FieldURL
	FieldTabBar     // строка с табами (Body  Headers  Params  Auth)
	FieldTabContent // содержимое активной таба (ниже таб бара)
)

// --- Сообщения вверх в App ---

type SendRequestMsg struct{ Request types.SavedRequest }
type SaveRequestMsg struct{ Request types.SavedRequest }
type SaveAsTemplateMsg struct{ Request types.SavedRequest }

// clearFlashMsg сбрасывает flash-статус после таймера.
type clearFlashMsg struct{}

// --- Модель ---

type Model struct {
	current types.SavedRequest
	dirty   bool

	// Поля
	urlInput    textinput.Model
	bodyInput   textarea.Model
	headerTable KVTable
	paramTable  KVTable
	bodyModeIdx int // индекс в []BodyMode

	// Auth
	authTypeIdx  int // 0=none, 1=bearer
	tokenInput   textinput.Model
	tokenVisible bool

	// UI-состояние
	activeTab      EditorTab
	focusField     FocusField
	methodIdx      int // индекс в types.HTTPMethods
	focused        bool
	width          int
	height         int
	validationErrs []string // показываются под URL при ошибке
	flashMsg       string   // кратковременное уведомление о сохранении
	keys           KeyMap
}

var bodyModes = []types.BodyMode{
	types.BodyModeNone,
	types.BodyModeRawText,
	types.BodyModeJSON,
	types.BodyModeForm,
}

var bodyModeLabels = []string{"none", "raw", "json", "form"}

// New создаёт пустой редактор.
func New() Model {
	url := textinput.New()
	url.Placeholder = "https://api.example.com/endpoint"
	url.CharLimit = 2000
	url.Focus()

	body := textarea.New()
	body.Placeholder = "Request body..."
	body.CharLimit = 0 // без ограничений
	body.SetHeight(8)

	token := textinput.New()
	token.Placeholder = "Enter bearer token..."
	token.EchoMode = textinput.EchoPassword
	token.CharLimit = 500

	return Model{
		current:     types.NewSavedRequest(),
		urlInput:    url,
		bodyInput:   body,
		headerTable: NewKVTable(),
		paramTable:  NewKVTable(),
		tokenInput:  token,
		focusField:  FieldURL,
		keys:        DefaultKeyMap,
	}
}

// LoadRequest загружает существующий запрос в редактор.
func (m Model) LoadRequest(r types.SavedRequest) Model {
	m.current = r
	m.dirty = false

	// URL
	m.urlInput.SetValue(r.URL)

	// Method
	m.methodIdx = 0
	for i, method := range types.HTTPMethods {
		if method == r.Method {
			m.methodIdx = i
			break
		}
	}

	// Body mode
	m.bodyModeIdx = 0
	for i, bm := range bodyModes {
		if bm == r.BodyMode {
			m.bodyModeIdx = i
			break
		}
	}
	m.bodyInput.SetValue(r.Body)

	// Headers / Params
	m.headerTable = FromHeaders(r.Headers)
	m.paramTable = FromParams(r.Params)

	// Auth
	if r.Auth.Type == types.AuthBearer {
		m.authTypeIdx = 1
	} else {
		m.authTypeIdx = 0
	}
	m.tokenInput.SetValue(r.Auth.Token)
	m.tokenVisible = r.Auth.TokenVisible

	m.validationErrs = nil
	return m
}

// Clear сбрасывает редактор в пустое состояние, полностью сохраняя dimensions и UI состояние.
func (m Model) Clear() Model {
	// Save state
	savedWidth := m.width
	savedHeight := m.height
	savedFocusField := m.focusField
	savedActiveTab := m.activeTab

	// Create completely fresh model
	m = New()

	// Restore ALL dimensions and UI state
	m.width = savedWidth
	m.height = savedHeight
	m.focusField = savedFocusField
	m.activeTab = savedActiveTab

	// Re-apply all size-dependent settings by calling SetSize explicitly
	if savedWidth > 0 && savedHeight > 0 {
		m.applySize(savedWidth, savedHeight)
	}

	return m
}

// CurrentID возвращает ID текущего запроса (для сравнения при удалении).
func (m Model) CurrentID() string {
	return m.current.ID
}

func (m Model) MarkDirty() Model {
	m.dirty = true
	return m
}

// BuildRequest собирает types.SavedRequest из текущего состояния полей.
func (m Model) BuildRequest() types.SavedRequest {
	r := m.current
	r.Method = types.HTTPMethods[m.methodIdx]
	r.URL = m.urlInput.Value()
	r.BodyMode = bodyModes[m.bodyModeIdx]
	r.Body = m.bodyInput.Value()
	r.Headers = m.headerTable.ToHeaders()
	r.Params = m.paramTable.ToParams()

	if m.authTypeIdx == 1 {
		r.Auth = types.AuthConfig{
			Type:         types.AuthBearer,
			Token:        m.tokenInput.Value(),
			TokenVisible: m.tokenVisible,
		}
	} else {
		r.Auth = types.AuthConfig{Type: types.AuthNone}
	}

	return r
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg.(type) {
	case clearFlashMsg:
		m.flashMsg = ""
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Send):
			req := m.BuildRequest()
			result := Validate(req)
			if !result.Valid {
				m.validationErrs = result.Errors
				return m, nil
			}
			m.validationErrs = nil
			return m, func() tea.Msg { return SendRequestMsg{Request: req} }

		case key.Matches(msg, m.keys.Save):
			req := m.BuildRequest()
			req.ID = fmt.Sprintf("%d", time.Now().UnixNano())
			method := types.HTTPMethods[m.methodIdx]
			req.Name = method + " request"
			req.CreatedAt = time.Now()
			req.UpdatedAt = time.Now()
			m.dirty = false
			m.flashMsg = "✓ saved"
			return m, tea.Batch(
				func() tea.Msg { return SaveRequestMsg{Request: req} },
				tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearFlashMsg{} }),
			)

		// Сохранение как шаблон — оставляем hardcode, т.к. SaveAsTemplate нет в KeyMap
		case msg.String() == "ctrl+t":
			req := m.BuildRequest()
			req.ID = fmt.Sprintf("%d", time.Now().UnixNano())
			method := types.HTTPMethods[m.methodIdx]
			req.Name = method + " template"
			req.IsTemplate = true
			req.CreatedAt = time.Now()
			req.UpdatedAt = time.Now()
			m.flashMsg = "✓ template saved"
			return m, tea.Batch(
				func() tea.Msg { return SaveAsTemplateMsg{Request: req} },
				tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearFlashMsg{} }),
			)

		case key.Matches(msg, m.keys.FocusURL):
			m.urlInput.Blur()
			m.bodyInput.Blur()
			m.tokenInput.Blur()
			m.focusField = FieldURL
			m.urlInput.Focus()
			return m, nil

		case key.Matches(msg, m.keys.Up):
			switch m.focusField {
			case FieldMethod:
				return m, nil
			case FieldURL:
				m.focusField = FieldMethod
				return m, nil
			case FieldTabBar:
				m.focusField = FieldURL
				m.urlInput.Focus()
				return m, nil
			case FieldTabContent:
				m.focusField = FieldTabBar
				switch m.activeTab {
				case TabBody:
					if bodyModes[m.bodyModeIdx] == types.BodyModeJSON ||
						bodyModes[m.bodyModeIdx] == types.BodyModeRawText {
						m.bodyInput.Blur()
					}
				case TabAuth:
					if m.authTypeIdx == 1 {
						m.tokenInput.Blur()
					}
				}
				return m, nil
			}

		case key.Matches(msg, m.keys.Down):
			switch m.focusField {
			case FieldMethod:
				m.focusField = FieldURL
				m.urlInput.Focus()
				return m, nil
			case FieldURL:
				m.urlInput.Blur()
				m.focusField = FieldTabBar
				return m, nil
			case FieldTabBar:
				m.focusField = FieldTabContent
				m = m.focusTabContent()
				return m, nil
			case FieldTabContent:
				return m, nil
			}

		case key.Matches(msg, m.keys.Left):
			if m.focusField == FieldMethod {
				m.methodIdx = (m.methodIdx - 1 + len(types.HTTPMethods)) % len(types.HTTPMethods)
				m.dirty = true
				return m, nil
			}
			if m.focusField == FieldTabBar {
				m.activeTab = EditorTab((int(m.activeTab) - 1 + len(tabNames)) % len(tabNames))
				return m, nil
			}
			if m.focusField == FieldTabContent && m.activeTab == TabBody {
				if m.bodyModeIdx > 0 {
					m.bodyModeIdx--
					m.dirty = true
					m = m.focusTabContent()
				}
				return m, nil
			}

		case key.Matches(msg, m.keys.Right):
			if m.focusField == FieldMethod {
				m.methodIdx = (m.methodIdx + 1) % len(types.HTTPMethods)
				m.dirty = true
				return m, nil
			}
			if m.focusField == FieldTabBar {
				m.activeTab = EditorTab((int(m.activeTab) + 1) % len(tabNames))
				return m, nil
			}
			if m.focusField == FieldTabContent && m.activeTab == TabBody {
				if m.bodyModeIdx < len(bodyModes)-1 {
					m.bodyModeIdx++
					m.dirty = true
					m = m.focusTabContent()
				}
				return m, nil
			}

		default:
			// Цифры 1–7 для выбора HTTP-метода (диапазонная проверка — key.Binding не поддерживает динамические наборы)
			s := msg.String()
			if len(s) == 1 && s[0] >= '1' && s[0] <= '7' {
				idx := int(s[0] - '1')
				if idx < len(types.HTTPMethods) {
					m.methodIdx = idx
					m.dirty = true
				}
				return m, nil
			}
		}
	}

	return m.routeToActiveField(msg)
}

// routeToActiveField передаёт сообщение в текущий активный subcomponent.
func (m Model) routeToActiveField(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	switch m.focusField {
	case FieldURL:
		m.urlInput, cmd = m.urlInput.Update(msg)
		m.dirty = true

	case FieldTabContent:
		switch m.activeTab {
		case TabBody:
			if msg, ok := msg.(tea.KeyMsg); ok {
				switch msg.String() {
				case "down":
					if bodyModes[m.bodyModeIdx] != types.BodyModeNone {
						if bodyModes[m.bodyModeIdx] == types.BodyModeJSON ||
							bodyModes[m.bodyModeIdx] == types.BodyModeRawText {
							m.bodyInput.Focus()
						} else if bodyModes[m.bodyModeIdx] == types.BodyModeForm {
							// Фокус на таблицу параметров
						}
					}
					return m, nil
				}
			}
			if bodyModes[m.bodyModeIdx] == types.BodyModeJSON ||
				bodyModes[m.bodyModeIdx] == types.BodyModeRawText {
				m.bodyInput, cmd = m.bodyInput.Update(msg)
				m.dirty = true
			} else if bodyModes[m.bodyModeIdx] == types.BodyModeForm {
				m.paramTable, cmd = m.paramTable.Update(msg)
				m.dirty = true
			}

		case TabHeaders:
			m.headerTable, cmd = m.headerTable.Update(msg)
			m.dirty = true

		case TabParams:
			m.paramTable, cmd = m.paramTable.Update(msg)
			m.dirty = true

		case TabAuth:
			m = m.updateAuthTab(msg)
		}
	}
	return m, cmd
}

func (m Model) updateAuthTab(msg tea.Msg) Model {
	var cmd tea.Cmd
	if msg, ok := msg.(tea.KeyMsg); ok {
		switch {
		case key.Matches(msg, m.keys.Left) || key.Matches(msg, m.keys.Right):
			m.authTypeIdx = (m.authTypeIdx + 1) % 2
			if m.authTypeIdx == 1 {
				m.tokenInput.Focus()
			} else {
				m.tokenInput.Blur()
			}
			m.dirty = true
			return m
		case key.Matches(msg, m.keys.ToggleTokenVis):
			m.tokenVisible = !m.tokenVisible
			if m.tokenVisible {
				m.tokenInput.EchoMode = textinput.EchoNormal
			} else {
				m.tokenInput.EchoMode = textinput.EchoPassword
			}
			return m
		}
	}
	if m.authTypeIdx == 1 {
		m.tokenInput, cmd = m.tokenInput.Update(msg)
		_ = cmd
		m.dirty = true
	}
	return m
}

func (m Model) focusTabContent() Model {
	switch m.activeTab {
	case TabBody:
		if bodyModes[m.bodyModeIdx] != types.BodyModeNone {
			m.bodyInput.Focus()
		}
	case TabAuth:
		if m.authTypeIdx == 1 {
			m.tokenInput.Focus()
		}
	}
	return m
}

func (m Model) View() string {
	if m.width == 0 {
		return ""
	}

	var sb strings.Builder

	methodLine := m.renderMethodSelector()
	sb.WriteString(methodLine + "\n\n")

	urlLine := m.renderURLField()
	sb.WriteString(urlLine + "\n")

	sb.WriteString(m.renderTabBar() + "\n")

	sb.WriteString(m.renderTabContent())

	hint := ui.Theme.Muted.Render("  enter send  ctrl+s save  ctrl+t template  ctrl+u url")
	if m.flashMsg != "" {
		hint = ui.Theme.Muted.Render("  enter send  ctrl+s save  ctrl+t template  ctrl+u url  ") +
			ui.Theme.Success.Render(m.flashMsg)
	} else if m.dirty {
		hint = ui.Theme.Muted.Render("  enter send  ctrl+s save  ctrl+t template  ctrl+u url  ") +
			ui.Theme.Error.Render("● unsaved")
	}
	sb.WriteString("\n" + hint)

	return sb.String()
}

func (m Model) renderMethodSelector() string {
	var parts []string
	for i, method := range types.HTTPMethods {
		label := "[" + method + "]"
		style := ui.Theme.Muted
		if i == m.methodIdx {
			style = ui.MethodStyle(method).Bold(true)
		}
		rendered := style.Render(label)
		if i == m.methodIdx && m.focusField == FieldMethod {
			rendered = ui.Theme.Selection.Render(rendered)
		}
		parts = append(parts, rendered)
	}
	return m.fieldPrefix(m.focusField == FieldMethod) + strings.Join(parts, " ")
}

func (m Model) renderURLField() string {
	labelStyle := ui.Theme.Muted
	if m.focusField == FieldURL {
		labelStyle = ui.Theme.FocusLabel
	}
	return labelStyle.Render(m.fieldPrefix(m.focusField == FieldURL)+"URL: ") + m.urlInput.View()
}

func (m Model) renderTabBar() string {
	var parts []string
	for i, name := range tabNames {
		if EditorTab(i) == m.activeTab {
			style := ui.Theme.TabActive
			if m.focusField == FieldTabBar {
				style = style.Bold(true).Underline(true)
			}
			rendered := style.Render(name)
			if m.focusField == FieldTabBar {
				rendered = ui.Theme.Selection.Render(rendered)
			}
			parts = append(parts, rendered)
		} else {
			parts = append(parts, ui.Theme.TabInactive.Render(name))
		}
	}
	return m.fieldPrefix(m.focusField == FieldTabBar) + strings.Join(parts, "  ")
}

func (m Model) renderTabContent() string {
	switch m.activeTab {
	case TabBody:
		return m.renderBodyTab()
	case TabHeaders:
		return m.headerTable.View()
	case TabParams:
		return m.paramTable.View()
	case TabAuth:
		return m.renderAuthTab()
	}
	return ""
}

func (m Model) renderBodyTab() string {
	var modes []string
	contentFocused := m.focusField == FieldTabContent && m.activeTab == TabBody
	for i, label := range bodyModeLabels {
		if i == m.bodyModeIdx {
			rendered := ui.Theme.TabActive.Render("[" + label + "]")
			if contentFocused {
				rendered = ui.Theme.Selection.Render(rendered)
			}
			modes = append(modes, rendered)
		} else {
			modes = append(modes, ui.Theme.TabInactive.Render("["+label+"]"))
		}
	}
	modeBar := ui.Theme.Muted.Render(m.fieldPrefix(contentFocused)+"Mode: ") + strings.Join(modes, " ") + "\n"

	switch bodyModes[m.bodyModeIdx] {
	case types.BodyModeNone:
		return modeBar + ui.Theme.Muted.Render("  No body will be sent.")
	case types.BodyModeRawText, types.BodyModeJSON:
		return modeBar + m.bodyInput.View()
	case types.BodyModeForm:
		return modeBar + m.paramTable.View()
	}
	return modeBar
}

func (m Model) renderAuthTab() string {
	authTypes := []string{"None", "Bearer Token"}
	var parts []string
	contentFocused := m.focusField == FieldTabContent && m.activeTab == TabAuth
	for i, name := range authTypes {
		if i == m.authTypeIdx {
			rendered := ui.Theme.TabActive.Render("[" + name + "]")
			if contentFocused {
				rendered = ui.Theme.Selection.Render(rendered)
			}
			parts = append(parts, rendered)
		} else {
			parts = append(parts, ui.Theme.TabInactive.Render(name))
		}
	}
	header := ui.Theme.Muted.Render(m.fieldPrefix(contentFocused)+"Auth: ") + strings.Join(parts, " ") + "\n\n"

	if m.authTypeIdx == 0 {
		return header + ui.Theme.Muted.Render("  No authentication.")
	}

	showHide := ui.Theme.Muted.Render("[ctrl+h toggle]")
	return header +
		"  Token: " + m.tokenInput.View() + "  " + showHide
}

// SetSize устанавливает размеры компонента.
func (m Model) fieldPrefix(active bool) string {
	if active {
		return ui.Theme.FocusLabel.Render("> ")
	}
	return "  "
}

func (m Model) SetSize(w, h int) (Model, tea.Cmd) {
	m.width = w
	m.height = h
	m.applySize(w, h)
	return m, nil
}

// applySize — общая логика расчёта размеров, чтобы использовать и из SetSize, и из Clear.
func (m *Model) applySize(w, h int) {
	m.urlInput.Width = max(w-10, 1)

	// Примерный подсчёт строк:
	// 1: метод
	// 1: пустая строка
	// 1: URL
	// 1: таб-бар
	// 1: "Mode: ..." / заголовок таба
	// 1: подсказка (hint)
	const reservedLines = 7
	bodyHeight := h - reservedLines
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	m.bodyInput.SetWidth(max(w-4, 1))
	m.bodyInput.SetHeight(bodyHeight)

	m.headerTable = m.headerTable.SetWidth(max(w-4, 1))
	m.paramTable = m.paramTable.SetWidth(max(w-4, 1))
	m.tokenInput.Width = max(w-20, 1)
}

func (m Model) Width() int  { return m.width }
func (m Model) Height() int { return m.height }

// IsTextInputActive возвращает true, если сейчас активно текстовое поле ввода
// и глобальные хоткеи не должны перехватывать символы.
func (m Model) IsTextInputActive() bool {
	switch m.focusField {
	case FieldURL:
		return true
	case FieldTabContent:
		switch m.activeTab {
		case TabBody:
			bm := bodyModes[m.bodyModeIdx]
			return bm == types.BodyModeJSON || bm == types.BodyModeRawText
		case TabAuth:
			return m.authTypeIdx == 1
		}
	}
	return false
}
