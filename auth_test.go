package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func basicHeader(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

func TestParseProxyAuthorization(t *testing.T) {
	tests := []struct {
		name         string
		header       string
		wantUser     string
		wantPassword string
		wantOK       bool
	}{
		{name: "valid", header: basicHeader("alice", "secret"), wantUser: "alice", wantPassword: "secret", wantOK: true},
		{name: "password with colon", header: basicHeader("alice", "a:b"), wantUser: "alice", wantPassword: "a:b", wantOK: true},
		{name: "lowercase scheme", header: "basic " + base64.StdEncoding.EncodeToString([]byte("a:b")), wantUser: "a", wantPassword: "b", wantOK: true},
		{name: "empty", header: ""},
		{name: "wrong scheme", header: "Bearer abc"},
		{name: "invalid base64", header: "Basic !!!"},
		{name: "missing colon", header: "Basic " + base64.StdEncoding.EncodeToString([]byte("alice"))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, password, ok := parseProxyAuthorization(tt.header)
			if ok != tt.wantOK || user != tt.wantUser || password != tt.wantPassword {
				t.Errorf("parseProxyAuthorization(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tt.header, user, password, ok, tt.wantUser, tt.wantPassword, tt.wantOK)
			}
		})
	}
}

func TestBasicAuth(t *testing.T) {
	users := []User{
		{Username: "alice", Password: "secret"},
		{Username: "bob", Password: "hunter2"},
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := basicAuth(users, "proxy")(next)

	tests := []struct {
		name       string
		header     string
		wantStatus int
	}{
		{name: "first user", header: basicHeader("alice", "secret"), wantStatus: http.StatusNoContent},
		{name: "second user", header: basicHeader("bob", "hunter2"), wantStatus: http.StatusNoContent},
		{name: "no header", wantStatus: http.StatusProxyAuthRequired},
		{name: "wrong password", header: basicHeader("alice", "wrong"), wantStatus: http.StatusProxyAuthRequired},
		{name: "mixed credentials", header: basicHeader("alice", "hunter2"), wantStatus: http.StatusProxyAuthRequired},
		{name: "malformed", header: "Basic !!!", wantStatus: http.StatusProxyAuthRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			if tt.header != "" {
				req.Header.Set("Proxy-Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusProxyAuthRequired {
				if got := rec.Header().Get("Proxy-Authenticate"); got != `Basic realm="proxy"` {
					t.Errorf("Proxy-Authenticate = %q", got)
				}
			}
		})
	}
}
