# Review report: ola 8 · MCP remoto

- **Reviewer:** native Gentle AI review (four lenses: risk, resilience, readability, reliability)
- **Date:** 2026-12-09
- **Scope reviewed:** `dev..7097d10` — commits `b910e78`, `a3d8969`, `aa234a7`, `7097d10`
- **Lineage:** `review-8d4599b89914cf4d` · target `sha256:8f65fcaebd07…` · authority burned on approval

The native review ran with the task document as request context
(`odd/tasks/ola-8-mcp-remoto.md`) and escalated as high risk on item 2 (security): this change
opens a port. Findings follow the repo order: correctness; P-04, P-05, P-07, P-08; JSON contract
and exit codes; time zones; simplicity; tests; performance.

## Hallazgos

| Severity | File:line | Finding | Proposal |
|---|---|---|---|
| warning (non-blocking) | `internal/mcp/transport.go:154-161` | R4-001 — A saturated concurrency cap answers `503` with plain text, so an MCP client expecting JSON-RPC sees an abrupt session end instead of a protocol-level error it can back off on. | Answer with a JSON-RPC error body at the same status, or queue briefly before rejecting; decide it as its own change, not inside this one. |
| warning (non-blocking) | `internal/mcp/transport.go:205-215` | R4-002 — The 5 s graceful shutdown can force-close requests the 60 s request timeout still protects, so a client sees a disconnect and has to retry on its own. | Shut down on cancellation with a bound that does not contradict the request timeout; document the retry contract for HTTP clients. |
| suggestion (non-blocking) | `internal/mcp/transport.go:115-128` | R4-003 — There is no per-request log or metric, so latency spikes and auth failures under load are hard to diagnose. | Emit one diagnostic line per rejected request (no token, no client address) on the existing `Diag` writer; keep it off by default or opt-in. |

Both reviewers' remaining checks came back clean on the parts this wave is about: fail-closed
validation, constant-time comparison over digests, the SDK's DNS-rebinding protection left on,
`rutas` absent from the HTTP surface, and stdout untouched in both transports.

Two defects were found and fixed **before** the reviewed commits, so they are not findings here:
`RunHTTP` waited on the context after the server had already stopped (a deadlock on the error
path), and the stderr announcement nested parentheses around the token state.

### Not verified

- A real third-party MCP client over HTTP: none is installed on the development machine. The
  surface was exercised with the SDK's own client and with a raw HTTP probe, not with Grok Build,
  Muse Code or any hosted assistant.
- TLS in front of the listener (reverse proxy), multi-user deployments and OAuth: out of scope by
  S8, and not exercised.
- Windows-specific socket behaviour beyond the CI runner: `windows-latest` runs the unit tests but
  no test opens a public interface.
