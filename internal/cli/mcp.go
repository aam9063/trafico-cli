package cli

import (
	"os"
	"strings"

	"github.com/aam9063/trafico-cli/internal/errs"
	"github.com/aam9063/trafico-cli/internal/mcp"

	"github.com/spf13/cobra"
)

// tokenEnvVar is the environment variable the remote mode reads when --token
// is not given (S3): the user provides the token, the binary never invents or
// persists one.
const tokenEnvVar = "TRAFICO_MCP_TOKEN"

// newMCPCommand builds `trafico mcp` (docs/mcp.md): the Model Context
// Protocol server, the fourth presentation of the same application layer
// (OLE ola-7-mcp T1). It owns argument parsing only, like every command: the
// server itself lives in internal/mcp, isolated from cobra the same way
// internal/tui is, so a change of tool cannot break a contract of output
// (P-01: stdout is the transport channel from here on, diagnostics go to
// stderr).
//
// Without flags the transport is stdio (S1), the v1 surface Claude Desktop,
// Cursor, Codex and Pi consume: the command blocks until the client closes
// the session, the normal lifecycle of a stdio server started by the agent's
// own config. With --http the same server is reachable over streamable HTTP
// (S1) bound to loopback by default (S2); outside loopback the token is
// required and the server refuses to start without one (S2, S3), and rutas
// stays local (S4). The call chain errors map to the usual exit codes
// (ARRANQUE §6.3): a configuration error is written as the JSON error
// envelope on stderr once and the process exits; a healthy start never
// writes stdout — in stdio mode the stdout stream belongs to the protocol
// from the first byte, and in HTTP mode it stays free (S6).
func newMCPCommand() *cobra.Command {
	var httpMode bool
	var bind string
	var token string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the Model Context Protocol over stdio or HTTP for AI agents (read-only)",
		Long: "Serve the Model Context Protocol (MCP) for AI agents.\n\n" +
			"Without flags it runs a read-only MCP server on stdin/stdout: AI agents can query " +
			"incidents, variable message signs, radars, road sections, saved routes and feed " +
			"status without shell commands, and get the same JSON contract the --json flag " +
			"prints.\n\n" +
			"With --http the same server is also reachable over streamable HTTP at " +
			"http://<bind>/mcp, for agents that cannot launch local binaries. Without --bind " +
			"it listens on " + mcp.DefaultHTTPAddr + " (loopback only). Outside loopback a " +
			"token is required: pass --token or the environment variable TRAFICO_MCP_TOKEN, " +
			"or the server refuses to start; every request must present it as " +
			"Authorization: Bearer <token>. The token value is never printed anywhere.\n\n" +
			"The v1 tools are read-only by design; saved-route and watch writes stay CLI " +
			"affairs. In HTTP mode the `rutas` tool is additionally absent (S4): route names " +
			"and saved places never leave the machine over a port — the other five tools do, " +
			"because they answer public DGT data. Connect your agent with the command " +
			"`trafico mcp` or `trafico mcp --http` (docs/mcp.md).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// S2: --bind/--token belong to the remote mode; in stdio they
			// are surface with no effect, which is a usage error, not a
			// silent ignore.
			if !httpMode {
				var misused []string
				if cmd.Flags().Changed("bind") {
					misused = append(misused, "--bind")
				}
				if cmd.Flags().Changed("token") {
					misused = append(misused, "--token")
				}
				if len(misused) > 0 {
					return errs.NewUsage(strings.Join(misused, " y ") +
						" solo tiene sentido con --http: sin él el transporte es stdio")
				}
			}
			if !httpMode {
				cfg, fetcher, err := LoadFeedsContext()
				if err != nil {
					return err
				}
				return mcp.Run(cmd.Context(), mcp.Deps{
					Config:  cfg,
					Fetcher: fetcher,
					Version: version,
					Diag:    cmd.ErrOrStderr(),
				})
			}
			// S3: the token comes from the user, via --token or the
			// environment; the binary never invents or persists it.
			if token == "" {
				token = os.Getenv(tokenEnvVar)
			}
			cfg, fetcher, err := LoadFeedsContext()
			if err != nil {
				return err
			}
			return mcp.RunHTTP(cmd.Context(), mcp.Deps{
				Config:  cfg,
				Fetcher: fetcher,
				Version: version,
				Diag:    cmd.ErrOrStderr(),
			}, mcp.HTTPOptions{
				Addr:  bind,
				Token: token,
				Diag:  cmd.ErrOrStderr(),
			})
		},
	}
	cmd.Flags().BoolVar(&httpMode, "http", false,
		"serve the MCP protocol over streamable HTTP instead of stdio (loopback only by default)")
	cmd.Flags().StringVar(&bind, "bind", mcp.DefaultHTTPAddr,
		"address to listen on in --http mode (host:port); non-loopback requires --token")
	cmd.Flags().StringVar(&token, "token", "",
		"bearer token remote clients must present (requires --http; falls back to TRAFICO_MCP_TOKEN)")
	return cmd
}
