// Package oauth2 provides Google OAuth2/OIDC login, callback, and session
// authentication middleware for protecting administrative HTTP endpoints.
package oauth2

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"cloud.google.com/go/auth/credentials/idtoken"
	"golang.org/x/oauth2"
)

const (
	defaultSessionCookieName = "session"
	stateCookieName          = "oauth_state"
)

// Middleware is an HTTP middleware function.
type Middleware = func(http.Handler) http.Handler

type authenticator struct {
	oauthConfig        *oauth2.Config
	opts               *options
	signer             stateSigner
	loginPath          string
	defaultLandingPath string
}

// New creates an OAuth2/OIDC authentication middleware together with login and
// callback HTTP handlers:
//   - m authenticates incoming requests via an "Authorization: Bearer <token>"
//     header or signed-in ID token session cookie (defaulting to "session",
//     overridable with WithCookieName), validates the ID token against
//     oauthConfig.ClientID, and checks authorization via WithAuthCheck or
//     WithAllowedEmails / WithAllowedDomains (failing closed with 403 Forbidden
//     if no authorization rule matches or no allowlist is configured).
//     Unauthenticated GET requests redirect to loginPath with a "?redirect="
//     query parameter; non-GET requests receive 401 Unauthorized.
//   - login initiates the OAuth2 Authorization Code flow, storing an HMAC-signed
//     CSRF state token in a 5-minute HttpOnly cookie ("oauth_state") and
//     redirecting to oauthConfig.AuthCodeURL.
//   - callback verifies the "oauth_state" cookie and query parameter, exchanges
//     the authorization code for an ID token, authorizes the user, sets a 24-hour
//     HttpOnly session cookie, and redirects to the validated original path or
//     defaultLandingPath.
//
// stateSecret must be a non-empty cryptographically secure key (ideally at
// least 32 bytes) shared across all serving instances so login and callback
// requests can be verified across instances. New panics if oauthConfig is nil or
// stateSecret is empty.
func New(oauthConfig *oauth2.Config, stateSecret []byte, loginPath, defaultLandingPath string, opts ...Option) (m Middleware, login http.Handler, callback http.Handler) {
	if oauthConfig == nil {
		panic("oauth2: oauthConfig must not be nil")
	}
	if len(stateSecret) == 0 {
		panic("oauth2: stateSecret must not be empty")
	}

	o := &options{
		CookieName:  defaultSessionCookieName,
		StateSecret: stateSecret,
		Logger:      slog.Default(),
		validateJWT: idtoken.Validate,
		exchange: func(ctx context.Context, code string) (*oauth2.Token, error) {
			return oauthConfig.Exchange(ctx, code)
		},
	}

	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}

	a := &authenticator{
		oauthConfig:        oauthConfig,
		opts:               o,
		signer:             stateSigner{secret: o.StateSecret},
		loginPath:          loginPath,
		defaultLandingPath: defaultLandingPath,
	}

	return a.middleware, http.HandlerFunc(a.handleLogin), http.HandlerFunc(a.handleCallback)
}

func (a *authenticator) isSecureRequest(r *http.Request) bool {
	return a.opts.SecureCookie || r.URL.Scheme == "https" || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (a *authenticator) redirectOrUnauthorized(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		loginRedirect := a.loginPath
		if r.URL.Path != "" {
			loginRedirect += "?redirect=" + url.QueryEscape(r.URL.Path)
		}
		http.Redirect(w, r, loginRedirect, http.StatusTemporaryRedirect)
		return
	}
	http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
}

func (a *authenticator) handleLogin(w http.ResponseWriter, r *http.Request) {
	redirect := r.URL.Query().Get("redirect")
	state := a.signer.generate(redirect)

	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/",
		MaxAge:   300, // 5 minutes
		HttpOnly: true,
		Secure:   a.isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, a.oauthConfig.AuthCodeURL(state), http.StatusTemporaryRedirect)
}

func (a *authenticator) handleCallback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(stateCookieName)
	if err != nil || cookie.Value == "" {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelWarn, "OAuth callback failed: state cookie missing")
		http.Error(w, "State invalid or expired", http.StatusBadRequest)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:   stateCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})

	redirect, ok := a.signer.verify(cookie.Value)
	if !ok {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelWarn, "OAuth callback failed: cookie state signature invalid")
		http.Error(w, "State invalid or expired", http.StatusBadRequest)
		return
	}

	if r.FormValue("state") != cookie.Value {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelWarn, "OAuth callback failed: state parameter mismatch")
		http.Error(w, "State invalid or expired", http.StatusBadRequest)
		return
	}

	code := r.FormValue("code")
	if code == "" {
		http.Error(w, "CodeloginFn is missing", http.StatusBadRequest)
		return
	}

	token, err := a.opts.exchange(r.Context(), code)
	if err != nil {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelError, "OAuth code exchange failed", slog.String("error", err.Error()))
		http.Error(w, "Code exchange failed", http.StatusInternalServerError)
		return
	}

	idTokenRaw, ok := token.Extra("id_token").(string)
	if !ok || idTokenRaw == "" {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelError, "OAuth token response missing id_token")
		http.Error(w, "Missing ID token in exchange", http.StatusInternalServerError)
		return
	}

	payload, err := a.opts.validateJWT(r.Context(), idTokenRaw, a.oauthConfig.ClientID)
	if err != nil {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelError, "OAuth callback token validation failed", slog.String("error", err.Error()))
		http.Error(w, "Invalid ID token", http.StatusUnauthorized)
		return
	}

	if !a.isAuthorized(payload) {
		a.opts.Logger.LogAttrs(r.Context(), slog.LevelWarn, "OAuth access denied during callback: unauthorized identity", slog.String("sub", payloadSubject(payload)))
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     a.opts.CookieName,
		Value:    idTokenRaw,
		Path:     "/",
		MaxAge:   3600 * 24, // 24 hours
		HttpOnly: true,
		Secure:   a.isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, sanitizeRedirectPath(redirect, a.defaultLandingPath), http.StatusSeeOther)
}

func (a *authenticator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var tokenStr string
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
		}

		isCookieSession := false
		if tokenStr == "" {
			cookie, err := r.Cookie(a.opts.CookieName)
			if err == nil && cookie.Value != "" {
				tokenStr = cookie.Value
				isCookieSession = true
			}
		}

		if tokenStr == "" {
			a.redirectOrUnauthorized(w, r)
			return
		}

		payload, err := a.opts.validateJWT(r.Context(), tokenStr, a.oauthConfig.ClientID)
		if err != nil {
			a.opts.Logger.LogAttrs(r.Context(), slog.LevelInfo, "OAuth token validation failed", slog.String("error", err.Error()), slog.String("path", r.URL.Path))
			if isCookieSession {
				http.SetCookie(w, &http.Cookie{
					Name:   a.opts.CookieName,
					Value:  "",
					Path:   "/",
					MaxAge: -1,
				})
			}
			a.redirectOrUnauthorized(w, r)
			return
		}

		if !a.isAuthorized(payload) {
			a.opts.Logger.LogAttrs(r.Context(), slog.LevelWarn, "OAuth access denied: unauthorized identity", slog.String("sub", payloadSubject(payload)))
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}
