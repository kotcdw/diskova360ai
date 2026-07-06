package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Client struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	in       *bufio.Writer
	out      *bufio.Scanner
	capabilities map[string]interface{}
}

type MCPRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int         `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type MCPResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type MCPServer struct {
	Name      string
	Command   string
	Args      []string
	Transport string
	client    *Client
	tools     []types.ToolDefinition
}

type Manager struct {
	mu      sync.Mutex
	servers map[string]*MCPServer
}

func NewManager() *Manager {
	return &Manager{
		servers: make(map[string]*MCPServer),
	}
}

func (m *Manager) AddServer(cfg types.MCPConfig) error {
	server := &MCPServer{
		Name:      cfg.Name,
		Command:   cfg.Command,
		Args:      cfg.Args,
		Transport: cfg.Transport,
	}
	if err := server.Start(); err != nil {
		return fmt.Errorf("start MCP server %s: %w", cfg.Name, err)
	}
	m.mu.Lock()
	m.servers[cfg.Name] = server
	m.mu.Unlock()
	return nil
}

func (s *MCPServer) Start() error {
	s.client = &Client{
		capabilities: make(map[string]interface{}),
	}
	cmd := exec.Command(s.Command, s.Args...)
	inPipe, _ := cmd.StdinPipe()
	outPipe, _ := cmd.StdoutPipe()
	s.client.in = bufio.NewWriter(inPipe)
	s.client.out = bufio.NewScanner(outPipe)
	s.client.cmd = cmd
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start MCP process: %w", err)
	}
	go s.client.readLoop()
	return s.client.initialize()
}

func (c *Client) initialize() error {
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "diskovaai",
				"version": "0.1.0",
			},
		},
	}
	resp, err := c.send(req)
	if err != nil {
		return err
	}
	if resp.Result != nil {
		json.Unmarshal(resp.Result, &c.capabilities)
	}
	return nil
}

func (c *Client) send(req MCPRequest) (*MCPResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, _ := json.Marshal(req)
	c.in.WriteString(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(data), data))
	c.in.Flush()
	return c.readResponse()
}

func (c *Client) readResponse() (*MCPResponse, error) {
	for c.out.Scan() {
		line := c.out.Text()
		if strings.HasPrefix(line, "Content-Length:") {
			continue
		}
		if line == "" {
			continue
		}
		var resp MCPResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			return nil, err
		}
		return &resp, nil
	}
	return nil, io.EOF
}

func (c *Client) readLoop() {
	for c.out.Scan() {
		// responses handled in send()
	}
}

func (s *MCPServer) ListTools() ([]types.ToolDefinition, error) {
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	}
	resp, err := s.client.send(req)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("MCP error: %s", resp.Error.Message)
	}
	var result struct {
		Tools []types.ToolDefinition `json:"tools"`
	}
	json.Unmarshal(resp.Result, &result)
	s.tools = result.Tools
	return result.Tools, nil
}

func (s *MCPServer) CallTool(name string, args json.RawMessage) (types.ToolResult, error) {
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      name,
			"arguments": args,
		},
	}
	resp, err := s.client.send(req)
	if err != nil {
		return types.ToolResult{}, err
	}
	if resp.Error != nil {
		return types.ToolResult{}, fmt.Errorf("MCP tool error: %s", resp.Error.Message)
	}
	var result types.ToolResult
	json.Unmarshal(resp.Result, &result)
	return result, nil
}

func (s *MCPServer) Stop() error {
	if s.client != nil && s.client.cmd != nil && s.client.cmd.Process != nil {
		return s.client.cmd.Process.Kill()
	}
	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.servers {
		s.Stop()
	}
}
