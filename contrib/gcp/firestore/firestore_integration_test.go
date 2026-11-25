//go:build integration

package firestore

import (
	"context"
	"net"
	"os/exec"
	"slices"
	"testing"
	"time"

	cloudfr "cloud.google.com/go/firestore"
	"github.com/markxp/govanityurls/storage"
)

func testStorage(t *testing.T, s storage.Storage) {
	t.Helper()
	ctx := context.Background()

	config := &storage.RepoConfig{
		Repo:    "https://github.com/example/repo",
		VCS:     "git",
		Display: "https://github.com/example/repo _ _",
	}
	if err := s.Set(ctx, "/repo", config); err != nil {
		t.Fatalf("Set: %v", err)
	}

	got, err := s.Get(ctx, "/repo")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got == nil || got.Repo != config.Repo || got.VCS != config.VCS || got.Display != config.Display {
		t.Fatalf("Get = %v, want %v", got, config)
	}

	paths, err := s.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if !slices.Contains(paths, "/repo") {
		t.Errorf("ListAll did not find /repo in %v", paths)
	}

	if err := s.Delete(ctx, "/repo"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = s.Get(ctx, "/repo")
	if err != nil {
		t.Fatalf("Get after delete: %v", err)
	}
	if got != nil {
		t.Errorf("Get after delete = %v, want nil", got)
	}
}

func TestFirestoreStorage(t *testing.T) {
	var emulatorHost string
	var ln net.Listener
	var err error
	for range 3 {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err == nil {
			emulatorHost = ln.Addr().String()
			ln.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if emulatorHost == "" {
		t.Fatalf("failed to find a free port for emulator: %v", err)
	}

	projectID := "test-project"
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "gcloud", "emulators", "firestore", "start", "--host-port="+emulatorHost)
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("failed to start gcloud emulator: %v", err)
	}

	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
	})

	ready := false
	for range 20 {
		conn, err := net.DialTimeout("tcp", emulatorHost, 500*time.Millisecond)
		if err == nil {
			conn.Close()
			ready = true
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !ready {
		t.Fatal("timeout waiting for firestore emulator to be ready")
	}

	t.Setenv("FIRESTORE_EMULATOR_HOST", emulatorHost)
	client, err := cloudfr.NewClient(ctx, projectID)
	if err != nil {
		t.Fatalf("Failed to create Firestore client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	collection := "vanity_urls_test"
	s, err := NewStorage(client, collection)
	if err != nil {
		t.Fatalf("NewStorage: %v", err)
	}

	cleanupData := func() {
		iter := client.Collection(collection).DocumentRefs(ctx)
		for {
			ref, err := iter.Next()
			if err != nil {
				break
			}
			_, _ = ref.Delete(ctx)
		}
	}
	cleanupData()
	t.Cleanup(cleanupData)

	testStorage(t, s)
}
