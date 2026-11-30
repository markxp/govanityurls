package oauth2

import (
	"context"
	"log/slog"
	"strings"

	"cloud.google.com/go/auth/credentials/idtoken"
	"golang.org/x/oauth2"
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

// options contains the configuration for the OAuth2 middleware and handlers.
type options struct {
	AllowedEmails  map[string]bool
	AllowedDomains map[string]bool
	AuthCheck      func(payload *idtoken.Payload) bool
	CookieName     string
	SecureCookie   bool
	StateSecret    []byte
	Logger         AttrLogger
	validateJWT    func(ctx context.Context, token, audience string) (*idtoken.Payload, error)
	exchange       func(ctx context.Context, code string) (*oauth2.Token, error)
}

// Option configures the OAuth2 middleware and handlers.
type Option func(*options)

// WithAllowedEmails restricts access to the specified email addresses.
// Addresses are normalized with strings.TrimSpace and strings.ToLower; empty
// entries are ignored. Overwrites any previous email allowlist.
func WithAllowedEmails(emails []string) Option {
	return func(o *options) {
		o.AllowedEmails = make(map[string]bool, len(emails))
		for _, e := range emails {
			if normalized := strings.ToLower(strings.TrimSpace(e)); normalized != "" {
				o.AllowedEmails[normalized] = true
			}
		}
	}
}

// WithAllowedDomains restricts access to email addresses whose domain matches
// one of domains. Domains are normalized with strings.TrimSpace and
// strings.ToLower; empty entries are ignored. Overwrites any previous domain
// allowlist.
func WithAllowedDomains(domains []string) Option {
	return func(o *options) {
		o.AllowedDomains = make(map[string]bool, len(domains))
		for _, d := range domains {
			if normalized := strings.ToLower(strings.TrimSpace(d)); normalized != "" {
				o.AllowedDomains[normalized] = true
			}
		}
	}
}

// WithAuthCheck configures a custom production authorization callback.
//
// When set, it overrides WithAllowedEmails and WithAllowedDomains so callers can
// enforce policies on additional OIDC claims (such as Google Workspace hosted
// domain "hd", "email_verified", or custom group/role claims).
func WithAuthCheck(check func(payload *idtoken.Payload) bool) Option {
	return func(o *options) {
		o.AuthCheck = check
	}
}

// WithCookieName overrides the session cookie name (defaults to "session";
// ignored if empty). The temporary CSRF state cookie always uses "oauth_state".
func WithCookieName(name string) Option {
	return func(o *options) {
		if name != "" {
			o.CookieName = name
		}
	}
}

// WithSecureCookie forces the Secure attribute on both the CSRF state cookie
// and the session cookie. When false (the default), Secure is enabled
// automatically for HTTPS URLs and requests carrying X-Forwarded-Proto: https.
func WithSecureCookie(secure bool) Option {
	return func(o *options) {
		o.SecureCookie = secure
	}
}

// WithLogger configures a custom AttrLogger (ignored if nil; defaults to slog.Default()).
func WithLogger(logger AttrLogger) Option {
	return func(o *options) {
		if logger != nil {
			o.Logger = logger
		}
	}
}

// WithJWTValidator overrides the default Google idtoken.Validate verifier.
// Useful when integrating custom or non-Google OIDC providers or mocking ID
// token verification in tests (ignored if nil).
func WithJWTValidator(validator func(ctx context.Context, token, audience string) (*idtoken.Payload, error)) Option {
	return func(o *options) {
		if validator != nil {
			o.validateJWT = validator
		}
	}
}

// withTokenExchanger overrides OAuth2 code exchange for unit testing.
func withTokenExchanger(exchanger func(ctx context.Context, code string) (*oauth2.Token, error)) Option {
	return func(o *options) {
		if exchanger != nil {
			o.exchange = exchanger
		}
	}
}
