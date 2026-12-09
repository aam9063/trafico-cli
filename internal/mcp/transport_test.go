package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearerTransport adds the Authorization header a client configured with a
// token would send. The SDK client takes an *http.Client, so the header is a
// RoundTripper, not a transport option.
type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (b bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}

// newHTTPTestHandler builds the remote-mode handler over the fixture feeds.
func newHTTPTestHandler(t *testing.T, token string) http.Handler {
	t.Helper()
	srv, _ := mcpFixtureServer(t)
	deps, _ := newMCPDeps(t, srv.URL)
	handler, err := newHTTPHandler(deps, HTTPOptions{Token: token})
	if err != nil {
		t.Fatalf("building the HTTP handler: %v", err)
	}
	return handler
}

// connectMCPOverHTTP drives a real streamable-HTTP session against the
// handler, loopback only (S9: no external network in a test).
func connectMCPOverHTTP(t *testing.T, handler http.Handler, token string) *mcp.ClientSession {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := server.Client()
	if token != "" {
		client.Transport = bearerTransport{token: token, base: client.Transport}
	}
	transport := &mcp.StreamableClientTransport{
		Endpoint:             server.URL + endpointPath,
		HTTPClient:           client,
		DisableStandaloneSSE: true, // stateless: there is no GET stream to hold open
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).
		Connect(t.Context(), transport, nil)
	if err != nil {
		t.Fatalf("connecting the HTTP client: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestRemoteToolsListHidesLocalOnlyTools pins S4: over a network transport the
// saved routes are not part of the surface, because their answer carries route
// names and saved places. The other five read-only tools stay.
func TestRemoteToolsListHidesLocalOnlyTools(t *testing.T) {
	session := connectMCPOverHTTP(t, newHTTPTestHandler(t, "s3cret"), "s3cret")

	result, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("listing tools over HTTP: %v", err)
	}
	want := []string{"incidencias", "paneles", "radares", "tramos", "estado_feeds"}
	got := make(map[string]bool, len(result.Tools))
	for _, tool := range result.Tools {
		got[tool.Name] = true
	}
	if len(result.Tools) != len(want) {
		t.Fatalf("remote tools/list returned %d tools, want %d: %v", len(result.Tools), len(want), result.Tools)
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("remote tools/list is missing %q", name)
		}
	}
	if got["rutas"] {
		t.Error("remote tools/list exposes rutas: route names and saved places must not leave the machine (S4)")
	}

	entry, ok := registryEntry("rutas")
	if !ok {
		t.Fatal("the registry lost the rutas entry")
	}
	if !entry.LocalOnly {
		t.Error("the registry does not mark rutas as local-only, so nothing stops it from reaching a port (S4)")
	}
}

// TestRemoteCallsARealTool proves the remote surface answers with the same
// contract as stdio (S1, S4): estado_feeds without check reads config only, so
// the assertion costs no network.
func TestRemoteCallsARealTool(t *testing.T) {
	session := connectMCPOverHTTP(t, newHTTPTestHandler(t, "s3cret"), "s3cret")

	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "estado_feeds",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("calling estado_feeds over HTTP: %v", err)
	}
	if result.IsError {
		t.Fatalf("estado_feeds over HTTP returned a tool error: %v", textOf(t, result))
	}
	doc := contractJSON(t, result)
	if _, ok := doc["attribution"]; !ok {
		t.Errorf("the remote answer has no attribution (S1): %v", doc)
	}
	meta, ok := doc["meta"].(map[string]any)
	if !ok {
		t.Fatalf("the remote answer has no meta object: %v", doc)
	}
	if _, ok := meta["published_at"]; !ok {
		t.Errorf("the remote answer has no meta.published_at (S1): %v", meta)
	}
}

// TestHTTPRequiresBearerToken pins S3: without the header there is no protocol
// session, only a 401.
func TestHTTPRequiresBearerToken(t *testing.T) {
	handler := newHTTPTestHandler(t, "s3cret")
	server := httptest.NewServer(handler)
	defer server.Close()

	for _, tc := range []struct {
		name   string
		header string
	}{
		{"missing", ""},
		{"wrong", "Bearer nope"},
		{"not bearer", "Basic czNjcmV0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+endpointPath,
				strings.NewReader(initializeBody(t)))
			if err != nil {
				t.Fatalf("building the request: %v", err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatalf("sending the request: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (S3)", resp.StatusCode)
			}
			if got := resp.Header.Get("WWW-Authenticate"); !strings.Contains(got, "Bearer") {
				t.Errorf("WWW-Authenticate = %q, want a Bearer challenge", got)
			}
		})
	}
}

// TestHTTPRejectsBrowserOrigin pins S5: a cross-site origin never reaches the
// protocol, and the refusal names the problem instead of pretending it worked.
func TestHTTPRejectsBrowserOrigin(t *testing.T) {
	server := httptest.NewServer(newHTTPTestHandler(t, "s3cret"))
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+endpointPath,
		strings.NewReader(initializeBody(t)))
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer s3cret")
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("sending the request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for a cross-site origin (S5)", resp.StatusCode)
	}
}

// TestHTTPRejectsOversizedBody pins S7: the body limit is enforced during the
// read, so a hostile client cannot make the server buffer its input.
func TestHTTPRejectsOversizedBody(t *testing.T) {
	server := httptest.NewServer(newHTTPTestHandler(t, "s3cret"))
	defer server.Close()

	big := bytes.Repeat([]byte("a"), int(MaxRequestBodyBytes)+1024)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+endpointPath, bytes.NewReader(big))
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer s3cret")

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("sending the request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 for an oversized body (S7)", resp.StatusCode)
	}
}

// TestHTTPStatelessRejectsGetStream pins the stateless decision: there is no
// session to open a GET stream on.
func TestHTTPStatelessRejectsGetStream(t *testing.T) {
	server := httptest.NewServer(newHTTPTestHandler(t, "s3cret"))
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+endpointPath, nil)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer s3cret")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("sending the request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405 on a stateless GET", resp.StatusCode)
	}
}

// TestHTTPOptionsRefuseToOpenWithoutToken pins S2: the server fails closed.
// A non-loopback address without a token is an error before any socket exists.
func TestHTTPOptionsRefuseToOpenWithoutToken(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:7331", ":7331", "192.168.1.10:7331", "[::]:7331"} {
		t.Run(addr, func(t *testing.T) {
			if err := (HTTPOptions{Addr: addr}).validate(); err == nil {
				t.Fatalf("HTTPOptions{Addr: %q} validated without a token; the server would listen on a public interface unauthenticated (S2)", addr)
			}
		})
	}
	for _, addr := range []string{"127.0.0.1:7331", "localhost:7331", "[::1]:7331"} {
		t.Run("loopback "+addr, func(t *testing.T) {
			if err := (HTTPOptions{Addr: addr}).validate(); err != nil {
				t.Fatalf("HTTPOptions{Addr: %q} with no token = %v, want nil (loopback needs no token)", addr, err)
			}
		})
	}
	if err := (HTTPOptions{Addr: "0.0.0.0:7331", Token: "s3cret"}).validate(); err != nil {
		t.Fatalf("a non-loopback address with a token = %v, want nil", err)
	}
}

// TestRunHTTPServesOnLoopbackAndStops pins the lifecycle the command relies
// on: it announces the endpoint on the diagnostic writer (never stdout, S6)
// and returns cleanly when the context is cancelled.
func TestRunHTTPServesOnLoopbackAndStops(t *testing.T) {
	srv, _ := mcpFixtureServer(t)
	deps, diag := newMCPDeps(t, srv.URL)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- RunHTTP(ctx, deps, HTTPOptions{Addr: "127.0.0.1:0", Diag: diag})
	}()

	deadline := time.Now().Add(5 * time.Second)
	for diag.Len() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	announced := diag.String()
	if !strings.Contains(announced, "http://127.0.0.1:") || !strings.Contains(announced, endpointPath) {
		t.Fatalf("the diagnostic writer says %q, want the loopback endpoint and %s (S6)", announced, endpointPath)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunHTTP returned %v after cancellation, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("RunHTTP did not return after the context was cancelled")
	}
	if strings.Contains(announced, "s3cret") {
		t.Error("the announcement leaked a token (S3)")
	}
}

// initializeBody is the minimal JSON-RPC initialize POST, enough for the
// middleware to answer before the protocol runs.
func initializeBody(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "probe", "version": "0"},
		},
	})
	if err != nil {
		t.Fatalf("encoding the initialize body: %v", err)
	}
	return string(body)
}

var _ io.Reader = (*bytes.Reader)(nil)
