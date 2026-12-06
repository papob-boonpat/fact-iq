package httpapi

import (
	"net/http"
	"strings"
	"time"
)

const sessionCookieName = "factiq_session"

// SessionCookie configures the cookie that carries a browser's access token.
type SessionCookie struct {
	// Secure limits the cookie to HTTPS. It also adds the __Host- name prefix,
	// so that other hosts, including sibling subdomains, cannot plant it.
	Secure bool
	// TTL is how long the browser keeps the cookie; use the token lifetime.
	TTL time.Duration
}

func (c SessionCookie) name() string {
	if c.Secure {
		return "__Host-" + sessionCookieName
	}
	return sessionCookieName
}

// set stores token in the browser, out of reach of page scripts.
func (c SessionCookie) set(w http.ResponseWriter, token string) {
	// A MaxAge of 0 would drop the attribute, so keep it at one second or more.
	http.SetCookie(w, c.cookie(token, max(1, int(c.TTL.Seconds()))))
}

// clear removes the cookie from the browser.
func (c SessionCookie) clear(w http.ResponseWriter) {
	http.SetCookie(w, c.cookie("", -1))
}

func (c SessionCookie) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     c.name(),
		Value:    value,
		Path:     "/", // required by the __Host- prefix
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteStrictMode,
	}
}

// token reads the access token of a request. A bearer header, for clients that
// are not browsers, takes precedence over the cookie.
func (c SessionCookie) token(r *http.Request) (string, bool) {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return token, true
	}
	cookie, err := r.Cookie(c.name())
	if err != nil {
		return "", false
	}
	return cookie.Value, true
}
