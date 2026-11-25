package iap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"cloud.google.com/go/auth/credentials/idtoken"
)

var _ AttrLogger = (*slog.Logger)(nil)

type mockLogger struct {
	loggedMsgs []string
}

func (m *mockLogger) LogAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	m.loggedMsgs = append(m.loggedMsgs, msg)
}

func (m *mockLogger) WithGroup(name string) *slog.Logger { return slog.Default() }

func TestIAPMiddleware(t *testing.T) {
	const audience = "test-audience"

	t.Run("Valid Token", func(t *testing.T) {
		logger := &mockLogger{}
		mw := New(
			audience,
			WithLogger(logger),
			WithJWTValidator(func(ctx context.Context, token, aud string) (*idtoken.Payload, error) {
				if token != "valid-token" {
					return nil, errors.New("invalid token")
				}
				if aud != audience {
					return nil, errors.New("audience mismatch")
				}
				return &idtoken.Payload{Subject: "test-user"}, nil
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/_admin", nil)
		req.Header.Set("x-goog-iap-jwt-assertion", "valid-token")

		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if !called {
			t.Error("expected handler to be called")
		}
	})

	t.Run("Missing Header", func(t *testing.T) {
		logger := &mockLogger{}
		mw := New(audience, WithLogger(logger))
		req := httptest.NewRequest(http.MethodGet, "/_admin", nil)

		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("handler should not be called")
		}))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		if len(logger.loggedMsgs) != 1 || logger.loggedMsgs[0] != "IAP header is not present" {
			t.Errorf("expected log msg 'IAP header is not present', got %v", logger.loggedMsgs)
		}
	})

	t.Run("Empty Audience Fails Closed", func(t *testing.T) {
		logger := &mockLogger{}
		validatorCalled := false
		mw := New(
			"   ",
			WithLogger(logger),
			WithJWTValidator(func(ctx context.Context, token, aud string) (*idtoken.Payload, error) {
				validatorCalled = true
				return &idtoken.Payload{Subject: "test-user"}, nil
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/_admin", nil)
		req.Header.Set("x-goog-iap-jwt-assertion", "some-token")
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("handler should not be called")
		}))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		if validatorCalled {
			t.Error("expected JWT validator not to run when audience is empty")
		}
		if len(logger.loggedMsgs) != 1 || logger.loggedMsgs[0] != "IAP audience is not configured" {
			t.Errorf("expected log msg 'IAP audience is not configured', got %v", logger.loggedMsgs)
		}
	})

	t.Run("Invalid Token Signature", func(t *testing.T) {
		logger := &mockLogger{}
		mw := New(
			audience,
			WithLogger(logger),
			WithJWTValidator(func(ctx context.Context, token, aud string) (*idtoken.Payload, error) {
				return nil, errors.New("invalid signature")
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/_admin", nil)
		req.Header.Set("x-goog-iap-jwt-assertion", "bad-token")

		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("handler should not be called")
		}))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		if len(logger.loggedMsgs) != 1 || logger.loggedMsgs[0] != "Failed to validate IAP token: invalid signature. JWT=bad-token" {
			t.Errorf("expected validation failure log msg, got %v", logger.loggedMsgs)
		}
	})

	t.Run("Nil Options Safety", func(t *testing.T) {
		mw := New(audience, WithLogger(nil), WithJWTValidator(nil), nil)
		req := httptest.NewRequest(http.MethodGet, "/_admin", nil)
		rr := httptest.NewRecorder()
		mw(http.NotFoundHandler()).ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
	})
}
