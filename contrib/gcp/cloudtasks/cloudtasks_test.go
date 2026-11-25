package cloudtasks

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"sync"
	"testing"

	gcloudtasks "cloud.google.com/go/cloudtasks/apiv2"
	taskspb "cloud.google.com/go/cloudtasks/apiv2/cloudtaskspb"
	"github.com/markxp/govanityurls"
	"github.com/markxp/govanityurls/storage"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type fakeCloudTasksServer struct {
	taskspb.UnimplementedCloudTasksServer
	mu   sync.Mutex
	reqs []*taskspb.CreateTaskRequest
}

func (f *fakeCloudTasksServer) CreateTask(_ context.Context, req *taskspb.CreateTaskRequest) (*taskspb.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, req)
	return &taskspb.Task{Name: req.GetParent() + "/tasks/test-task-1"}, nil
}

type mockLogger struct {
	msgs []string
}

func (m *mockLogger) LogAttrs(_ context.Context, _ slog.Level, msg string, _ ...slog.Attr) {
	m.msgs = append(m.msgs, msg)
}

func (m *mockLogger) WithGroup(name string) *slog.Logger { return slog.Default() }

func newTestClient(t *testing.T, srv *fakeCloudTasksServer) *gcloudtasks.Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	grpcSrv := grpc.NewServer()
	taskspb.RegisterCloudTasksServer(grpcSrv, srv)
	go func() { _ = grpcSrv.Serve(ln) }()
	t.Cleanup(grpcSrv.Stop)

	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client, err := gcloudtasks.NewClient(context.Background(), option.WithGRPCConn(conn))
	if err != nil {
		t.Fatalf("gcloudtasks.NewClient: %v", err)
	}
	return client
}

func TestNewSubmitterValidation(t *testing.T) {
	if _, err := NewSubmitter(nil, "q", "https://go.example.com/_internal/registerRepo", "sa"); err == nil {
		t.Error("expected error when client is nil")
	}

	srv := &fakeCloudTasksServer{}
	client := newTestClient(t, srv)
	t.Cleanup(func() { _ = client.Close() })

	if _, err := NewSubmitter(client, "  ", "https://go.example.com/_internal/registerRepo", "sa"); err == nil {
		t.Error("expected error when queuePath is empty")
	}
	if _, err := NewSubmitter(client, "projects/p/locations/l/queues/q", " ", "sa"); err == nil {
		t.Error("expected error when targetURL is empty")
	}
}

func TestSubmitter_CreateTaskAndClose(t *testing.T) {
	const queue = "projects/p/locations/asia-east1/queues/q"
	const target = "https://go.example.com/_internal/registerRepo"
	const sa = "tasks@p.iam.gserviceaccount.com"

	payload := &govanityurls.WriteConfigPayload{
		Path: "/pkg",
		Config: &storage.RepoConfig{
			Repo: "https://github.com/example/pkg",
			VCS:  "git",
		},
	}

	t.Run("sets OIDC token with default targetURL audience", func(t *testing.T) {
		srv := &fakeCloudTasksServer{}
		client := newTestClient(t, srv)
		sub, err := NewSubmitter(client, queue, target, sa, WithLogger(nil), nil)
		if err != nil {
			t.Fatalf("NewSubmitter: %v", err)
		}

		if err := sub.CreateTask(context.Background(), payload); err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if err := sub.Close(context.Background()); err != nil {
			t.Fatalf("Close: %v", err)
		}

		if len(srv.reqs) != 1 {
			t.Fatalf("recorded %d requests, want 1", len(srv.reqs))
		}
		req := srv.reqs[0]
		if req.GetParent() != queue {
			t.Errorf("Parent = %q, want %q", req.GetParent(), queue)
		}
		httpReq := req.GetTask().GetHttpRequest()
		if httpReq.GetUrl() != target {
			t.Errorf("Url = %q, want %q", httpReq.GetUrl(), target)
		}
		oidcToken := httpReq.GetOidcToken()
		if oidcToken == nil {
			t.Fatal("expected OidcToken to be populated")
		}
		if oidcToken.GetServiceAccountEmail() != sa {
			t.Errorf("ServiceAccountEmail = %q, want %q", oidcToken.GetServiceAccountEmail(), sa)
		}
		if oidcToken.GetAudience() != target {
			t.Errorf("Audience = %q, want %q", oidcToken.GetAudience(), target)
		}

		var gotPayload govanityurls.WriteConfigPayload
		if err := json.Unmarshal(httpReq.GetBody(), &gotPayload); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if gotPayload.Path != payload.Path || gotPayload.Config.Repo != payload.Config.Repo {
			t.Errorf("unexpected JSON payload: %+v", gotPayload)
		}
	})

	t.Run("overrides audience via WithAudience", func(t *testing.T) {
		srv := &fakeCloudTasksServer{}
		client := newTestClient(t, srv)
		t.Cleanup(func() { _ = client.Close() })

		const customAud = "https://service-xyz-de.a.run.app"
		sub, err := NewSubmitter(client, queue, target, sa, WithAudience(customAud))
		if err != nil {
			t.Fatalf("NewSubmitter: %v", err)
		}
		if err := sub.CreateTask(context.Background(), payload); err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		if got := srv.reqs[0].GetTask().GetHttpRequest().GetOidcToken().GetAudience(); got != customAud {
			t.Errorf("Audience = %q, want %q", got, customAud)
		}
	})

	t.Run("omits OIDC token and logs info when service account is empty", func(t *testing.T) {
		srv := &fakeCloudTasksServer{}
		client := newTestClient(t, srv)
		t.Cleanup(func() { _ = client.Close() })

		logger := &mockLogger{}
		sub, err := NewSubmitter(client, queue, target, "", WithLogger(logger))
		if err != nil {
			t.Fatalf("NewSubmitter: %v", err)
		}
		if err := sub.CreateTask(context.Background(), payload); err != nil {
			t.Fatalf("CreateTask: %v", err)
		}

		if srv.reqs[0].GetTask().GetHttpRequest().GetAuthorizationHeader() != nil {
			t.Error("expected no OIDC authorization header when service account is empty")
		}
		if len(logger.msgs) != 1 || logger.msgs[0] != "created task without OIDC audience" {
			t.Errorf("unexpected logged messages: %v", logger.msgs)
		}
	})
}
