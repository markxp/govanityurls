// Package iap provides HTTP middleware for validating Google Cloud
// Identity-Aware Proxy (IAP) JWT assertions.
package iap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"cloud.google.com/go/auth/credentials/idtoken"
)

// AttrLogger defines the structured logging contract required by this package.
//
// It intentionally exposes LogAttrs instead of Printf-style or untyped ...any
// methods so every log call carries a context.Context (for trace correlation),
// an explicit slog.Level severity, and strictly typed slog.Attr key-value pairs
// with no ambiguous arguments. WithGroup supports scoped attribute grouping.
//
// Any standard *slog.Logger (or compatible log/slog implementation providing
// LogAttrs and WithGroup) satisfies AttrLogger directly.
type AttrLogger interface {
	LogAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr)
	WithGroup(name string) *slog.Logger
}

// Middleware is an HTTP middleware function.
type Middleware = func(http.Handler) http.Handler

// Option configures the IAP middleware.
type Option func(*validator)

// WithLogger sets a custom AttrLogger (ignored if nil; defaults to slog.Default()).
func WithLogger(logger AttrLogger) Option {
	return func(v *validator) {
		if logger != nil {
			v.logger = logger
		}
	}
}

// WithJWTValidator overrides the JWT validation function used to verify
// "x-goog-iap-jwt-assertion" tokens against audience (defaults to idtoken.Validate;
// primarily intended for testing and ignored if nil).
func WithJWTValidator(fn func(ctx context.Context, token, audience string) (*idtoken.Payload, error)) Option {
	return func(v *validator) {
		if fn != nil {
			v.validateJWT = fn
		}
	}
}

type validator struct {
	audience    string
	logger      AttrLogger
	validateJWT func(ctx context.Context, token, audience string) (*idtoken.Payload, error)
}

const iapHeader = "x-goog-iap-jwt-assertion"

var (
	errHeaderNotExist  = errors.New("x-goog-iap-jwt-assertion header is not present")
	errMissingAudience = errors.New("iap audience is not configured")
)

// New returns an HTTP middleware that verifies the "x-goog-iap-jwt-assertion"
// request header against the expected IAP audience using idtoken.Validate
// (overridable via WithJWTValidator).
//
// Requests fail closed with 401 Unauthorized when the assertion header is
// missing, audience is empty/whitespace, or JWT validation returns an error.
func New(audience string, opts ...Option) Middleware {
	v := &validator{
		audience:    strings.TrimSpace(audience),
		logger:      slog.Default(),
		validateJWT: idtoken.Validate,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}
	return v.middleware
}

func (v *validator) validate(r *http.Request) (*idtoken.Payload, error) {
	iapJWT := r.Header.Get(iapHeader)
	if iapJWT == "" {
		return nil, errHeaderNotExist
	}
	if v.audience == "" {
		return nil, errMissingAudience
	}
	return v.validateJWT(r.Context(), iapJWT, v.audience)
}

func (v *validator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := v.validate(r); err != nil {
			switch {
			case errors.Is(err, errHeaderNotExist):
				v.logger.LogAttrs(r.Context(), slog.LevelInfo, "IAP header is not present")
			case errors.Is(err, errMissingAudience):
				v.logger.LogAttrs(r.Context(), slog.LevelWarn, "IAP audience is not configured")
			default:
				v.logger.LogAttrs(r.Context(), slog.LevelInfo, fmt.Sprintf("Failed to validate IAP token: %v. JWT=%s", err.Error(), r.Header.Get(iapHeader)), slog.String("error", err.Error()))
			}
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
