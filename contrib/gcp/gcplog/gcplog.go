// Package gcplog provides a structured log/slog handler that correlates logs
// with Google Cloud Trace spans.
package gcplog

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// traceHandler wraps a slog.Handler to inject GCP Cloud Logging trace correlation fields.
type traceHandler struct {
	slog.Handler
	projectID string
}

func (h *traceHandler) Handle(ctx context.Context, r slog.Record) error {
	spanContext := trace.SpanContextFromContext(ctx)
	if spanContext.IsValid() {
		if h.projectID != "" {
			r.AddAttrs(slog.String("logging.googleapis.com/trace", fmt.Sprintf("projects/%s/traces/%s", h.projectID, spanContext.TraceID().String())))
		} else {
			r.AddAttrs(slog.String("logging.googleapis.com/trace", spanContext.TraceID().String()))
		}
		r.AddAttrs(slog.String("logging.googleapis.com/spanId", spanContext.SpanID().String()))
		r.AddAttrs(slog.Bool("logging.googleapis.com/trace_sampled", spanContext.IsSampled()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithAttrs(attrs), projectID: h.projectID}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithGroup(name), projectID: h.projectID}
}

// New creates a JSON slog.Logger targeting Google Cloud Logging structured trace correlation.
func New(w io.Writer, projectID string, level slog.Leveler) *slog.Logger {
	jsonHandler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
	})
	return slog.New(&traceHandler{
		Handler:   jsonHandler,
		projectID: projectID,
	})
}
