// Package oidc provides HTTP middleware for validating Google OIDC Bearer
// tokens (such as outbound Cloud Tasks HTTP requests).
package oidc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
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

var (
	errMissingToken      = errors.New("missing or malformed bearer token")
	errInvalidIssuer     = errors.New("invalid oidc token issuer")
	errUnauthorizedEmail = errors.New("token email is not authorized")
	errMissingAudience   = errors.New("oidc audience is not configured")
)

type validator struct {
	audience      string
	allowedEmails []string
	logger        AttrLogger
	validateJWT   func(ctx context.Context, token, audience string) (*idtoken.Payload, error)
}

// Option configures the OIDC middleware.
type Option func(*validator)

// WithLogger sets a custom AttrLogger (ignored if nil; defaults to slog.Default()).
func WithLogger(logger AttrLogger) Option {
	return func(v *validator) {
		if logger != nil {
			v.logger = logger
		}
	}
}

// WithJWTValidator overrides the JWT validation function used to verify Bearer
// tokens against audience (defaults to idtoken.Validate; primarily intended for
// testing and ignored if nil).
func WithJWTValidator(fn func(ctx context.Context, token, audience string) (*idtoken.Payload, error)) Option {
	return func(v *validator) {
		if fn != nil {
			v.validateJWT = fn
		}
	}
}

func newValidator(audience string, allowedEmails []string, opts ...Option) *validator {
	var normalizedEmails []string
	for _, email := range allowedEmails {
		if trimmed := strings.TrimSpace(email); trimmed != "" {
			normalizedEmails = append(normalizedEmails, trimmed)
		}
	}

	v := &validator{
		audience:      strings.TrimSpace(audience),
		allowedEmails: normalizedEmails,
		logger:        slog.Default(),
		validateJWT:   idtoken.Validate,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}
	return v
}

// New returns an HTTP middleware that validates "Authorization: Bearer <token>"
// Google OIDC ID tokens against audience and allowedEmails.
//
// Requests fail closed with 401 Unauthorized when audience or allowedEmails is
// empty/whitespace, the Bearer token is missing or fails signature validation,
// the issuer is not Google ("https://accounts.google.com" or "accounts.google.com"),
// or the token lacks a verified email in allowedEmails.
func New(audience string, allowedEmails []string, opts ...Option) Middleware {
	return newValidator(audience, allowedEmails, opts...).middleware
}

func (v *validator) validateRequest(r *http.Request) (*idtoken.Payload, error) {
	if v.audience == "" {
		return nil, errMissingAudience
	}

	authHeader := r.Header.Get("Authorization")
	if len(authHeader) <= 7 || !strings.EqualFold(authHeader[:7], "Bearer ") {
		return nil, errMissingToken
	}
	token := strings.TrimSpace(authHeader[7:])
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return nil, errMissingToken
	}

	payload, err := v.validateJWT(r.Context(), token, v.audience)
	if err != nil {
		return nil, err
	}
	if payload == nil || (payload.Issuer != "https://accounts.google.com" && payload.Issuer != "accounts.google.com") {
		return nil, errInvalidIssuer
	}

	email, _ := payload.Claims["email"].(string)
	emailVerified, _ := payload.Claims["email_verified"].(bool)
	if email == "" || !emailVerified || !slices.Contains(v.allowedEmails, email) {
		return nil, errUnauthorizedEmail
	}

	return payload, nil
}

func (v *validator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := v.validateRequest(r); err != nil {
			v.logger.LogAttrs(r.Context(), slog.LevelWarn, "OIDC token validation failed", slog.String("error", err.Error()))
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
