package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestMCPRequestResponse(t *testing.T) {
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
		},
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	var decoded MCPRequest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Method != "initialize" {
		t.Errorf("expected initialize, got %s", decoded.Method)
	}
	if decoded.ID != 1 {
		t.Errorf("expected ID 1, got %d", decoded.ID)
	}
}

func TestMCPResponseParsing(t *testing.T) {
	respJSON := `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"test","version":"1.0"}}}`
	var resp MCPResponse
	if err := json.Unmarshal([]byte(respJSON), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected error: %s", resp.Error.Message)
	}
	if resp.Result == nil {
		t.Fatal("expected result")
	}

	var result map[string]interface{}
	json.Unmarshal(resp.Result, &result)
	if result["protocolVersion"] != "2025-03-26" {
		t.Errorf("expected protocol version")
	}
}

func TestMCPResponseError(t *testing.T) {
	respJSON := `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"Method not found"}}`
	var resp MCPResponse
	if err := json.Unmarshal([]byte(respJSON), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error == nil {
		t.Fatal("expected error")
	}
	if resp.Error.Code != -32601 {
		t.Errorf("expected code -32601, got %d", resp.Error.Code)
	}
}

func TestMCPReadResponse(t *testing.T) {
	input := "Content-Length: 70\r\n\r\n{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"read\",\"description\":\"Read a file\"}]}}"
	client := &Client{
		out: bufio.NewScanner(strings.NewReader(input)),
	}

	resp, err := client.readResponse()
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result == nil {
		t.Fatal("expected result")
	}

	var listResult struct {
		Tools []types.ToolDefinition `json:"tools"`
	}
	json.Unmarshal(resp.Result, &listResult)
	if len(listResult.Tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(listResult.Tools))
	}
	if listResult.Tools[0].Name != "read" {
		t.Errorf("expected read, got %s", listResult.Tools[0].Name)
	}
}

func TestMCPReadResponseError(t *testing.T) {
	input := "Content-Length: 58\r\n\r\n{\"jsonrpc\":\"2.0\",\"id\":1,\"error\":{\"code\":-32601,\"message\":\"unknown method\"}}"
	client := &Client{
		out: bufio.NewScanner(strings.NewReader(input)),
	}

	resp, err := client.readResponse()
	if err != nil {
		t.Fatal(err)
	}
	if resp.Error == nil {
		t.Fatal("expected error")
	}
	if resp.Error.Message != "unknown method" {
		t.Errorf("expected 'unknown method', got %s", resp.Error.Message)
	}
}

func TestMCPSendFormat(t *testing.T) {
	req := MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
		},
	}
	data, _ := json.Marshal(req)

	var buf strings.Builder
	w := bufio.NewWriter(&buf)
	w.WriteString("Content-Length: ")
	w.WriteString(fmt.Sprintf("%d", len(data)))
	w.WriteString("\r\n\r\n")
	w.Write(data)
	w.Flush()

	sent := buf.String()
	if !strings.Contains(sent, `"initialize"`) {
		t.Errorf("expected initialize in request, got %s", sent)
	}
	if !strings.HasPrefix(sent, "Content-Length:") {
		t.Errorf("expected Content-Length header")
	}
}

func TestMCPToolListResult(t *testing.T) {
	resultJSON := `{"tools":[{"name":"read_file","description":"Read a file","inputSchema":{"type":"object","properties":{"path":{"type":"string"}}}}]}`

	var result struct {
		Tools []types.ToolDefinition `json:"tools"`
	}
	if err := json.Unmarshal([]byte(resultJSON), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(result.Tools))
	}
	if result.Tools[0].Name != "read_file" {
		t.Errorf("expected read_file, got %s", result.Tools[0].Name)
	}
}

func TestMCPToolCallResult(t *testing.T) {
	resultJSON := `{"tool_id":"call1","content":"file content","success":true}`
	var result types.ToolResult
	if err := json.Unmarshal([]byte(resultJSON), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Error("expected success")
	}
	if result.Content != "file content" {
		t.Errorf("expected 'file content', got %s", result.Content)
	}
}

func TestMCPManagerEmpty(t *testing.T) {
	m := NewManager()
	if m == nil {
		t.Fatal("expected non-nil manager")
	}
}

func TestMCPManagerAddInvalid(t *testing.T) {
	m := NewManager()
	err := m.AddServer(types.MCPConfig{
		Name:    "bad",
		Command: "nonexistent-command-12345",
	})
	if err == nil {
		t.Fatal("expected error for bad command")
	}
}


