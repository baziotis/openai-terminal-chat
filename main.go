package main

// A simple program demonstrating the textarea component from the Bubbles
// component library.

import (
	//"bytes"
	"context"
	"strings"
	"time"

	//"encoding/base64"
	//"encoding/json"
	"fmt"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"

	//"io"
	//"mime/multipart"
	//"net/http"
	//"net/textproto"
	"os"

	"github.com/openai/openai-go/v3"

	"github.com/adrg/xdg"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

//func doRequest() {
//	// Read local image file that we want to edit
//	imgFile, err := os.Open("norway.png")
//	if err != nil {
//		panic(err)
//	}
//	defer imgFile.Close()
//
//	// Build multipart form-data body for the Images API edits endpoint
//	var body bytes.Buffer
//	writer := multipart.NewWriter(&body)
//
//	// Image file field - explicitly set Content-Type so the API sees image/png
//	h := make(textproto.MIMEHeader)
//	h.Set("Content-Disposition", "form-data; name=\"image\"; filename=\"alex_delis.png\"")
//	h.Set("Content-Type", "image/png")
//	imgPart, err := writer.CreatePart(h)
//	if err != nil {
//		panic(err)
//	}
//	if _, err := io.Copy(imgPart, imgFile); err != nil {
//		panic(err)
//	}
//
//	// Optional mask file to define editable regions
//	maskFile, err := os.Open("norway_mask.png")
//	if err == nil {
//		defer maskFile.Close()
//
//		mh := make(textproto.MIMEHeader)
//		mh.Set("Content-Disposition", "form-data; name=\"mask\"; filename=\"alex_delis_mask.png\"")
//		mh.Set("Content-Type", "image/png")
//		maskPart, err := writer.CreatePart(mh)
//		if err != nil {
//			panic(err)
//		}
//		if _, err := io.Copy(maskPart, maskFile); err != nil {
//			panic(err)
//		}
//	}
//
//	// Required fields for the edit
//	if err := writer.WriteField("model", "dall-e-2"); err != nil {
//		panic(err)
//	}
//	if err := writer.WriteField("prompt", "Replace the entire background with solid bright green."); err != nil {
//		panic(err)
//	}
//	// Ask for base64 so we can decode into a PNG file
//	if err := writer.WriteField("response_format", "b64_json"); err != nil {
//		panic(err)
//	}
//
//	if err := writer.Close(); err != nil {
//		panic(err)
//	}
//
//	// Create HTTP request to the Images API edits endpoint
//	req, err := http.NewRequest("POST", "https://api.openai.com/v1/images/edits", &body)
//	if err != nil {
//		panic(err)
//	}
//	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPENAI_API_KEY"))
//	req.Header.Set("Content-Type", writer.FormDataContentType())
//
//	resp, err := http.DefaultClient.Do(req)
//	if err != nil {
//		panic(err)
//	}
//	defer resp.Body.Close()
//
//	if resp.StatusCode != http.StatusOK {
//		b, _ := io.ReadAll(resp.Body)
//		panic(fmt.Sprintf("images/edits failed: %s\n%s", resp.Status, string(b)))
//	}
//
//	// Minimal struct to capture the base64 image data
//	var result struct {
//		Data []struct {
//			B64JSON string `json:"b64_json"`
//		} `json:"data"`
//	}
//
//	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
//		panic(err)
//	}
//
//	if len(result.Data) == 0 || result.Data[0].B64JSON == "" {
//		panic("no image data in response")
//	}
//
//	// Decode and write the edited image to disk
//	edited, err := base64.StdEncoding.DecodeString(result.Data[0].B64JSON)
//	if err != nil {
//		panic(err)
//	}
//
//	outPath := "alex_delis_glasses.png"
//	if err := os.WriteFile(outPath, edited, 0644); err != nil {
//		panic(err)
//	}
//
//	fmt.Println("Wrote edited image to", outPath)
//}

const (
	InputFocused = iota
	ChatFocused
	FilepickerFocused
)

var (
	borderStyle        = lipgloss.NewStyle().Border(lipgloss.ThickBorder())
	focusedBorderStyle = borderStyle.BorderForeground(lipgloss.Color("10"))
)

type keyMap struct {
	send, quit, openFile, goBack, moveFocus key.Binding
}

var keymap = keyMap{
	send: key.NewBinding(
		key.WithKeys("ctrl+s"),
		key.WithHelp("ctrl+s", "Send the message to the assistant")),
	quit: key.NewBinding(
		key.WithKeys("ctrl+c"),
		key.WithHelp("ctrl+c", "Quit")),
	openFile: key.NewBinding(
		key.WithKeys("ctrl+o"),
		key.WithHelp("ctrl+o", "Toggle file explorer for uploading images")),
	goBack: key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("esc", "Go back to the chat window")),
	moveFocus: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "move focus to the next window")),
}

type ChatContext struct {
	client      openai.Client
	clientCtx   context.Context
	openaiChat  openai.ChatCompletionNewParams
	rawMessages []string
	chatView    viewport.Model
	inputView   textarea.Model
}

func newTextarea() textarea.Model {
	t := textarea.New()
	t.Prompt = ""
	t.Placeholder = ""
	t.ShowLineNumbers = true
	t.FocusedStyle.Base = focusedBorderStyle
	t.BlurredStyle.Base = borderStyle
	t.Focus()
	t.SetHeight(5)
	return t
}

func NewChatContext() ChatContext {
	chatView := viewport.New(80, 10)
	chatView.Style = borderStyle

	return ChatContext{
		openaiChat: openai.ChatCompletionNewParams{
			Messages: []openai.ChatCompletionMessageParamUnion{},
			Model:    openai.ChatModelGPT4o,
		},
		client:    openai.NewClient(),
		clientCtx: context.TODO(),
		inputView: newTextarea(),
		chatView:  chatView,
	}
}

func (c *ChatContext) ChatContent() string {
	sb := strings.Builder{}
	for i := 0; i < len(c.rawMessages); i++ {
		tag := "****** User ******\n"
		if i%2 == 1 {
			tag = "****** Assistant ******\n"
		}
		sb.WriteString(tag)
		sb.WriteString(c.rawMessages[i])
		sb.WriteString("\n")
	}

	return sb.String()
}

func (c *ChatContext) Save() error {
	timestamp := time.Now().Format(time.RFC3339)
	agentTranscriptFile, err := xdg.DataFile(fmt.Sprintf("otc/transcript-%s.json", timestamp))
	if err != nil {
		return err
	}

	agentTranscript, err := c.openaiChat.MarshalJSON()
	if err != nil {
		return err
	}

	err = os.WriteFile(agentTranscriptFile, agentTranscript, 0644)
	if err != nil {
		return err
	}

	humanTranscriptFile, err := xdg.DataFile(fmt.Sprintf("otc/transcript-%s.txt", timestamp))
	if err != nil {
		return err
	}

	humanTranscript := c.ChatContent()
	err = os.WriteFile(humanTranscriptFile, []byte(humanTranscript), 0644)
	if err != nil {
		return err
	}

	return nil
}

func (c *ChatContext) SetChatContent() {
	c.chatView.SetContent(lipgloss.NewStyle().Width(c.chatView.Width).Render(c.ChatContent()))
}

func (c *ChatContext) Update(msg tea.Msg, focusedView int) (tea.Cmd, error) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keymap.send):
			// Append current user prompt and get response
			currentMessage := c.inputView.Value()
			c.openaiChat.Messages = append(c.openaiChat.Messages, openai.UserMessage(currentMessage))
			completion, err := c.client.Chat.Completions.New(c.clientCtx, c.openaiChat)
			if err != nil {
				return nil, err
			}

			c.rawMessages = append(c.rawMessages, currentMessage)
			resp := completion.Choices[0].Message
			c.openaiChat.Messages = append(c.openaiChat.Messages, resp.ToParam())
			c.rawMessages = append(c.rawMessages, resp.Content)

			c.SetChatContent()
			c.chatView.SetContent(lipgloss.NewStyle().Width(c.chatView.Width).Render(c.ChatContent()))
			c.chatView.GotoBottom()
			c.inputView.Reset()
		}
	}

	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch focusedView {
	case InputFocused:
		c.inputView, cmd = c.inputView.Update(msg)
		cmds = append(cmds, cmd)
	case ChatFocused:
		c.chatView, cmd = c.chatView.Update(msg)
		cmds = append(cmds, cmd)
	default:
		panic("focusedView should only be related to chat components")
	}

	return tea.Batch(cmds...), nil
}

func (c *ChatContext) View() string {
	return lipgloss.JoinVertical(lipgloss.Top, c.chatView.View(), c.inputView.View())
}

type FilePickContext struct {
	filepicker   filepicker.Model
	selectedFile string
	active       bool
	initialized  bool
}

func NewFilePickContext() FilePickContext {
	fp := filepicker.New()
	fp.CurrentDirectory, _ = os.UserHomeDir()

	return FilePickContext{
		filepicker: fp,
	}
}

func (f *FilePickContext) Init() tea.Cmd {
	f.initialized = true
	return f.filepicker.Init()
}

func (f *FilePickContext) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.filepicker, cmd = f.filepicker.Update(msg)

	if didSelect, path := f.filepicker.DidSelectFile(msg); didSelect {
		f.selectedFile = path
	}

	return cmd
}

func (f *FilePickContext) View() string {
	return f.filepicker.View()
}

type uiModel struct {
	chatContext         ChatContext
	filePickerContext   FilePickContext
	focusedView         int
	previewsFocusedView int // For when we toggle the filepicker
	help                help.Model
	err                 error
}

func initialModel() uiModel {
	return uiModel{
		chatContext:         NewChatContext(),
		filePickerContext:   NewFilePickContext(),
		focusedView:         InputFocused,
		previewsFocusedView: InputFocused,
		help:                help.New(),
		err:                 nil,
	}
}

func (m uiModel) Init() tea.Cmd {
	return textarea.Blink
}

func (m *uiModel) RecalculateLayout(width, height int) {
	// Height and width calculations
	var inputViewStyle lipgloss.Style
	if m.chatContext.inputView.Focused() {
		inputViewStyle = m.chatContext.inputView.FocusedStyle.Base
	} else {
		inputViewStyle = m.chatContext.inputView.BlurredStyle.Base
	}

	inputViewHeight := m.chatContext.inputView.Height() + inputViewStyle.GetBorderTopSize() + inputViewStyle.GetBorderBottomSize()
	topViewHeight := height - inputViewHeight - 1 // -1 for the help view

	m.chatContext.chatView.Height = topViewHeight
	// File picker sets the height - 1 internally when handling the resize event.
	// However, we are manually handling those so we pass -1 here
	// We also pass - 2 for the borders we manually draw for the filepicker
	// since filepicker doesn't support border styling on its own
	m.filePickerContext.filepicker.SetHeight(topViewHeight - 3)

	// We have the input take the full width always
	m.chatContext.inputView.SetWidth(width)

	// If we are displaying the file picker, we need to adjust the viewport width
	if m.focusedView == FilepickerFocused {
		m.chatContext.chatView.Width = width * 2 / 3
	} else {
		m.chatContext.chatView.Width = width
	}

	// State update after setting width and height
	m.chatContext.chatView.GotoBottom()
	if len(m.chatContext.rawMessages) > 0 {
		m.chatContext.SetChatContent()
	}
}

func (m *uiModel) Focus(view int) {
	switch view {
	case InputFocused:
		m.chatContext.inputView.Focus()
		m.chatContext.chatView.Style = borderStyle
	case ChatFocused:
		m.chatContext.chatView.Style = focusedBorderStyle
		m.chatContext.inputView.Blur()
	case FilepickerFocused:
		m.chatContext.inputView.Blur()
		m.chatContext.chatView.Style = borderStyle
	}

	m.previewsFocusedView = m.focusedView
	m.focusedView = view
}

func (m *uiModel) NextFocusView() int {
	var nextView int

	switch m.focusedView {
	case InputFocused:
		if m.filePickerContext.active {
			nextView = FilepickerFocused
		} else {
			nextView = ChatFocused
		}
	case ChatFocused:
		nextView = InputFocused
	case FilepickerFocused:
		if m.filePickerContext.active {
			nextView = ChatFocused
		} else {
			nextView = m.previewsFocusedView
		}
	}

	return nextView
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd

	requireLayoutRecalculation := false

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.RecalculateLayout(msg.Width, msg.Height)
		return m, nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keymap.quit):
			_ = m.chatContext.Save()
			return m, tea.Quit
		case key.Matches(msg, keymap.openFile):
			if !m.filePickerContext.initialized {
				cmd = m.filePickerContext.Init()
				cmds = append(cmds, cmd)
			}

			m.filePickerContext.active = !m.filePickerContext.active

			if m.filePickerContext.active {
				m.Focus(FilepickerFocused)
			} else {
				if m.focusedView == FilepickerFocused {
					nextView := m.NextFocusView()
					m.Focus(nextView)
				}
			}

			// We do that to force a layout recalculation so that
			// file explorer is displayed correctly
			requireLayoutRecalculation = true
		case key.Matches(msg, keymap.moveFocus):
			nextView := m.NextFocusView()
			m.Focus(nextView)
		case key.Matches(msg, keymap.goBack):
			m.err = nil
		}
	case error:
		m.err = msg
		return m, nil
	}

	switch m.focusedView {
	case FilepickerFocused:
		cmd = m.filePickerContext.Update(msg)
		cmds = append(cmds, cmd)
	case InputFocused:
		fallthrough
	case ChatFocused:
		cmd, err := m.chatContext.Update(msg, m.focusedView)
		if err != nil {
			m.err = err
			return m, nil
		}

		cmds = append(cmds, cmd)
	}

	// We need to push that last so that all of our components
	// have been updated before we calculate the layout
	if requireLayoutRecalculation {
		cmds = append(cmds, tea.WindowSize())
	}

	return m, tea.Sequence(cmds...)
}

func (m uiModel) View() string {
	var views []string

	if m.err != nil {
		errMsg := fmt.Sprintf("Error: %s", m.err)
		// It doesn't matter where we take our width from, but input is always full width, so it is the _safest_ choice
		errStyle := borderStyle.BorderForeground(lipgloss.Color("196")).Width(m.chatContext.inputView.Width())
		views = append(views, errStyle.Render(errMsg))
	} else if m.filePickerContext.active {
		filepickerWidth := m.chatContext.inputView.Width()/3 + 1

		var filepickerBorderStyle lipgloss.Style
		if m.focusedView == FilepickerFocused {
			filepickerBorderStyle = focusedBorderStyle
		} else {
			filepickerBorderStyle = borderStyle
		}

		filePickerView := filepickerBorderStyle.Width(filepickerWidth).Render(m.filePickerContext.View())
		topView := lipgloss.JoinHorizontal(lipgloss.Top, m.chatContext.chatView.View(), filePickerView)
		views = append(views, topView)
		views = append(views, m.chatContext.inputView.View())
	} else {
		views = append(views, m.chatContext.View())
	}

	var helpView string
	if m.err != nil {
		helpView = m.help.ShortHelpView([]key.Binding{keymap.quit, keymap.goBack})
	} else {
		helpView = m.help.ShortHelpView([]key.Binding{
			keymap.send,
			keymap.quit,
			keymap.openFile,
			keymap.moveFocus,
		})
	}

	views = append(views, helpView)

	return lipgloss.JoinVertical(lipgloss.Top, views...)
}

func main() {
	if _, err := tea.NewProgram(initialModel(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Println("Error while running program:", err)
		os.Exit(1)
	}
}
