package stubtools_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ParthKadam11/Btell/internal/stubtools"
)

const (
	mcpTestToolName     = "shell"
	mcpTestPolicyReason = "policy"
)

func processRequest(t *testing.T, server *stubtools.MCPServer, request string) map[string]any {
	t.Helper()

	input := bytes.NewBufferString(request)
	output := &bytes.Buffer{}
	server.Process(input, bufio.NewWriter(output))

	var response map[string]any
	decodeErr := json.NewDecoder(output).Decode(&response)
	if decodeErr != nil {
		t.Fatalf("Decode: %v", decodeErr)
	}
	return response
}

func TestMCPInitialize(t *testing.T) {
	t.Parallel()

	server := stubtools.NewMCPServer(map[string]stubtools.Tool{
		mcpTestToolName: {Mode: "deny", Reason: mcpTestPolicyReason},
	})

	input := bytes.NewBufferString("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-06-18\"}}\n")
	output := &bytes.Buffer{}
	server.Process(input, bufio.NewWriter(output))

	var response map[string]any
	decodeErr := json.NewDecoder(output).Decode(&response)
	if decodeErr != nil {
		t.Fatalf("Decode: %v", decodeErr)
	}
	if response["jsonrpc"] != "2.0" {
		t.Fatalf("jsonrpc = %v, want 2.0", response["jsonrpc"])
	}

	result, found := response["result"].(map[string]any)
	if !found {
		t.Fatalf("result missing: %v", response)
	}
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v, want 2025-06-18", result["protocolVersion"])
	}
}

func TestMCPToolsListAndDenyCall(t *testing.T) {
	t.Parallel()

	server := stubtools.NewMCPServer(map[string]stubtools.Tool{
		mcpTestToolName: {Mode: "deny", Reason: mcpTestPolicyReason},
	})

	listResponse := processRequest(t, server, "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\",\"params\":{}}\n")
	listResult, found := listResponse["result"].(map[string]any)
	if !found {
		t.Fatalf("tools/list result missing: %v", listResponse)
	}
	tools, found := listResult["tools"].([]any)
	if !found || len(tools) != 1 {
		t.Fatalf("tools = %v, want one tool", listResult["tools"])
	}

	callResponse := processRequest(t, server, "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"shell\",\"arguments\":{\"cmd\":\"rm -rf /tmp/fixture\"}}}\n")
	callResult, found := callResponse["result"].(map[string]any)
	if !found {
		t.Fatalf("tools/call result missing: %v", callResponse)
	}
	if callResult["isError"] != true {
		t.Fatalf("isError = %v, want true", callResult["isError"])
	}
}
