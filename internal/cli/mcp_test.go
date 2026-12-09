package cli

import (
	"testing"

	"github.com/aam9063/trafico-cli/internal/errs"

	"github.com/spf13/pflag"
)

// TestMCPCommandRegisteredHelp pins the registration of `trafico mcp` (S1)
// at CLI level: the command is on the tree and its help still works. There
// is deliberately no test that RUNS the command: a MCP stdio server blocks
// until a client connects, so its behavior is pinned by
// internal/mcp/tests.go over the SDK in-memory transport instead; running it
// here would only hang.
func TestMCPCommandRegisteredHelp(t *testing.T) {
	setCLIEnv(t)
	// runCLIDefaultFormat: the mcp command takes no format flag — it streams
	// the protocol, not a response (S1).
	code, stdout, stderr := runCLIDefaultFormat(t, "mcp", "--help")
	if code != errs.ExitSuccess {
		t.Fatalf("trafico mcp --help = exit %d, want 0 (stderr: %s)", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatal("trafico mcp --help printed nothing on stdout")
	}
}

// TestMCPCommandRejectsArguments pins that a bare `trafico mcp extra` is a
// usage error (exit 2, ARRANQUE §6.3), not a silently ignored argument.
func TestMCPCommandRejectsArguments(t *testing.T) {
	setCLIEnv(t)
	code, _, stderr := runCLI(t, "mcp", "extra")
	if code != errs.ExitUsage {
		t.Fatalf("trafico mcp extra = exit %d, want 2 (stderr: %s)", code, stderr.String())
	}
}

// TestMCPCommandFlagsAreTheRemoteSurface pins the remote-surface decision
// (S1): `trafico mcp` carries exactly the transport flags of ola 8 — http,
// bind, token — plus cobra's own help, and nothing else. Any new flag on
// this command must be a deliberate edit of this test, never a silent
// addition to the surface of a server.
func TestMCPCommandFlagsAreTheRemoteSurface(t *testing.T) {
	root := NewRootCommand()
	mcpCmd, _, err := root.Find([]string{"mcp"})
	if err != nil {
		t.Fatalf("finding the mcp command on the tree: %v", err)
	}
	flags := mcpCmd.Flags()
	mcpCmd.InitDefaultHelpFlag() // the help flag is added lazily on execution
	carried := make(map[string]bool)
	flags.VisitAll(func(f *pflag.Flag) {
		carried[f.Name] = true
	})
	want := map[string]bool{"help": true, "http": true, "bind": true, "token": true}
	for name := range carried {
		if !want[name] {
			t.Errorf("the mcp command carries the unexpected flag --%s (the remote surface is exactly http, bind and token)", name)
		}
	}
	for name := range want {
		if !carried[name] {
			t.Errorf("the mcp command is missing the flag --%s", name)
		}
	}
}

// TestMCPBindWithoutHTTPIsUsage pins that --bind alone is a usage error
// (exit 2, ARRANQUE §6.3): the flags of the remote mode mean nothing in
// stdio, and the refusal never writes stdout (P-01).
func TestMCPBindWithoutHTTPIsUsage(t *testing.T) {
	setCLIEnv(t)
	code, stdout, stderr := runCLIDefaultFormat(t, "mcp", "--bind", "0.0.0.0:7331")
	if code != errs.ExitUsage {
		t.Fatalf("trafico mcp --bind 0.0.0.0:7331 = exit %d, want 2 (stderr: %s)", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("the refusal wrote %q on stdout, want nothing (P-01)", stdout.String())
	}
}

// TestMCPHTTPNonLoopbackWithoutTokenIsUsage pins S2: a --http server on a
// non-loopback address without a token (no flag, no environment) is refused
// before any socket exists, with exit 2 and nothing on stdout (P-01).
func TestMCPHTTPNonLoopbackWithoutTokenIsUsage(t *testing.T) {
	setCLIEnv(t)
	t.Setenv("TRAFICO_MCP_TOKEN", "")
	code, stdout, stderr := runCLIDefaultFormat(t, "mcp", "--http", "--bind", "0.0.0.0:7331")
	if code != errs.ExitUsage {
		t.Fatalf("trafico mcp --http --bind 0.0.0.0:7331 without a token = exit %d, want 2 (S2; stderr: %s)", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("the refusal wrote %q on stdout, want nothing (P-01)", stdout.String())
	}
}
