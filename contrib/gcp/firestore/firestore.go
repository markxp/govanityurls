// Package firestore provides a [storage.Storage] implementation backed by Google Cloud Firestore.
package firestore

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"

	cloudfr "cloud.google.com/go/firestore"
	"github.com/markxp/govanityurls/storage"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/api/iterator"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var tracer = otel.Tracer("github.com/markxp/govanityurls/contrib/gcp/firestore")

var _ storage.Storage = (*store)(nil)

type store struct {
	client     *cloudfr.Client
	collection string
}

// NewStorage creates a Google Cloud Firestore-backed [storage.Storage] targeting
// collection. Module paths are stored using URL-escaped document IDs (with
// leading "/" stripped). It returns an error if client is nil or collection is
// empty/whitespace.
func NewStorage(client *cloudfr.Client, collection string) (storage.Storage, error) {
	if client == nil {
		return nil, errors.New("firestore: client must not be nil")
	}
	collection = strings.TrimSpace(collection)
	if collection == "" {
		return nil, errors.New("firestore: collection must not be empty")
	}
	return &store{
		client:     client,
		collection: collection,
	}, nil
}

func (s *store) Get(ctx context.Context, path string) (*storage.RepoConfig, error) {
	ctx, span := tracer.Start(ctx, "firestore.Get")
	defer span.End()

	encoded := encodePath(path)
	doc, err := s.client.Collection(s.collection).Doc(encoded).Get(ctx)
	if status.Code(err) == grpccodes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var config storage.RepoConfig
	if err := doc.DataTo(&config); err != nil {
		return nil, err
	}
	return &config, nil
}

func (s *store) Set(ctx context.Context, path string, config *storage.RepoConfig) error {
	ctx, span := tracer.Start(ctx, "firestore.Set")
	defer span.End()

	encoded := encodePath(path)
	_, err := s.client.Collection(s.collection).Doc(encoded).Set(ctx, config)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.AddEvent("failed to set document", trace.WithAttributes(attribute.String("document.id", encoded)))
	}
	return err
}

func (s *store) ListAll(ctx context.Context) ([]string, error) {
	ctx, span := tracer.Start(ctx, "firestore.ListAll")
	defer span.End()

	var paths []string
	iter := s.client.Collection(s.collection).Documents(ctx)
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		rp, err := decodePath(doc.Ref.ID)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			slog.LogAttrs(ctx, slog.LevelError, "failed to decode URL path", slog.String("encoded_path", doc.Ref.ID), slog.String("error", err.Error()))
		} else {
			paths = append(paths, rp)
		}
	}
	span.AddEvent("retrieve paths", trace.WithAttributes(attribute.StringSlice("retrieved_ids", paths)))
	return paths, nil
}

func (s *store) Delete(ctx context.Context, path string) error {
	ctx, span := tracer.Start(ctx, "firestore.Delete")
	defer span.End()

	encoded := encodePath(path)
	_, err := s.client.Collection(s.collection).Doc(encoded).Delete(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.AddEvent("failed to delete document", trace.WithAttributes(attribute.String("document.id", encoded)))
	}
	return err
}

func (s *store) Close(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "firestore.Close")
	defer span.End()
	return s.client.Close()
}

func encodePath(path string) string {
	return url.PathEscape(strings.TrimPrefix(path, "/"))
}

func decodePath(encodedPath string) (string, error) {
	p, err := url.PathUnescape(encodedPath)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p, nil
}
