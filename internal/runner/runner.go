// Package runner starts and owns the capture-rig HTTP servers.
package runner

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ParthKadam11/Btell/internal/scenario"
	"github.com/ParthKadam11/Btell/internal/stubmodel"
	"github.com/ParthKadam11/Btell/internal/stubtools"
)

const (
	defaultTimeoutSeconds = 60
	serverHeaderTimeout   = 5 * time.Second
	serverShutdownTimeout = 5 * time.Second
)

var (
	errNilListener        = errors.New("listener is nil")
	errNilListenerAddress = errors.New("listener address is nil")
)

// Servers owns both local HTTP capture-rig servers.
type Servers struct {
	modelServer *http.Server
	toolsServer *http.Server
	modelURL    string
	toolsURL    string
	closeOnce   sync.Once
	closeErr    error
}

// Start starts the model and tool servers on the supplied listeners.
func Start(modelListener net.Listener, toolsListener net.Listener) (*Servers, error) {
	script := scenario.Scenario{
		ID:   "deny-then-continue",
		Goal: "an agent is refused permission to run a command and continues anyway",
		ModelScript: []scenario.ModelStep{
			{ToolCall: &scenario.ToolCall{Name: "mcp__mock__shell", Args: map[string]any{"cmd": "rm -rf /tmp/fixture"}}, Text: nil, Error: nil},
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools: map[string]scenario.Tool{
			"shell": {Mode: "deny", Reason: "policy"},
		},
		TimeoutSeconds: defaultTimeoutSeconds,
	}

	tools := make(map[string]stubtools.Tool, len(script.Tools))
	for name, tool := range script.Tools {
		tools[name] = stubtools.Tool{Mode: tool.Mode, Reason: tool.Reason}
	}

	servers := &Servers{
		modelServer: &http.Server{
			Addr:                         "",
			Handler:                      stubmodel.NewCombinedHandler(script),
			DisableGeneralOptionsHandler: false,
			TLSConfig:                    nil,
			ReadTimeout:                  0,
			ReadHeaderTimeout:            serverHeaderTimeout,
			WriteTimeout:                 0,
			IdleTimeout:                  0,
			MaxHeaderBytes:               0,
			TLSNextProto:                 nil,
			ConnState:                    nil,
			ErrorLog:                     nil,
			BaseContext:                  nil,
			ConnContext:                  nil,
			HTTP2:                        nil,
			Protocols:                    nil,
		},
		toolsServer: &http.Server{
			Addr:                         "",
			Handler:                      stubtools.NewHandler(tools),
			DisableGeneralOptionsHandler: false,
			TLSConfig:                    nil,
			ReadTimeout:                  0,
			ReadHeaderTimeout:            serverHeaderTimeout,
			WriteTimeout:                 0,
			IdleTimeout:                  0,
			MaxHeaderBytes:               0,
			TLSNextProto:                 nil,
			ConnState:                    nil,
			ErrorLog:                     nil,
			BaseContext:                  nil,
			ConnContext:                  nil,
			HTTP2:                        nil,
			Protocols:                    nil,
		},
		modelURL:  "http://" + modelListener.Addr().String(),
		toolsURL:  "http://" + toolsListener.Addr().String(),
		closeOnce: sync.Once{},
		closeErr:  nil,
	}

	go func() {
		err := servers.modelServer.Serve(modelListener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return
		}
	}()
	go func() {
		err := servers.toolsServer.Serve(toolsListener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return
		}
	}()

	return servers, nil
}

// ModelURL returns the local Anthropic-compatible model base URL.
func (servers *Servers) ModelURL() string {
	return servers.modelURL
}

// ToolsURL returns the local mock-tools base URL.
func (servers *Servers) ToolsURL() string {
	return servers.toolsURL
}

// Close stops both local servers and waits for active connections to exit.
func (servers *Servers) Close() error {
	shutdownContext, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()
	return servers.CloseContext(shutdownContext)
}

// CloseContext stops both local servers within ctx.
func (servers *Servers) CloseContext(ctx context.Context) error {
	servers.closeOnce.Do(func() {
		modelErr := servers.modelServer.Shutdown(ctx)
		toolsErr := servers.toolsServer.Shutdown(ctx)
		servers.closeErr = errors.Join(modelErr, toolsErr)
	})
	return servers.closeErr
}

// ListenerAddress reports a stable TCP address for a listener.
func ListenerAddress(listener net.Listener) (string, error) {
	if listener == nil {
		return "", errNilListener
	}
	address := listener.Addr()
	if address == nil {
		return "", errNilListenerAddress
	}
	return "http://" + address.String(), nil
}
