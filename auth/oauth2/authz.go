package oauth2

import (
	"strings"

	"cloud.google.com/go/auth/credentials/idtoken"
)

func payloadSubject(payload *idtoken.Payload) string {
	if payload == nil {
		return ""
	}
	return payload.Subject
}

func (a *authenticator) isAuthorized(payload *idtoken.Payload) bool {
	if a.opts.AuthCheck != nil {
		return a.opts.AuthCheck(payload)
	}

	if payload == nil {
		return false
	}

	// Fail closed if no emails, domains, or custom AuthCheck are configured.
	if len(a.opts.AllowedEmails) == 0 && len(a.opts.AllowedDomains) == 0 {
		return false
	}

	rawEmail, _ := payload.Claims["email"].(string)
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" {
		return false
	}

	if len(a.opts.AllowedEmails) > 0 && a.opts.AllowedEmails[email] {
		return true
	}

	if len(a.opts.AllowedDomains) > 0 {
		if idx := strings.LastIndex(email, "@"); idx != -1 {
			domain := email[idx+1:]
			if a.opts.AllowedDomains[domain] {
				return true
			}
		}
	}

	return false
}
