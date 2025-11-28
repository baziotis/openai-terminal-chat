package main

// A simple program demonstrating the textarea component from the Bubbles
// component library.

import (
	"fmt"

	"context"
	"github.com/openai/openai-go/v3"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func main() {
	p := tea.NewProgram(initialModel())
	p.Run()
}

type errMsg error

type model struct {
	textarea    textarea.Model
	openai_chat openai.ChatCompletionNewParams
	rawMessages []string
	client      openai.Client
	viewport    viewport.Model
	err         error
}

func initialModel() model {
	ti := textarea.New()
	ti.Focus()

	ti.SetWidth(80)
	ti.SetHeight(3)

	vp := viewport.New(80, 10)

	no_msgs := []openai.ChatCompletionMessageParamUnion{}

	params := openai.ChatCompletionNewParams{
		Messages: no_msgs,
		Seed:     openai.Int(1),
		Model:    openai.ChatModelGPT4o,
	}

	client := openai.NewClient()

	return model{
		textarea:    ti,
		client:      client,
		openai_chat: params,
		viewport:    vp,
		err:         nil,
	}
}

func (m model) Init() tea.Cmd {
	return textarea.Blink
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyCtrlS:
			// Append current user prompt and get response
			m.openai_chat.Messages = append(m.openai_chat.Messages, openai.UserMessage(m.textarea.Value()))
			m.rawMessages = append(m.rawMessages, m.textarea.Value())
			completion, err := m.client.Chat.Completions.New(context.TODO(), m.openai_chat)
			if err != nil {
				panic(err.Error())
			}

			resp := completion.Choices[0].Message
			m.openai_chat.Messages = append(m.openai_chat.Messages, resp.ToParam())
			m.rawMessages = append(m.rawMessages, resp.Content)

			// Construct chat history

			content := ""
			for i := 0; i < len(m.rawMessages); i++ {
				tag := "****** User ******\n"
				if i%2 == 1 {
					tag = "****** Assistant ******\n"
				}
				content = content + tag + m.rawMessages[i] + "\n"
			}
			m.viewport.SetContent(lipgloss.NewStyle().Width(m.viewport.Width).Render(content))
			m.textarea.Reset()
			m.viewport.GotoBottom()
		case tea.KeyUp:
			m.viewport.LineUp(1)
		case tea.KeyDown:
			m.viewport.LineDown(1)
		default:
			if !m.textarea.Focused() {
				cmd = m.textarea.Focus()
				cmds = append(cmds, cmd)
			}
		}

	// We handle errors just like any other message
	case errMsg:
		m.err = msg
		return m, nil
	}

	m.textarea, cmd = m.textarea.Update(msg)
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

func (m model) View() string {
	return fmt.Sprintf(
		"%s%s%s",
		m.viewport.View(),
		"\n\n",
		m.textarea.View(),
	)
}
