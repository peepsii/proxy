package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// startProxy runs an authenticated proxy and returns its URL with credentials.
func startProxy(t *testing.T) *url.URL {
	t.Helper()

	users := []User{{Username: "alice", Password: "secret"}}
	srv := httptest.NewServer(basicAuth(users, "proxy")(NewProxy()))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("alice", "secret")
	return u
}

func TestHTTPForwarding(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Proxy-Authorization"); got != "" {
			t.Errorf("Proxy-Authorization leaked to upstream: %q", got)
		}
		if got := r.Header.Get("X-Custom"); got != "kept" {
			t.Errorf("X-Custom = %q, want %q", got, "kept")
		}
		if got := r.Header.Get("X-Hop"); got != "" {
			t.Errorf("header listed in Connection was forwarded: %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(r.Method + " " + r.URL.Path + " " + string(body)))
	}))
	defer upstream.Close()

	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(startProxy(t))},
		Timeout:   5 * time.Second,
	}

	req, err := http.NewRequest(http.MethodPost, upstream.URL+"/hello", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Custom", "kept")
	req.Header.Set("X-Hop", "dropped")
	req.Header.Set("Connection", "X-Hop")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}
	if resp.Header.Get("X-Upstream") != "yes" {
		t.Error("upstream response header not copied")
	}
	if got, want := string(body), "POST /hello payload"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestHTTPRequiresAuthentication(t *testing.T) {
	proxyURL := startProxy(t)
	proxyURL.User = nil

	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   5 * time.Second,
	}

	resp, err := client.Get("http://example.invalid/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusProxyAuthRequired {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusProxyAuthRequired)
	}
}

func TestRelativeURLRejected(t *testing.T) {
	rec := httptest.NewRecorder()
	NewProxy().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestUpstreamUnreachable(t *testing.T) {
	// Grab a free port and close it so that nothing listens on it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	rec := httptest.NewRecorder()
	NewProxy().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://"+addr+"/", nil))

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
}

func TestHTTPSTunneling(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secure"))
	}))
	defer upstream.Close()

	transport := upstream.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(startProxy(t))
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	resp, err := client.Get(upstream.URL)
	if err != nil {
		t.Fatalf("HTTPS request through proxy: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if string(body) != "secure" {
		t.Errorf("body = %q, want %q", body, "secure")
	}
}

func TestConnectErrors(t *testing.T) {
	proxyURL := startProxy(t)

	tests := []struct {
		name       string
		target     string
		wantStatus int
	}{
		{name: "missing port", target: "example.com", wantStatus: http.StatusBadRequest},
		{name: "unreachable", target: "127.0.0.1:1", wantStatus: http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := net.Dial("tcp", proxyURL.Host)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

			_, err = io.WriteString(conn, "CONNECT "+tt.target+" HTTP/1.1\r\n"+
				"Host: "+tt.target+"\r\n"+
				"Proxy-Authorization: "+basicHeader("alice", "secret")+"\r\n\r\n")
			if err != nil {
				t.Fatal(err)
			}

			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
		})
	}
}

func TestRemoveHopHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Connection", "close, X-Foo")
	h.Set("X-Foo", "1")
	h.Set("Proxy-Authorization", "secret")
	h.Set("Keep-Alive", "timeout=5")
	h.Set("Content-Type", "text/plain")

	removeHopHeaders(h)

	for _, name := range []string{"Connection", "X-Foo", "Proxy-Authorization", "Keep-Alive"} {
		if h.Get(name) != "" {
			t.Errorf("%s should have been removed", name)
		}
	}
	if h.Get("Content-Type") != "text/plain" {
		t.Error("Content-Type should have been kept")
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")

	if got := clientIP(req); got != "192.0.2.1" {
		t.Errorf("clientIP = %q, want %q", got, "192.0.2.1")
	}

	req.RemoteAddr = "not-an-address"
	if got := clientIP(req); got != "not-an-address" {
		t.Errorf("clientIP = %q, want raw RemoteAddr", got)
	}
}
