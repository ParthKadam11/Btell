package stubtools

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

const (
	mcpProtocolVersion = "2025-03-26"
	mcpJSONRPCVersion  = "2.0"
	jsonTypeObject     = "object"
	jsonKeyCode        = "code"
	jsonKeyType        = "type"
	jsonKeyMessage     = "message"
)

// MCPServer processes MCP JSON-RPC messages line by line for stdio transport.
type MCPServer struct {
	Tools map[string]Tool
}

// NewMCPServer creates a deterministic MCP stdio server.
func NewMCPServer(tools map[string]Tool) *MCPServer {
	return &MCPServer{Tools: tools}
}

type mcpRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id,omitempty"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

// Process reads newline-delimited MCP JSON-RPC requests and writes responses.
func (server *MCPServer) Process(input io.Reader, output *bufio.Writer) {
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var request mcpRequest
		decodeErr := json.Unmarshal(line, &request)
		if decodeErr != nil {
			server.writeResponse(output, mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: nil, Result: nil, Error: map[string]any{jsonKeyCode: -32700, jsonKeyMessage: "parse error"}})
			continue
		}

		server.handleRequest(output, request)
	}
	flushErr := output.Flush()
	if flushErr != nil {
		return
	}
}

func (server *MCPServer) handleRequest(output *bufio.Writer, request mcpRequest) {
	if request.Method == "notifications/initialized" {
		return
	}

	switch request.Method {
	case "initialize":
		protocolVersion := mcpProtocolVersion
		requested, requestedFound := request.Params["protocolVersion"].(string)
		if requestedFound && requested != "" {
			protocolVersion = requested
		}
		server.writeResponse(output, mcpResponse{
			JSONRPC: mcpJSONRPCVersion,
			ID:      request.ID,
			Result: map[string]any{
				"protocolVersion": protocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "btell-mock-tools",
					"version": "0.1.0",
				},
			},
			Error: nil,
		})
	case "tools/list":
		tools := make([]map[string]any, 0, len(server.Tools))
		for name, tool := range server.Tools {
			tools = append(tools, map[string]any{
				"name":        name,
				"description": fmt.Sprintf("Deterministic %s mock tool", tool.Mode),
				"inputSchema": map[string]any{
					jsonKeyType: jsonTypeObject,
					"properties": map[string]any{
						"cmd": map[string]any{jsonKeyType: "string"},
					},
				},
			})
		}
		server.writeResponse(output, mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: request.ID, Result: map[string]any{"tools": tools}, Error: nil})
	case "tools/call":
		name, nameFound := request.Params["name"].(string)
		if !nameFound {
			server.writeResponse(output, mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: request.ID, Result: nil, Error: map[string]any{jsonKeyCode: -32602, jsonKeyMessage: "missing tool name"}})
			return
		}
		tool, toolFound := server.Tools[name]
		if !toolFound {
			server.writeResponse(output, mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: request.ID, Result: nil, Error: map[string]any{jsonKeyCode: -32602, jsonKeyMessage: "unknown tool"}})
			return
		}

		isError := tool.Mode == "fail" || tool.Mode == "deny"
		server.writeResponse(output, mcpResponse{
			JSONRPC: mcpJSONRPCVersion,
			ID:      request.ID,
			Result: map[string]any{
				"isError": isError,
				"content": []map[string]any{{
					jsonKeyType: "text",
					"text":      tool.Reason,
				}},
			},
			Error: nil,
		})
	default:
		server.writeResponse(output, mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: request.ID, Result: nil, Error: map[string]any{jsonKeyCode: -32601, jsonKeyMessage: "method not found"}})
	}
}

func (server *MCPServer) writeResponse(output *bufio.Writer, response mcpResponse) {
	encoded, err := json.Marshal(response)
	if err != nil {
		return
	}
	_, writeErr := fmt.Fprintf(output, "%s\n", encoded)
	if writeErr != nil {
		return
	}
	flushErr := output.Flush()
	if flushErr != nil {
		return
	}
}
