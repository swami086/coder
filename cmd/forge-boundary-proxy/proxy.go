package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"cdr.dev/slog/v3"
	"github.com/coder/coder/v2/forge/boundary"
)

type proxyServer struct {
	policy      *EgressPolicy
	sink        *boundary.SIEMSink
	logger      slog.Logger
	workspaceID string
	userID      string
}

func (p *proxyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleCONNECT(w, r)
		return
	}
	p.handleHTTP(w, r)
}

func (p *proxyServer) handleCONNECT(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if host == "" {
		host = r.URL.Host
	}
	// Strip port for allow-list check.
	hostname, _, err := net.SplitHostPort(host)
	if err != nil {
		hostname = host
	}

	allowed := p.policy.IsAllowed(hostname)
	p.emitDecision(r.Context(), hostname, allowed, r.Method)

	if !allowed {
		p.logger.Info(r.Context(), "forge-boundary-proxy: DENIED",
			slog.F("host", hostname),
			slog.F("workspace_id", p.workspaceID),
		)
		http.Error(w, fmt.Sprintf("forge-boundary-proxy: %s is not in the allow-list", hostname), http.StatusForbidden)
		return
	}

	p.logger.Debug(r.Context(), "forge-boundary-proxy: ALLOWED", slog.F("host", hostname))

	conn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		http.Error(w, "connection failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer conn.Close()

	w.WriteHeader(http.StatusOK)

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, _, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer clientConn.Close()

	done := make(chan struct{}, 2)
	go func() { io.Copy(conn, clientConn); done <- struct{}{} }() //nolint:errcheck
	go func() { io.Copy(clientConn, conn); done <- struct{}{} }() //nolint:errcheck
	<-done
}

func (p *proxyServer) handleHTTP(w http.ResponseWriter, r *http.Request) {
	hostname := r.URL.Hostname()
	allowed := p.policy.IsAllowed(hostname)
	p.emitDecision(r.Context(), hostname, allowed, r.Method)

	if !allowed {
		http.Error(w, fmt.Sprintf("forge-boundary-proxy: %s is not in the allow-list", hostname), http.StatusForbidden)
		return
	}

	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// emitDecision fans out a boundary decision event to the SIEM sink (best-effort).
func (p *proxyServer) emitDecision(ctx context.Context, host string, allowed bool, method string) {
	if p.sink == nil {
		return
	}
	ev := boundary.DecisionEvent{
		WorkspaceID: p.workspaceID,
		UserID:      p.userID,
		Host:        host,
		Allowed:     allowed,
		Method:      method,
		Timestamp:   time.Now(),
	}
	p.sink.Emit(ctx, ev)
}
