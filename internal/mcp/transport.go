package mcp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/aam9063/trafico-cli/internal/errs"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Transport selects how the MCP protocol reaches the client: stdio is the v1
// surface a local agent launches, HTTP is the remote surface (ODD
// ola-8-mcp-remoto S1) for agents that cannot launch local binaries.
type Transport string

const (
	// TransportStdio is the v1 transport: the protocol on stdin/stdout.
	TransportStdio Transport = "stdio"
	// TransportHTTP is the streamable-HTTP transport (S1).
	TransportHTTP Transport = "http"
)

// DefaultHTTPAddr is the address `trafico mcp --http` listens on with no
// --bind: loopback only (S2), never a public interface.
const DefaultHTTPAddr = "127.0.0.1:7331"

// endpointPath is the only path the remote mode serves.
const endpointPath = "/mcp"

// MaxRequestBodyBytes is the body limit of a remote request (S7): 1 MiB is
// far above any tool answer request and far below a buffering attack.
const MaxRequestBodyBytes int64 = 1 << 20

// httpRequestTimeout bounds every remote request (S7): a hung feed must not
// hold a connection forever. The http.Server ReadHeaderTimeout and
// IdleTimeout are the transport-level bounds; this one bounds the protocol.
const httpRequestTimeout = 60 * time.Second

// maxConcurrentRequests caps simultaneous remote requests (S7): a local
// server without a cap is a memory hole.
const maxConcurrentRequests = 16

// httpListenHeaderTimeout, httpIdleTimeout and httpMaxHeaderBytes are the
// http.Server bounds of the remote mode (S7).
const (
	httpListenHeaderTimeout = 10 * time.Second
	httpIdleTimeout         = 120 * time.Second
	httpMaxHeaderBytes      = 64 << 10
	httpShutdownTimeout     = 5 * time.Second
)

// HTTPOptions is the configuration of the remote mode (S1–S3, S6–S7).
type HTTPOptions struct {
	// Addr is the address to listen on, host:port. Empty means
	// DefaultHTTPAddr. A non-loopback host requires Token (S2).
	Addr string
	// Token is the bearer token the client must present (S3). It comes from
	// --token or TRAFICO_MCP_TOKEN and is NEVER printed anywhere.
	Token string
	// Diag is the diagnostic writer: the endpoint announcement and every
	// other message land here, never on stdout (S6, P-01).
	Diag io.Writer
}

// validate refuses to open the server on a non-loopback address without a
// token (S2): the server fails closed — it never warns and continues. An
// empty Addr means the loopback default; a whitespace-only Token counts as
// empty.
func (o HTTPOptions) validate() error {
	addr := strings.TrimSpace(o.Addr)
	if addr == "" {
		addr = DefaultHTTPAddr
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return errs.NewUsage(fmt.Sprintf(
			"la dirección %q no es host:puerto: usa por ejemplo %q",
			addr, DefaultHTTPAddr))
	}
	if isLoopbackHost(host) {
		return nil
	}
	if strings.TrimSpace(o.Token) != "" {
		return nil
	}
	return errs.NewUsage(fmt.Sprintf(
		"la dirección %q no es de loopback y no hay token: fuera de loopback el "+
			"token es obligatorio, pasa --token (o define TRAFICO_MCP_TOKEN) o vuelve a %q",
		addr, DefaultHTTPAddr))
}

// isLoopbackHost reports whether host is a loopback address (S2): 127.0.0.0/8,
// ::1 or the name localhost.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// newHTTPHandler builds the remote-mode handler (S1) with the defenses of S2,
// S3, S5 and S7 layered outwards-in: bearer auth, concurrency cap, request
// timeout and the SDK's DNS-rebinding / cross-origin protection. The server
// is built ONCE over the HTTP surface: rutas never reaches a port (S4).
func newHTTPHandler(deps Deps, opts HTTPOptions) (http.Handler, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	token := strings.TrimSpace(opts.Token)

	// The remote surface is the same server with a different filter
	// (exposeTools drops rutas, S4): same tools otherwise, same contract.
	server := newServerFor(deps, toolRegistry(), TransportHTTP)
	var handler http.Handler = mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{
			// Stateless and JSON (S1): no per-session state and no SSE
			// stream, so there is no GET to hold open and no write timeout
			// that kills an open response.
			Stateless:    true,
			JSONResponse: true,
			// S7: the body limit is enforced by the SDK's own reader.
			MaxRequestBodyBytes: MaxRequestBodyBytes,
			// DisableLocalhostProtection stays false: the DNS-rebinding
			// defense (403 on a loopback request with a non-local Host)
			// is active by default and must never be switched off (S5).
		})

	// Cross-origin (S5): http.NewCrossOriginProtection is the middleware the
	// SDK itself recommends; the deprecated StreamableHTTPOptions
	// CrossOriginProtection field stays unused.
	handler = http.NewCrossOriginProtection().Handler(handler)

	// S7: the request timeout bounds every remote request.
	handler = http.TimeoutHandler(handler, httpRequestTimeout,
		"el servidor tardó demasiado en responder; reintenta la consulta")

	// S7: the concurrency cap answers 503 when it is full.
	handler = limitConcurrency(handler, maxConcurrentRequests)

	// S3: the bearer check is the outermost middleware, so an unauthenticated
	// request never reaches the protocol. Without a configured token (loopback)
	// the middleware is skipped entirely.
	if token != "" {
		handler = requireBearer(handler, token)
	}
	return handler, nil
}

// limitConcurrency caps the requests the handler serves at once (S7). When
// the cap is full it answers 503 immediately instead of queueing: a local
// server must not grow an unbounded waiting line.
func limitConcurrency(next http.Handler, max int) http.Handler {
	sem := make(chan struct{}, max)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			next.ServeHTTP(w, req)
		default:
			http.Error(w, "el servidor está saturado: reintenta en unos instantes",
				http.StatusServiceUnavailable)
		}
	})
}

// requireBearer checks the Authorization header against the configured token
// (S3). The comparison runs in constant time over SHA-256 digests, so token
// length is not leaked either. On failure it answers 401 with a Bearer
// challenge; the token value is never echoed.
func requireBearer(next http.Handler, token string) http.Handler {
	presented := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		header, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		valid := false
		if ok {
			got := sha256.Sum256([]byte(header))
			valid = subtle.ConstantTimeCompare(got[:], presented[:]) == 1
		}
		if !valid {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w,
				"autenticación ausente o inválida: envía el encabezado Authorization: Bearer <token>",
				http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, req)
	})
}

// RunHTTP serves the MCP protocol over streamable HTTP (S1) until the context
// is cancelled. The endpoint announcement and every diagnostic go to opts.Diag
// (S6, P-01): nothing ever touches stdout, which stays free in remote mode.
// Cancelling the context shuts the server down gracefully and RunHTTP returns
// nil.
func RunHTTP(ctx context.Context, deps Deps, opts HTTPOptions) error {
	if err := opts.validate(); err != nil {
		return err
	}
	handler, err := newHTTPHandler(deps, opts)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = DefaultHTTPAddr
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return errs.NewInternal(fmt.Sprintf("no se pudo escuchar en %s: %v", addr, err))
	}

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: httpListenHeaderTimeout,
		IdleTimeout:       httpIdleTimeout,
		MaxHeaderBytes:    httpMaxHeaderBytes,
	}

	announceHTTPEndpoint(opts, listener, strings.TrimSpace(opts.Token))

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	select {
	case err := <-serveErr:
		// The server stopped on its own (a listener error): there is nothing
		// left to shut down, and waiting for the context here would hang the
		// command forever.
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return errs.NewInternal(fmt.Sprintf("el servidor HTTP se detuvo por un error: %v", err))
		}
		return nil
	case <-ctx.Done():
		// Bounded graceful shutdown: a stuck connection must not keep the
		// process alive after the user asked it to stop (S7).
		shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
		}
		if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return errs.NewInternal(fmt.Sprintf("el servidor HTTP se detuvo por un error: %v", err))
		}
		return nil
	}
}

// announceHTTPEndpoint writes the endpoint the remote mode listens on and
// whether a token is required, to the diagnostic writer (S6). The token VALUE
// is never written anywhere (S3): the announcement names the requirement, not
// the secret.
func announceHTTPEndpoint(opts HTTPOptions, listener net.Listener, token string) {
	if opts.Diag == nil {
		return
	}
	tokenState := "sin token (loopback)"
	if token != "" {
		tokenState = "token obligatorio (Authorization: Bearer)"
	}
	fmt.Fprintf(opts.Diag, "trafico mcp: escuchando en http://%s%s, %s\n",
		listener.Addr().String(), endpointPath, tokenState)
}
