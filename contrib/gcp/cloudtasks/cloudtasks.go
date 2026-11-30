// Package cloudtasks provides a [govanityurls.TaskSubmitter] implementation backed by Google Cloud Tasks.
package cloudtasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	gcloudtasks "cloud.google.com/go/cloudtasks/apiv2"
	taskspb "cloud.google.com/go/cloudtasks/apiv2/cloudtaskspb"
	"github.com/markxp/govanityurls"
)

type submitter struct {
	client              *gcloudtasks.Client
	queuePath           string
	targetURL           string
	serviceAccountEmail string
	audience            string
	logger              govanityurls.AttrLogger
}

var _ govanityurls.TaskSubmitter = (*submitter)(nil)

// Option configures a Cloud Tasks [govanityurls.TaskSubmitter].
type Option func(*submitter)

// WithAudience overrides the OIDC token audience stamped on enqueued Cloud Tasks HTTP requests.
// Defaults to targetURL when omitted or empty.
func WithAudience(audience string) Option {
	return func(s *submitter) {
		s.audience = strings.TrimSpace(audience)
	}
}

// WithLogger configures an AttrLogger for task submission diagnostics (ignored if nil).
func WithLogger(logger govanityurls.AttrLogger) Option {
	return func(s *submitter) {
		if logger != nil {
			s.logger = logger
		}
	}
}

// NewSubmitter creates a [govanityurls.TaskSubmitter] that enqueues JSON POST
// requests to queuePath targeting targetURL.
//
// When serviceAccountEmail is non-empty, each Cloud Task attaches a Google OIDC
// token stamped for the configured audience (defaulting to targetURL unless
// overridden via [WithAudience]); when empty, tasks are enqueued without an OIDC
// Authorization header. NewSubmitter returns an error if client is nil or
// queuePath or targetURL is empty/whitespace.
func NewSubmitter(client *gcloudtasks.Client, queuePath, targetURL, serviceAccountEmail string, opts ...Option) (govanityurls.TaskSubmitter, error) {
	if client == nil {
		return nil, errors.New("cloudtasks: client must not be nil")
	}
	queuePath = strings.TrimSpace(queuePath)
	if queuePath == "" {
		return nil, errors.New("cloudtasks: queuePath must not be empty")
	}
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return nil, errors.New("cloudtasks: targetURL must not be empty")
	}

	s := &submitter{
		client:              client,
		queuePath:           queuePath,
		targetURL:           targetURL,
		serviceAccountEmail: strings.TrimSpace(serviceAccountEmail),
		logger:              slog.Default(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

func (s *submitter) CreateTask(ctx context.Context, payload *govanityurls.WriteConfigPayload) error {
	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	audience := s.audience
	if audience == "" {
		audience = s.targetURL
	}

	httpReq := &taskspb.HttpRequest{
		HttpMethod: taskspb.HttpMethod_POST,
		Url:        s.targetURL,
		Body:       jsonPayload,
		Headers:    map[string]string{"Content-Type": "application/json"},
	}

	if s.serviceAccountEmail == "" {
		s.logger.LogAttrs(ctx, slog.LevelInfo, "created task without OIDC audience", slog.String("audience", audience))
	} else {
		httpReq.AuthorizationHeader = &taskspb.HttpRequest_OidcToken{
			OidcToken: &taskspb.OidcToken{
				ServiceAccountEmail: s.serviceAccountEmail,
				Audience:            audience,
			},
		}
	}

	req := &taskspb.CreateTaskRequest{
		Parent: s.queuePath,
		Task: &taskspb.Task{
			MessageType: &taskspb.Task_HttpRequest{
				HttpRequest: httpReq,
			},
		},
	}

	if _, err := s.client.CreateTask(ctx, req); err != nil {
		return fmt.Errorf("failed to create task: %w", err)
	}
	return nil
}

func (s *submitter) Close(ctx context.Context) error {
	_ = ctx
	return s.client.Close()
}
