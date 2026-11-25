package govanityurls

import (
	"context"

	"github.com/markxp/govanityurls/storage"
)

// WriteConfigPayload defines the payload submitted for asynchronous repository registration.
type WriteConfigPayload struct {
	Path   string              `json:"path"`
	Config *storage.RepoConfig `json:"config"`
}

// TaskSubmitter abstracts asynchronous write-back of repository configurations.
type TaskSubmitter interface {
	CreateTask(ctx context.Context, payload *WriteConfigPayload) error
	Close(ctx context.Context) error
}
