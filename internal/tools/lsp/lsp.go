package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Client struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	in       *bufio.Writer
	out      *bufio.Scanner
	pending  map[int]chan json.RawMessage
	msgID    int
	rootURI  string
	capabilities map[string]interface{}
}

func NewClient(workDir string) *Client {
	return &Client{
		pending:  make(map[int]chan json.RawMessage),
		rootURI:  "file://" + filepath.ToSlash(workDir),
		capabilities: make(map[string]interface{}),
	}
}

func (c *Client) Start() error {
	lang := c.detectLanguage()
	cmd, err := c.findServer(lang)
	if err != nil {
		return fmt.Errorf("no LSP server found for %s: %w", lang, err)
	}
	c.cmd = exec.Command(cmd[0], cmd[1:]...)
	c.cmd.Dir = c.rootURI
	inPipe, _ := c.cmd.StdinPipe()
	outPipe, _ := c.cmd.StdoutPipe()
	c.in = bufio.NewWriter(inPipe)
	c.out = bufio.NewScanner(outPipe)
	if err := c.cmd.Start(); err != nil {
		return fmt.Errorf("start LSP server: %w", err)
	}
	go c.readLoop()
	c.initialize()
	return nil
}

func (c *Client) detectLanguage() string {
	if _, err := os.Stat(filepath.Join(c.rootURI, "go.mod")); err == nil {
		return "go"
	}
	if _, err := os.Stat(filepath.Join(c.rootURI, "package.json")); err == nil {
		return "typescript"
	}
	if _, err := os.Stat(filepath.Join(c.rootURI, "Cargo.toml")); err == nil {
		return "rust"
	}
	if _, err := os.Stat(filepath.Join(c.rootURI, "pyproject.toml")); err == nil || func() bool { _, e := os.Stat(filepath.Join(c.rootURI, "requirements.txt")); return e == nil }() {
		return "python"
	}
	return ""
}

func (c *Client) findServer(lang string) ([]string, error) {
	servers := map[string][]string{
		"go":         {"gopls"},
		"typescript": {"typescript-language-server", "--stdio"},
		"rust":       {"rust-analyzer"},
		"python":     {"pyright-langserver", "--stdio"},
	}
	cmd, ok := servers[lang]
	if !ok {
		return nil, fmt.Errorf("unsupported language: %s", lang)
	}
	return cmd, nil
}

func (c *Client) initialize() {
	params := map[string]interface{}{
		"processId": os.Getpid(),
		"rootUri":   c.rootURI,
		"capabilities": map[string]interface{}{},
	}
	resp := c.sendRequest("initialize", params)
	var result struct {
		Capabilities map[string]interface{} `json:"capabilities"`
	}
	json.Unmarshal(resp, &result)
	c.capabilities = result.Capabilities
	c.sendNotification("initialized", map[string]interface{}{})
}

func (c *Client) sendRequest(method string, params interface{}) json.RawMessage {
	c.mu.Lock()
	c.msgID++
	id := c.msgID
	ch := make(chan json.RawMessage, 1)
	c.pending[id] = ch

	msg := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	body, _ := json.Marshal(msg)
	c.in.WriteString(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body))
	c.in.Flush()
	c.mu.Unlock()

	result := <-ch
	return result
}

func (c *Client) sendNotification(method string, params interface{}) {
	msg := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	body, _ := json.Marshal(msg)
	c.in.WriteString(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body))
	c.in.Flush()
}

func (c *Client) readLoop() {
	for c.out.Scan() {
		line := c.out.Text()
		if strings.HasPrefix(line, "Content-Length:") {
			continue
		}
		if line == "" {
			continue
		}
		var msg struct {
			ID     int              `json:"id"`
			Method string           `json:"method"`
			Result json.RawMessage  `json:"result"`
			Error  *json.RawMessage `json:"error"`
		}
		json.Unmarshal([]byte(line), &msg)
		if msg.ID > 0 {
			c.mu.Lock()
			if ch, ok := c.pending[msg.ID]; ok {
				ch <- msg.Result
				delete(c.pending, msg.ID)
			}
			c.mu.Unlock()
		}
	}
}

func (c *Client) Diagnostics(filePath string) (string, error) {
	uri := "file://" + filepath.ToSlash(filePath)
	c.sendNotification("textDocument/didOpen", map[string]interface{}{
		"textDocument": map[string]interface{}{
			"uri":        uri,
			"languageId": c.detectLanguage(),
			"version":    1,
			"text":       "",
		},
	})
	c.sendNotification("textDocument/didChange", map[string]interface{}{
		"textDocument": map[string]interface{}{
			"uri": uri,
			"version": 2,
		},
	})
	return "Diagnostics requested", nil
}

func (c *Client) Hover(filePath string, line, col int) (string, error) {
	uri := "file://" + filepath.ToSlash(filePath)
	resp := c.sendRequest("textDocument/hover", map[string]interface{}{
		"textDocument": map[string]interface{}{"uri": uri},
		"position": map[string]interface{}{
			"line":      line,
			"character": col,
		},
	})
	var hover struct {
		Contents map[string]interface{} `json:"contents"`
	}
	json.Unmarshal(resp, &hover)
	return fmt.Sprintf("%v", hover.Contents), nil
}

func (c *Client) Stop() error {
	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
	return nil
}

type LSPTool struct {
	client *Client
}

func NewLSPTool(client *Client) *LSPTool {
	return &LSPTool{client: client}
}

func (t *LSPTool) Name() string { return "lsp_diagnostics" }

func (t *LSPTool) Definition() types.ToolDefinition {
	return types.ToolDefinition{
		Name:        "lsp_diagnostics",
		Description: "Get LSP diagnostics for a file. Returns type information and errors.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"file_path": {"type": "string", "description": "Path to the file to diagnose"}
			},
			"required": ["file_path"]
		}`),
	}
}

func (t *LSPTool) Execute(ctx types.ToolContext, args json.RawMessage) types.ToolResult {
	var params struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return types.ToolResult{Success: false, Error: "invalid arguments: " + err.Error()}
	}
	if t.client == nil {
		return types.ToolResult{Success: false, Error: "LSP client not initialized"}
	}
	result, err := t.client.Diagnostics(params.FilePath)
	if err != nil {
		return types.ToolResult{Success: false, Error: err.Error()}
	}
	return types.ToolResult{Success: true, Content: result}
}
