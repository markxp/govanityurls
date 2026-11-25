package oauth2

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// oauthState documents the wire format of the signed OAuth2 state token:
// "<nonce>.<redirectB64>.<signature>".
//   - <nonce> is a 32-character hex-encoded string of 16 cryptographically random bytes
//     providing request uniqueness and login-CSRF protection.
//   - <redirectB64> is the URL-safe raw base64 encoded landing path originally requested.
//   - <signature> is the hex-encoded HMAC-SHA256 digest of "<nonce>:<redirectB64>"
//     signed with the shared StateSecret.
type oauthState struct {
	nonce       string
	redirectB64 string
	signature   string
}

type stateSigner struct {
	secret []byte
}

func (s stateSigner) generate(redirect string) string {
	nonceBytes := make([]byte, 16)
	// Go 1.24+ crypto/rand.Read never returns an error.
	_, _ = rand.Read(nonceBytes)
	nonce := hex.EncodeToString(nonceBytes)

	redirectB64 := base64.RawURLEncoding.EncodeToString([]byte(redirect))

	h := hmac.New(sha256.New, s.secret)
	// Sign both nonce and redirectB64 together so signatures cannot be reused across redirects.
	h.Write([]byte(nonce + ":" + redirectB64))
	signature := hex.EncodeToString(h.Sum(nil))

	return nonce + "." + redirectB64 + "." + signature
}

func (s stateSigner) verify(state string) (string, bool) {
	parts := strings.Split(state, ".")
	if len(parts) != 3 {
		return "", false
	}
	nonce, redirectB64, signature := parts[0], parts[1], parts[2]

	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(nonce + ":" + redirectB64))
	expectedSignature := hex.EncodeToString(h.Sum(nil))

	if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
		return "", false
	}

	redirectBytes, err := base64.RawURLEncoding.DecodeString(redirectB64)
	if err != nil {
		return "", false
	}
	return string(redirectBytes), true
}

func sanitizeRedirectPath(redirect, fallback string) string {
	if redirect != "" && strings.HasPrefix(redirect, "/") && !strings.HasPrefix(redirect, "//") {
		return redirect
	}
	return fallback
}
