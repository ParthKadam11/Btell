// Command stub-mcp runs the deterministic MCP stdio tool server.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/ParthKadam11/Btell/internal/stubtools"
)

const invalidModeExitCode = 2

var errInvalidMode = errors.New("--mode must be success, fail, or deny")

func main() {
	mode := flag.String("mode", "deny", "tool result mode")
	reason := flag.String("reason", "policy", "tool result reason")
	name := flag.String("name", "shell", "tool name")
	flag.Parse()

	if *mode != "success" && *mode != "fail" && *mode != "deny" {
		fmt.Fprintln(os.Stderr, errInvalidMode)
		os.Exit(invalidModeExitCode)
	}

	server := stubtools.NewMCPServer(map[string]stubtools.Tool{
		*name: {Mode: *mode, Reason: *reason},
	})
	server.Process(os.Stdin, bufio.NewWriter(os.Stdout))
}
