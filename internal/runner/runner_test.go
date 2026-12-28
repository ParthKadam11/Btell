package runner_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/ParthKadam11/Btell/internal/runner"
)

func TestStartServers(t *testing.T) {
	t.Parallel()

	listenConfig := net.ListenConfig{
		Control:   nil,
		KeepAlive: 0,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   false,
			Idle:     0,
			Interval: 0,
			Count:    0,
		},
	}
	modelListener, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen model: %v", err)
	}

	toolsListener, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tools: %v", err)
	}

	servers, err := runner.Start(modelListener, toolsListener)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		closeErr := servers.Close()
		if closeErr != nil {
			t.Errorf("Close: %v", closeErr)
		}
	})

	modelRequest, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodHead,
		"http://"+modelListener.Addr().String()+"/api/hello",
		http.NoBody,
	)
	if err != nil {
		t.Fatalf("NewRequest model: %v", err)
	}
	modelResponse, err := http.DefaultClient.Do(modelRequest)
	if err != nil {
		t.Fatalf("model GET: %v", err)
	}
	if modelResponse.StatusCode != http.StatusOK {
		t.Fatalf("model status = %d, want %d", modelResponse.StatusCode, http.StatusOK)
	}
	t.Cleanup(func() {
		closeBody(t, modelResponse.Body)
	})

	toolRequest, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"http://"+toolsListener.Addr().String()+"/tools",
		http.NoBody,
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	toolResponse, err := http.DefaultClient.Do(toolRequest)
	if err != nil {
		t.Fatalf("tools GET: %v", err)
	}
	if toolResponse.StatusCode != http.StatusOK {
		t.Fatalf("tools status = %d, want %d", toolResponse.StatusCode, http.StatusOK)
	}
	t.Cleanup(func() {
		closeBody(t, toolResponse.Body)
	})

	if servers.ModelURL() != "http://"+modelListener.Addr().String() {
		t.Fatalf("model URL = %q, want listener address", servers.ModelURL())
	}
	if servers.ToolsURL() != "http://"+toolsListener.Addr().String() {
		t.Fatalf("tools URL = %q, want listener address", servers.ToolsURL())
	}
}

func closeBody(t *testing.T, body io.ReadCloser) {
	t.Helper()
	closeErr := body.Close()
	if closeErr != nil {
		t.Errorf("close body: %v", closeErr)
	}
}
