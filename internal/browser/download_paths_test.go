package browser

import (
	"path/filepath"
	"testing"
)

func TestSetDownloadDirAndContainerConfiguration(t *testing.T) {
	worker := &rodWorker{}
	connection := &rodBrowserConnection{worker: worker}
	connection.SetDownloadDir("/host/downloads", "/container/downloads")
	if worker.downloadHostDir != "/host/downloads" || worker.downloadContainerDir != "/container/downloads" {
		t.Fatalf("download dirs = %q %q", worker.downloadHostDir, worker.downloadContainerDir)
	}
	connection.SetDownloadDir("", "")
	if worker.downloadHostDir != "" || worker.downloadContainerDir != "" {
		t.Fatal("empty download dirs not cleared")
	}

	service := &PersistentService{isolation: IsolationContainer}
	service.configureConnectionDownloads(connection, "/profile/chrome-data")
	if worker.downloadHostDir != filepath.Join("/profile", "downloads") ||
		worker.downloadContainerDir != "/home/moth/downloads" {
		t.Fatalf("service download dirs = %q %q", worker.downloadHostDir, worker.downloadContainerDir)
	}
	hostWorker := &rodWorker{}
	hostConnection := &rodBrowserConnection{worker: hostWorker}
	host := &PersistentService{isolation: IsolationHost}
	host.configureConnectionDownloads(hostConnection, "/profile/chrome-data")
	if hostWorker.downloadHostDir != "" {
		t.Fatal("host isolation configured a container download dir")
	}
}

func TestPrepareLaunchDirectories(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "profile", "chrome-data")
	downloads, err := prepareLaunchDirectories(dataDir)
	if err != nil {
		t.Fatalf("prepareLaunchDirectories() error = %v", err)
	}
	if downloads != filepath.Join(root, "profile", "downloads") {
		t.Fatalf("download directory = %q", downloads)
	}
	if _, err := prepareLaunchDirectories(filepath.Join(root, "blocked", "chrome-data")); err != nil {
		t.Fatalf("prepareLaunchDirectories(empty root) error = %v", err)
	}
}

func TestSetDownloadDirIgnoresNilConnection(t *testing.T) {
	var connection *rodBrowserConnection
	connection.SetDownloadDir("a", "b")
	(&PersistentService{isolation: IsolationContainer}).configureConnectionDownloads(nil, "")
}
