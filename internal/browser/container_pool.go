package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const containerPoolCloseTimeout = 30 * time.Second

type containerBrowserConnection interface {
	BrowserConnection
	OpenStatelessPage(context.Context, PageRequest) (LoadedPage, error)
	CaptureScreenshot(context.Context, ScreenshotRequest) ([]byte, error)
	CapturePDF(context.Context, PDFRequest) ([]byte, error)
	ResponseMetadata(context.Context, ResponseMetadataRequest) (ResponseMetadata, error)
}

type containerPoolWorker struct {
	launcher    *ContainerLauncher
	connection  containerBrowserConnection
	containerID string
	stateDir    string

	closeOnce sync.Once
	closeErr  error
}

func newContainerPoolWorker(ctx context.Context, config poolConfig) (Worker, error) {
	options := config.containerPool
	if options == nil || options.Runtime == nil {
		return nil, fmt.Errorf("%w: container runtime unavailable", ErrContainerLaunch)
	}
	sequence := int64(0)
	if config.containerSequence != nil {
		sequence = config.containerSequence.Add(1)
	}
	profile := fmt.Sprintf("%s-%d", options.ProfilePrefix, sequence)
	instanceID, err := newBrowserInstanceID()
	if err != nil {
		return nil, fmt.Errorf("create pool worker instance: %w", err)
	}
	stateDir, err := containerPoolStateDir(options.DataRoot, profile)
	if err != nil {
		return nil, err
	}
	dataDir := filepath.Join(stateDir, persistentChromeDirName)
	if mkdirErr := os.MkdirAll(dataDir, 0o700); mkdirErr != nil {
		return nil, fmt.Errorf("create container pool data dir: %w", mkdirErr)
	}

	launcher := NewContainerLauncher(ContainerLauncherOptions{
		Runtime:             options.Runtime,
		Image:               options.Image,
		NetworkName:         options.NetworkName,
		SeccompProfile:      options.SeccompProfile,
		ProxyImage:          options.ProxyImage,
		ProxyNetworkName:    options.ProxyNetworkName,
		ProxySeccompProfile: options.ProxySeccompProfile,
		ProxyEnv:            options.ProxyEnv,
		ProxyProbe:          options.ProxyProbe,
	})
	launch, err := launcher.LaunchBrowser(ctx, LaunchRequest{
		Scope:      "local",
		Profile:    profile,
		InstanceID: instanceID,
		DataDir:    dataDir,
	})
	if err != nil {
		return nil, errors.Join(err, closeContainerPoolLaunch(launcher, "", stateDir))
	}
	if launch.ContainerID == "" {
		return nil, errors.Join(
			fmt.Errorf("%w: container ID is empty", ErrContainerLaunch),
			closeContainerPoolLaunch(launcher, launch.ContainerID, stateDir),
		)
	}
	connector := containerPoolConnector(config)
	connection, err := connector.ConnectBrowser(ctx, launch.DebugURL)
	if err != nil {
		return nil, errors.Join(err, closeContainerPoolLaunch(launcher, launch.ContainerID, stateDir))
	}
	containerConnection, ok := connection.(containerBrowserConnection)
	if !ok {
		var disconnectErr error
		if connection != nil {
			disconnectErr = connection.Disconnect(context.Background())
		}
		return nil, errors.Join(
			fmt.Errorf("%w: connector returned incompatible connection", ErrContainerLaunch),
			disconnectErr,
			closeContainerPoolLaunch(launcher, launch.ContainerID, stateDir),
		)
	}
	if setter, ok := connection.(interface{ SetDownloadDir(string, string) }); ok {
		setter.SetDownloadDir(launch.DownloadDir, "/home/skixx/downloads")
	}
	return &containerPoolWorker{
		launcher:    launcher,
		connection:  containerConnection,
		containerID: launch.ContainerID,
		stateDir:    stateDir,
	}, nil
}

func containerPoolConnector(config poolConfig) PersistentConnector {
	if config.containerPool != nil && config.containerPool.Connector != nil {
		return config.containerPool.Connector
	}
	return rodPersistentConnector{RequestPolicy: config.requestPolicy}
}

func containerPoolStateDir(root string, profile string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve container pool home: %w", err)
		}
		root = filepath.Join(home, ".skixx", "browser", "pool")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("create container pool state root: %w", err)
	}
	dir := filepath.Join(root, profile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create container pool profile dir: %w", err)
	}
	return dir, nil
}

func closeContainerPoolLaunch(launcher *ContainerLauncher, containerID string, stateDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), containerPoolCloseTimeout)
	defer cancel()
	var errs []error
	if containerID != "" {
		errs = append(errs, launcher.CloseBrowser(ctx, containerID))
	}
	errs = append(errs, launcher.Close(ctx))
	if stateDir != "" {
		errs = append(errs, os.RemoveAll(stateDir))
	}
	return errors.Join(errs...)
}

func (worker *containerPoolWorker) OpenPage(ctx context.Context, request PageRequest) (LoadedPage, error) {
	return worker.connection.OpenStatelessPage(ctx, request)
}

func (worker *containerPoolWorker) CaptureScreenshot(ctx context.Context, request ScreenshotRequest) ([]byte, error) {
	return worker.connection.CaptureScreenshot(ctx, request)
}

func (worker *containerPoolWorker) CapturePDF(ctx context.Context, request PDFRequest) ([]byte, error) {
	return worker.connection.CapturePDF(ctx, request)
}

func (worker *containerPoolWorker) ResponseMetadata(
	ctx context.Context,
	request ResponseMetadataRequest,
) (ResponseMetadata, error) {
	return worker.connection.ResponseMetadata(ctx, request)
}

func (worker *containerPoolWorker) Close() error {
	worker.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), containerPoolCloseTimeout)
		defer cancel()
		worker.closeErr = errors.Join(
			worker.connection.Close(ctx),
			worker.launcher.CloseBrowser(ctx, worker.containerID),
			worker.launcher.Close(ctx),
			os.RemoveAll(worker.stateDir),
		)
	})
	return worker.closeErr
}

var _ Worker = (*containerPoolWorker)(nil)
var _ pdfWorker = (*containerPoolWorker)(nil)
var _ metadataWorker = (*containerPoolWorker)(nil)
