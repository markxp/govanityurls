//go:build integration

package cloudsourcerepo

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	"google.golang.org/api/option"
	sourcerepo "google.golang.org/api/sourcerepo/v1"
)

func TestIntegration_Resolve(t *testing.T) {
	projectID := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if projectID == "" {
		t.Fatalf("GOOGLE_CLOUD_PROJECT not set")
	}

	ctx := context.Background()
	reg, err := NewRegistry(ctx, projectID, WithClientOptions(option.WithoutAuthentication()))
	if err != nil {
		t.Fatalf("Failed to create CSR registry: %v", err)
	}

	rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
	repoName := fmt.Sprintf("test-repo-%d", rnd.Intn(100000))
	fullRepoName := fmt.Sprintf("projects/%s/repos/%s", projectID, repoName)

	adminSvc, err := sourcerepo.NewService(ctx)
	if err != nil {
		t.Fatalf("Failed to create admin service: %v", err)
	}

	createdRepo, err := adminSvc.Projects.Repos.Create(fmt.Sprintf("projects/%s", projectID), &sourcerepo.Repo{
		Name: fullRepoName,
	}).Do()
	if err != nil {
		t.Fatalf("Failed to create test repo: %v", err)
	}
	t.Logf("Created test repo: %s", createdRepo.Name)

	t.Cleanup(func() {
		if _, err := adminSvc.Projects.Repos.Delete(createdRepo.Name).Do(); err != nil {
			t.Errorf("Failed to delete test repo: %v", err)
		}
	})

	cfg, err := reg.Resolve(context.Background(), repoName)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if cfg == nil || cfg.Repo != createdRepo.Url {
		t.Errorf("Resolve returned %+v, want Repo %q", cfg, createdRepo.Url)
	}

	nonExistentRepo := fmt.Sprintf("non-existent-repo-%d", rnd.Intn(100000))
	cfg, err = reg.Resolve(context.Background(), nonExistentRepo)
	if err != nil {
		t.Fatalf("Resolve failed for non-existent repo: %v", err)
	}
	if cfg != nil {
		t.Errorf("Resolve returned %+v for non-existent repo, want nil", cfg)
	}
}
