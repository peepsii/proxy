package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
)

// credential stores the SHA-256 digests of a user's credentials so they can be
// compared in constant time regardless of their length.
type credential struct {
	username [sha256.Size]byte
	password [sha256.Size]byte
}

// parseProxyAuthorization extracts the username and password from a
// "Proxy-Authorization: Basic ..." header value.
func parseProxyAuthorization(header string) (username, password string, ok bool) {
	scheme, encoded, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Basic") {
		return "", "", false
	}

	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", "", false
	}

	username, password, ok = strings.Cut(string(decoded), ":")
	if !ok {
		return "", "", false
	}
	return username, password, true
}

// basicAuth returns a middleware that requires valid proxy Basic credentials.
func basicAuth(users []User, realm string) func(http.Handler) http.Handler {
	creds := make([]credential, len(users))
	for i, u := range users {
		creds[i] = credential{
			username: sha256.Sum256([]byte(u.Username)),
			password: sha256.Sum256([]byte(u.Password)),
		}
	}

	challenge := `Basic realm="` + realm + `"`

	isValid := func(username, password string) bool {
		userHash := sha256.Sum256([]byte(username))
		passHash := sha256.Sum256([]byte(password))

		// Check every user without stopping early so that timing does not
		// reveal which (or whether a) user matched.
		valid := 0
		for _, c := range creds {
			valid |= subtle.ConstantTimeCompare(userHash[:], c.username[:]) &
				subtle.ConstantTimeCompare(passHash[:], c.password[:])
		}
		return valid == 1
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			username, password, ok := parseProxyAuthorization(r.Header.Get("Proxy-Authorization"))
			if !ok || !isValid(username, password) {
				w.Header().Set("Proxy-Authenticate", challenge)
				http.Error(w, "Proxy authentication required", http.StatusProxyAuthRequired)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
