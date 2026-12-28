// Command runner starts the capture-rig servers and reports run metadata.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/ParthKadam11/Btell/internal/runner"
)

var errUsage = errors.New("usage: runner smoke | runner matrix")

const (
	metadataFileMode    = 0o600
	outputDirectoryMode = 0o750
)

type stubMetadata struct {
	ModelURL string `json:"model_url"`
	ToolsURL string `json:"tools_url"`
}

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "smoke" {
		return runSmoke()
	}
	if len(os.Args) == 2 && os.Args[1] == "matrix" {
		return writeMatrix()
	}
	if len(os.Args) == 3 && os.Args[1] == "matrix" && os.Args[2] == "--require-complete" {
		err := writeMatrix()
		if err != nil {
			return err
		}
		return requireCompleteMatrix()
	}
	return errUsage
}

func runSmoke() error {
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
		return fmt.Errorf("listen model server: %w", err)
	}
	toolsListener, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		closeErr := modelListener.Close()
		if closeErr != nil {
			return errors.Join(fmt.Errorf("listen tools server: %w", err), fmt.Errorf("close model listener: %w", closeErr))
		}
		return fmt.Errorf("listen tools server: %w", err)
	}

	servers, err := runner.Start(modelListener, toolsListener)
	if err != nil {
		closeErr := errors.Join(modelListener.Close(), toolsListener.Close())
		return errors.Join(fmt.Errorf("start servers: %w", err), closeErr)
	}

	outputDir, err := filepath.Abs(filepath.Join("runs", "claude-code", "smoke"))
	if err != nil {
		closeErr := servers.Close()
		return errors.Join(fmt.Errorf("resolve output directory: %w", err), closeErr)
	}

	err = os.MkdirAll(outputDir, outputDirectoryMode)
	if err != nil {
		closeErr := servers.Close()
		return errors.Join(fmt.Errorf("create output directory: %w", err), closeErr)
	}

	outputRoot, err := os.OpenRoot(outputDir)
	if err != nil {
		closeErr := servers.Close()
		return errors.Join(fmt.Errorf("open output directory: %w", err), closeErr)
	}
	defer func() {
		closeErr := outputRoot.Close()
		if closeErr != nil {
			return
		}
	}()

	metadata := stubMetadata{ModelURL: servers.ModelURL(), ToolsURL: servers.ToolsURL()}
	metadataFile, err := outputRoot.OpenFile("stub.json", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, metadataFileMode)
	if err != nil {
		closeErr := servers.Close()
		return errors.Join(fmt.Errorf("create stub metadata: %w", err), closeErr)
	}
	encoder := json.NewEncoder(metadataFile)
	encodeErr := encoder.Encode(metadata)
	closeMetadataErr := metadataFile.Close()
	if encodeErr != nil || closeMetadataErr != nil {
		closeErr := servers.Close()
		return errors.Join(encodeErr, closeMetadataErr, closeErr)
	}

	stopChannel := make(chan os.Signal, 1)
	signal.Notify(stopChannel, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stopChannel)
	<-stopChannel

	return servers.Close()
}
