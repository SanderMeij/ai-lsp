package main

import (
	"context"
	"log"
	"os"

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
	client protocol.Client
}

func (s *server) Initialize(ctx context.Context, params *protocol.InitializeParams) (*protocol.InitializeResult, error) {
	return &protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			TextDocumentSync: protocol.TextDocumentSyncOptions{
				OpenClose: true,
				Change:    protocol.TextDocumentSyncKindFull,
			},
			CompletionProvider: &protocol.CompletionOptions{
			},
			HoverProvider: true,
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

func (s *server) Hover(ctx context.Context, params *protocol.HoverParams) (*protocol.Hover, error) {
	return &protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.Markdown,
			Value: "Example hover information",
		},
	}, nil
}

func (s *server) Completion(ctx context.Context, params *protocol.CompletionParams) (*protocol.CompletionList, error) {
	return &protocol.CompletionList{
		IsIncomplete: false,
		Items: []protocol.CompletionItem{
			{
				Label:  "exampleFunction",
				Kind:   protocol.CompletionItemKindFunction,
				Detail: "Example function",
			},
			{
				Label:  "testCompletion",
				Kind:   protocol.CompletionItemKindText,
				Detail: "This is a test completion",
			},
		},
	}, nil
}

func main() {
	log.Println("Starting LSP server...")

	srv := &server{}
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
