package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/charmbracelet/log"
)

const dialTimeout = 10 * time.Second

// hopHeaders are headers that only apply to a single connection and must not
// be forwarded by a proxy (RFC 9110, section 7.6.1). Proxy-Authorization is
// in this list, so the client's proxy credentials never reach the upstream.
var hopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// Proxy is an HTTP forward proxy that also supports HTTPS through CONNECT tunnels.
type Proxy struct {
	transport http.RoundTripper
	dial      func(network, address string) (net.Conn, error)
}

// NewProxy returns a Proxy with sensible default timeouts.
func NewProxy() *Proxy {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext

	return &Proxy{
		transport: transport,
		dial:      dialer.Dial,
	}
}

// ServeHTTP dispatches CONNECT requests to the tunnel handler and forwards the others.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleTunneling(w, r)
		return
	}
	p.handleHTTP(w, r)
}

// handleTunneling handles CONNECT requests by piping raw bytes between the
// client and the requested host.
func (p *Proxy) handleTunneling(w http.ResponseWriter, r *http.Request) {
	if _, _, err := net.SplitHostPort(r.Host); err != nil {
		http.Error(w, "CONNECT target must be host:port", http.StatusBadRequest)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		return
	}

	destConn, err := p.dial("tcp", r.Host)
	if err != nil {
		log.Warn("Tunnel dial failed", "from", clientIP(r), "to", r.Host, "err", err)
		http.Error(w, "Unable to reach destination", http.StatusBadGateway)
		return
	}

	clientConn, bufrw, err := hijacker.Hijack()
	if err != nil {
		_ = destConn.Close()
		log.Error("Hijack failed", "err", err)
		return
	}

	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = clientConn.Close()
		_ = destConn.Close()
		return
	}

	// The client may already have sent data (e.g. the TLS ClientHello) that was
	// buffered by the HTTP server: flush it to the destination first.
	if reader := bufrw.Reader; reader.Buffered() > 0 {
		buffered, _ := reader.Peek(reader.Buffered())
		if _, err := destConn.Write(buffered); err != nil {
			_ = clientConn.Close()
			_ = destConn.Close()
			return
		}
	}

	log.Info("New tunnel", "from", clientIP(r), "to", r.Host)
	tunnel(clientConn, destConn)
}

// tunnel copies data in both directions until one side closes, then closes both.
func tunnel(a, b net.Conn) {
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		_, err := io.Copy(dst, src)
		if err != nil && !errors.Is(err, net.ErrClosed) {
			log.Debug("Tunnel copy ended", "err", err)
		}
		done <- struct{}{}
	}

	go pipe(a, b)
	go pipe(b, a)

	<-done
	_ = a.Close()
	_ = b.Close()
	<-done
}

// handleHTTP forwards a plain HTTP proxy request and streams back the response.
func (p *Proxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	if !r.URL.IsAbs() {
		http.Error(w, "This is a proxy server: an absolute URL is required", http.StatusBadRequest)
		return
	}

	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	if r.ContentLength == 0 {
		outReq.Body = nil
	}
	removeHopHeaders(outReq.Header)

	resp, err := p.transport.RoundTrip(outReq)
	if err != nil {
		log.Warn("Upstream request failed", "from", clientIP(r), "to", r.URL.String(), "err", err)
		http.Error(w, "Unable to reach destination", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	removeHopHeaders(resp.Header)
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	if _, err := io.Copy(w, resp.Body); err != nil {
		log.Debug("Response copy ended", "err", err)
	}

	log.Info("New request", "from", clientIP(r), "to", r.URL.String(), "method", r.Method, "status", resp.StatusCode)
}

// removeHopHeaders deletes hop-by-hop headers, including the ones listed in
// the Connection header.
func removeHopHeaders(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopHeaders {
		h.Del(name)
	}
}

func copyHeader(dst, src http.Header) {
	for k, vv := range src {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

// clientIP returns the IP address of the connected client.
//
// Headers such as X-Forwarded-For are deliberately ignored: they are set by
// the client itself and could be used to spoof the address written in logs.
func clientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
