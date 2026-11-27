package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/joho/godotenv"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.uber.org/zap"
)

type stdio struct{}

func (stdio) Read(p []byte) (n int, err error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (n int, err error) { return os.Stdout.Write(p) }
func (stdio) Close() error                      { return nil }

type server struct {
	NoopServer
	client    protocol.Client
	mu        sync.RWMutex
	documents map[string]string
}

type MistralFIMRequest struct {
	Model       string  `json:"model"`
	Prompt      string  `json:"prompt"`
	Suffix      string  `json:"suffix,omitempty"`
	Seed        int     `json:"random_seed"`
	Temperature float64 `json:"temperature"`
}

type MistralFIMResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (s *server) mistralFIM(prompt, suffix string, seed int) (string, error) {
	apiKey := os.Getenv("MISTRAL_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("MISTRAL_API_KEY not set")
	}

	reqBody := MistralFIMRequest{
		Model:       "codestral-latest",
		Prompt:      prompt,
		Suffix:      suffix,
		Seed:        seed,
		Temperature: 0.7,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", "https://codestral.mistral.ai/v1/fim/completions", bytes.NewBuffer(data))
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Mistral API error (%d): %s", resp.StatusCode, string(body))
	}

	var fimResp MistralFIMResponse
	if err := json.NewDecoder(resp.Body).Decode(&fimResp); err != nil {
		return "", err
	}

	if len(fimResp.Choices) > 0 {
		return fimResp.Choices[0].Message.Content, nil
	}

	return "", fmt.Errorf("no completion returned")
}

func (s *server) Initialize(ctx context.Context, params *protocol.InitializeParams) (*protocol.InitializeResult, error) {
	return &protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			TextDocumentSync: protocol.TextDocumentSyncOptions{
				OpenClose: true,
				Change:    protocol.TextDocumentSyncKindFull,
			},
			CompletionProvider: &protocol.CompletionOptions{
				TriggerCharacters: []string{"."},
			},
			HoverProvider:      true,
			CodeActionProvider: true,
			ExecuteCommandProvider: &protocol.ExecuteCommandOptions{
				Commands: []string{"refactor.uppercase"},
			},
		},
		ServerInfo: &protocol.ServerInfo{
			Name:    "example-lsp",
			Version: "0.1.0",
		},
	}, nil
}

func (s *server) Initialized(ctx context.Context, params *protocol.InitializedParams) error {
	log.Println("Server initialized")
	return nil
}

func (s *server) Shutdown(ctx context.Context) error {
	log.Println("Server shutting down")
	return nil
}

func (s *server) Exit(ctx context.Context) error {
	os.Exit(0)
	return nil
}

func (s *server) DidOpen(ctx context.Context, params *protocol.DidOpenTextDocumentParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.documents[string(params.TextDocument.URI)] = params.TextDocument.Text
	return nil
}

func (s *server) DidChange(ctx context.Context, params *protocol.DidChangeTextDocumentParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(params.ContentChanges) > 0 {
		// We use Full sync, so the last change is the full text
		s.documents[string(params.TextDocument.URI)] = params.ContentChanges[len(params.ContentChanges)-1].Text
	}
	return nil
}

func (s *server) DidClose(ctx context.Context, params *protocol.DidCloseTextDocumentParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.documents, string(params.TextDocument.URI))
	return nil
}

func (s *server) Hover(ctx context.Context, params *protocol.HoverParams) (*protocol.Hover, error) {
	return nil, nil
}

func (s *server) CodeAction(ctx context.Context, params *protocol.CodeActionParams) ([]protocol.CodeAction, error) {
	s.mu.RLock()
	content, ok := s.documents[string(params.TextDocument.URI)]
	s.mu.RUnlock()

	if !ok {
		return nil, nil
	}

	// Example: Code action to uppercase the selected text
	lines := strings.Split(content, "\n")
	start := params.Range.Start
	end := params.Range.End

	if start.Line == end.Line && start.Character == end.Character {
		// No selection, maybe offer it for the word under cursor?
		// For simplicity, only offer if there is a selection
		return nil, nil
	}

	var selectedText string
	if start.Line == end.Line {
		line := lines[start.Line]
		if int(start.Character) < len(line) && int(end.Character) <= len(line) {
			selectedText = line[start.Character:end.Character]
		}
	}

	if selectedText == "" {
		return nil, nil
	}

	return []protocol.CodeAction{
		{
			Title: "Refactor: Upper Case",
			Kind:  protocol.QuickFix,
			// Command: &protocol.Command{
			// 	Title:   "Upper Case Selection",
			// 	Command: "refactor.uppercase",
			// 	Arguments: []interface{}{
			// 		params.TextDocument.URI,
			// 		params.Range,
			// 		selectedText,
			// 	},
			// },
			Edit: &protocol.WorkspaceEdit{
				Changes: map[protocol.DocumentURI][]protocol.TextEdit{
					params.TextDocument.URI: {
						{
							Range:   params.Range,
							NewText: strings.ToUpper(selectedText),
						},
					},
				},
			},
		},
	}, nil
}

func (s *server) ExecuteCommand(ctx context.Context, params *protocol.ExecuteCommandParams) (interface{}, error) {
	if params.Command != "refactor.uppercase" {
		return nil, nil
	}

	if len(params.Arguments) < 3 {
		return nil, fmt.Errorf("missing arguments for uppercase command")
	}

	uri, ok := params.Arguments[0].(string)
	if !ok {
		return nil, fmt.Errorf("invalid URI argument: %T", params.Arguments[0])
	}

	rangeData, _ := json.Marshal(params.Arguments[1])
	var rng protocol.Range
	if err := json.Unmarshal(rangeData, &rng); err != nil {
		return nil, fmt.Errorf("failed to decode range: %v", err)
	}

	// selectedText, ok := params.Arguments[2].(string)
	// if !ok {
	// 	return nil, fmt.Errorf("invalid selectedText argument: %T", params.Arguments[2])
	// }

	// 1. Send initial temporary emoji replacement
	l, m := s.client.ApplyEdit(ctx, &protocol.ApplyWorkspaceEditParams{
		Label: "Calculating Uppercase...",
		Edit: protocol.WorkspaceEdit{
			Changes: map[protocol.DocumentURI][]protocol.TextEdit{
				protocol.DocumentURI(uri): {
					{
						Range:   rng,
						NewText: "⏳",
					},
				},
			},
		},
	})
	log.Println(l, m)
	_, _ = s.client.ApplyEdit(ctx, &protocol.ApplyWorkspaceEditParams{
		Label: "Calculating Uppercase...",
		Edit: protocol.WorkspaceEdit{
			Changes: map[protocol.DocumentURI][]protocol.TextEdit{
				protocol.DocumentURI(uri): {
					{
						Range:   rng,
						NewText: "X",
					},
				},
			},
		},
	})
	return nil, nil

	// 2. Wait
	time.Sleep(1 * time.Second)

	// 3. Apply final uppercase text (replacing the "⏳" emoji)
	// After the first edit, the content at rng.Start is now "⏳"
	// and it's 1 char wide (in many editors).
	emojiRng := rng
	emojiRng.End = rng.Start
	emojiRng.End.Character += 1

	_, err := s.client.ApplyEdit(ctx, &protocol.ApplyWorkspaceEditParams{
		Label: "Apply Uppercase",
		Edit: protocol.WorkspaceEdit{
			Changes: map[protocol.DocumentURI][]protocol.TextEdit{
				protocol.DocumentURI(uri): {
					{
						Range:   emojiRng,
						NewText: "test",
					},
				},
			},
		},
	})

	return nil, err
}

func (s *server) Completion(ctx context.Context, params *protocol.CompletionParams) (*protocol.CompletionList, error) {
	s.mu.RLock()
	content, ok := s.documents[string(params.TextDocument.URI)]
	s.mu.RUnlock()

	var prompt, suffix string
	if ok {
		lines := strings.Split(content, "\n")
		lineIdx := int(params.Position.Line)
		charIdx := int(params.Position.Character)

		if lineIdx < len(lines) {
			var beforeLines, afterLines []string
			beforeLines = lines[:lineIdx]

			currentLine := lines[lineIdx]
			if charIdx > len(currentLine) {
				charIdx = len(currentLine)
			}

			prompt = strings.Join(beforeLines, "\n")
			if len(beforeLines) > 0 {
				prompt += "\n"
			}
			prompt += currentLine[:charIdx]

			suffix = currentLine[charIdx:]
			afterLines = lines[lineIdx+1:]
			if len(afterLines) > 0 {
				suffix += "\n" + strings.Join(afterLines, "\n")
			}
		}
	}

	items := []protocol.CompletionItem{}

	if prompt != "" {
		var wg sync.WaitGroup
		var mu sync.Mutex
		wg.Add(1)

		uniqueCompletions := make(map[string]int) // text -> seed

		for i := 0; i < 1; i++ {
			go func(seed int) {
				defer wg.Done()
				res, err := s.mistralFIM(prompt, suffix, seed)
				if err == nil && res != "" {
					mu.Lock()
					if _, exists := uniqueCompletions[res]; !exists {
						uniqueCompletions[res] = seed
					}
					mu.Unlock()
				} else if err != nil {
					log.Printf("Mistral FIM failed: %v", err)
				}
			}(i * 1337)
		}
		wg.Wait()

		// Add unique results to items
		idx := 0
		for res, seed := range uniqueCompletions {
			label := res
			if nlIdx := strings.Index(label, "\n"); nlIdx != -1 {
				label = label[:nlIdx] + "..."
			}
			if len(label) > 60 {
				label = label[:57] + "..."
			}

			items = append(items, protocol.CompletionItem{
				Label:      label,
				Kind:       protocol.CompletionItemKindText,
				Detail:     fmt.Sprintf("Mistral FIM (Seed: %d)", seed),
				Preselect:  idx == 0,
				FilterText: "",
				TextEdit: &protocol.TextEdit{
					Range: protocol.Range{
						Start: params.Position,
						End:   params.Position,
					},
					NewText: res,
				},
				SortText: fmt.Sprintf(" %d", idx),
			})
			idx++
		}
	}

	return &protocol.CompletionList{
		IsIncomplete: false,
		Items:        items,
	}, nil
}

func main() {
	_ = godotenv.Load()
	log.Println("Starting LSP server...")

	srv := &server{
		documents: make(map[string]string),
	}
	logger := zap.NewNop()

	stream := jsonrpc2.NewStream(stdio{})
	conn := jsonrpc2.NewConn(stream)

	srv.client = protocol.ClientDispatcher(conn, logger)

	handler := protocol.ServerHandler(srv, nil)
	conn.Go(context.Background(), handler)

	<-conn.Done()

	if err := conn.Err(); err != nil {
		log.Fatal(err)
	}
}
