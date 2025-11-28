package main

// A simple program demonstrating the textarea component from the Bubbles
// component library.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"

	"github.com/openai/openai-go/v3"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func doRequest() {
	// Read local image file that we want to edit
	imgFile, err := os.Open("norway.png")
	if err != nil {
		panic(err)
	}
	defer imgFile.Close()

	// Build multipart form-data body for the Images API edits endpoint
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	// Image file field - explicitly set Content-Type so the API sees image/png
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", "form-data; name=\"image\"; filename=\"alex_delis.png\"")
	h.Set("Content-Type", "image/png")
	imgPart, err := writer.CreatePart(h)
	if err != nil {
		panic(err)
	}
	if _, err := io.Copy(imgPart, imgFile); err != nil {
		panic(err)
	}

	// Optional mask file to define editable regions
	maskFile, err := os.Open("norway_mask.png")
	if err == nil {
		defer maskFile.Close()

		mh := make(textproto.MIMEHeader)
		mh.Set("Content-Disposition", "form-data; name=\"mask\"; filename=\"alex_delis_mask.png\"")
		mh.Set("Content-Type", "image/png")
		maskPart, err := writer.CreatePart(mh)
		if err != nil {
			panic(err)
		}
		if _, err := io.Copy(maskPart, maskFile); err != nil {
			panic(err)
		}
	}

	// Required fields for the edit
	if err := writer.WriteField("model", "dall-e-2"); err != nil {
		panic(err)
	}
	if err := writer.WriteField("prompt", "Replace the entire background with solid bright green."); err != nil {
		panic(err)
	}
	// Ask for base64 so we can decode into a PNG file
	if err := writer.WriteField("response_format", "b64_json"); err != nil {
		panic(err)
	}

	if err := writer.Close(); err != nil {
		panic(err)
	}

	// Create HTTP request to the Images API edits endpoint
	req, err := http.NewRequest("POST", "https://api.openai.com/v1/images/edits", &body)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPENAI_API_KEY"))
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		panic(fmt.Sprintf("images/edits failed: %s\n%s", resp.Status, string(b)))
	}

	// Minimal struct to capture the base64 image data
	var result struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		panic(err)
	}

	if len(result.Data) == 0 || result.Data[0].B64JSON == "" {
		panic("no image data in response")
	}

	// Decode and write the edited image to disk
	edited, err := base64.StdEncoding.DecodeString(result.Data[0].B64JSON)
	if err != nil {
		panic(err)
	}

	outPath := "alex_delis_glasses.png"
	if err := os.WriteFile(outPath, edited, 0644); err != nil {
		panic(err)
	}

	fmt.Println("Wrote edited image to", outPath)
}

func main() {
	doRequest()
	// p := tea.NewProgram(initialModel())
	// p.Run()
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
