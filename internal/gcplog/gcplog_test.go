package gcplog

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestNew(t *testing.T) {
	t.Run("logs without trace context", func(t *testing.T) {
		var buf bytes.Buffer
		logger := New(&buf, "my-project", slog.LevelInfo)
		logger.LogAttrs(context.Background(), slog.LevelInfo, "plain message", slog.String("k", "v"))

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if entry["msg"] != "plain message" || entry["k"] != "v" {
			t.Errorf("unexpected log fields: %v", entry)
		}
		if _, ok := entry["logging.googleapis.com/trace"]; ok {
			t.Errorf("did not expect trace field without active span, got %v", entry["logging.googleapis.com/trace"])
		}
	})

	t.Run("injects GCP trace fields from active span context", func(t *testing.T) {
		var buf bytes.Buffer
		logger := New(&buf, "my-project", slog.LevelInfo)

		traceID, err := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
		if err != nil {
			t.Fatal(err)
		}
		spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
		if err != nil {
			t.Fatal(err)
		}
		sc := trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    traceID,
			SpanID:     spanID,
			TraceFlags: trace.FlagsSampled,
		})
		ctx := trace.ContextWithSpanContext(context.Background(), sc)

		logger.LogAttrs(ctx, slog.LevelWarn, "traced message")

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if want := "projects/my-project/traces/4bf92f3577b34da6a3ce929d0e0e4736"; entry["logging.googleapis.com/trace"] != want {
			t.Errorf("trace = %v, want %q", entry["logging.googleapis.com/trace"], want)
		}
		if entry["logging.googleapis.com/spanId"] != "00f067aa0ba902b7" {
			t.Errorf("spanId = %v, want 00f067aa0ba902b7", entry["logging.googleapis.com/spanId"])
		}
		if entry["logging.googleapis.com/trace_sampled"] != true {
			t.Errorf("trace_sampled = %v, want true", entry["logging.googleapis.com/trace_sampled"])
		}
	})
}
