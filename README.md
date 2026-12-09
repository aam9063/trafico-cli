<a href="https://nan.builders/?ref=built-with-nan">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://nan.builders/badge/built-with-nan-light.svg">
    <img width="266" src="https://nan.builders/badge/built-with-nan-dark.svg" alt="Built with NaN">
  </picture>
</a>

# trafico-cli

**Spanish traffic data for agents: human-readable by default, one JSON document with `--json`, stable exit codes, no guessing.**

A single-binary Go CLI that reads the DGT open data feeds, normalises them into a documented JSON
contract, and lets an agent query incidents by road, kilometre point or area — and watch a route,
notifying a phone when something changes on it.

[![CI](https://github.com/aam9063/trafico-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/aam9063/trafico-cli/actions/workflows/ci.yml)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Data: CC BY](https://img.shields.io/badge/data-CC%20BY-lightgrey)](https://nap.dgt.es/)

![demo](assets/trafico-promo.gif)

---

## Why this exists

The DGT publishes its traffic data as DATEX II XML, refreshed every minute, under a free licence.
There are web apps built on it and there are scripts that scrape it. None of them are built for an
agent: nothing offers a stable JSON contract, kilometre-point filters, saved routes, or exit codes
that say *why* a call failed instead of just *that* it failed.

That gap is the whole point of this tool.

## What it does

- **Queries incidents** — active or planned — by road, kilometre range, direction, province, type,
  severity or distance from a saved place.
- **Checks a saved route** in one call, grouped by segment in the order the route declares them.
- **Watches anything queryable** and notifies you when it changes, inside the time windows you set.
- **Reports feed health** so a silent feed is visible before it costs you a decision.
- **Human-readable by default**: plain Spanish text on stdout, one pure JSON value with `--json` for agents, diagnostics on stderr, an `attribution` block in every
  response, and exit codes that encode the failure class.

## What it does not do

- **No routing.** "My route" is a list of road segments you save, not a computed path.
- **No travel times and no predictions.** It shows what the DGT publishes, when it publishes it.
- **No Catalonia or Basque Country coverage in v1.** The DGT feed excludes what those regions
  manage; `meta.coverage_note` says so in the response instead of letting an agent conclude there is
  no traffic there.
- **No LLM inside.** The CLI is deterministic; the agent reasons.
- **Not an official source.** See [Attribution](#attribution-and-scope).

## Install

One line on Linux and macOS — the script picks the right release asset and verifies its SHA-256
against the published `checksums.txt` before unpacking anything:

```bash
curl -fsSL https://raw.githubusercontent.com/aam9063/trafico-cli/dev/install.sh | sh
```

The binary lands in `${TRAFICO_INSTALL_DIR:-$HOME/.local/bin}` (created if needed) and the script
prints the exact `PATH` line if that directory is not already on it. It is safe to re-run:
installing over an existing binary replaces it.

**The installer installs the latest published release, not `main`.** It overwrites whatever `trafico`
is already on the `PATH`, so pin the version when you care which one you get — and check what you have
with `trafico version`, which reports the tag it was built from (`0.0.0-dev` means a local build).

```bash
# Install a specific release instead of the latest one
TRAFICO_VERSION=v0.4.0 sh install.sh

# Install somewhere else
TRAFICO_INSTALL_DIR=/usr/local/bin sh install.sh
```

**Windows:** the installer is POSIX-only on purpose. Download `trafico_<version>_windows_<arch>.zip`
from the [releases page](https://github.com/aam9063/trafico-cli/releases) and put `trafico.exe` on
your `PATH`.

Build from source instead:

```bash
git clone https://github.com/aam9063/trafico-cli.git
cd trafico-cli
make build          # produces ./bin/trafico
```

Requires Go 1.26 or newer. The binary is pure Go — `CGO_ENABLED=0` builds and tests the whole tree,
including the SQLite driver used by watches.

## Quick start

```bash
# What is happening on the A-7 between kilometre 100 and 140?
trafico incidents --road A-7 --pk 100-140

# Anything planned on the N-332 this weekend?
trafico incidents --road N-332 --type roadworks --status planned --from 2026-11-01 --to 2026-11-02

# Save your commute as segments, then check it in one call
trafico route add trabajo --segment A-7:102-118 --segment CV-86:0-6
trafico route check trabajo

# Save a place, then ask what is near it
trafico place add casa --lat 38.3452 --lon -0.4810
trafico incidents --near casa --radius 15km

# Get told when something changes on that route, weekday mornings
trafico watch add trabajo route trabajo \
  --window "lun-vie 07:00-09:00" --min-severity medium --notify phone
trafico watch service install      # systemd on Linux, launchd on macOS
```

Every command answers with human-readable text in Spanish, ending with the attribution line. `--json`
prints the same response as one pure JSON value — the contract below — which is what an agent parses.

## Terminal UI

Run `trafico` with no arguments in a real terminal and it opens an interactive window: four views,
a province search, and the same data the commands print. In a pipe, in CI, or under an agent it prints
the help instead — a UI that draws escape codes into a log file is worse than no UI.

| Key | What it does |
|---|---|
| `1` `2` `3` `4` | Incidencias · Paneles · Radares · Tramos |
| `/` | open the province search |
| `enter` | apply the filter · `esc` cancels while typing |
| `esc` | clear the filter; with no filter active, quit |
| `j` `k` or `↑` `↓` | move the selection |
| `g` `G` | first / last row |
| `r` | reload the current view · `q` quit |

The search filters with `Provinces`: `alicante` finds `Alacant/Alicante`, because province matching folds
case, accents and the bilingual pairs. The filter survives a view change and the view reloads only when
its table was built under a different province. The title bar names the active filter, so a filtered
screen never looks like the whole world.

The UI calls the same `internal/app` functions the commands call. If it ever needed a query of its own,
that query would belong in `app` — the TUI does not parse or filter a record.

## MCP (for agents)

`trafico mcp` runs a read-only Model Context Protocol server over stdio — or over HTTP with
`--http` — so an agent asks the same
questions in natural language instead of shell commands: `incidencias`, `paneles`, `radares`, `tramos`,
`rutas` and `estado_feeds` answer with exactly the `--json` contract, attribution included. The four
recipes of §6.4 ship as MCP **prompts** and the JSON Schemas as **resources**, so the client discovers
both from the protocol. Saved-route and watch writes stay CLI affairs in v1.

![MCP demo](assets/trafico-mcp.gif)

### Try it in two minutes

No agent needed to see it answer. This drives one real session over stdio by hand:

```bash
# The pauses matter: the server exits when stdin closes, and messages written
# before it is listening are lost.
(
  echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"probe","version":"0"}}}'
  sleep 1
  echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  sleep 1
  echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  sleep 1
) | trafico mcp
```

For a clickable version, the MCP Inspector runs any stdio server:

```bash
npx @modelcontextprotocol/inspector trafico mcp
```

### Connect your client

Some clients take one line and write their own config; the rest need the JSON. Pick yours:

| Client | Command |
|---|---|
| Claude Code | `claude mcp add trafico --scope user -- trafico mcp` |
| Codex CLI | `codex mcp add trafico -- trafico mcp` (writes `~/.codex/config.toml`) |
| Gemini CLI | `gemini mcp add -s user trafico trafico mcp` |
| Grok Build | `grok mcp add trafico -- trafico mcp` (writes `[mcp_servers.trafico]` in `~/.grok/config.toml`) |
| Muse Code | `mcp_servers` with `"transport": "stdio"` in `~/.config/muse/settings.json`, alongside `"schema_version": 1` |
| VS Code / Copilot | `code --add-mcp '{"name":"trafico","command":"trafico","args":["mcp"]}'` |
| Claude Desktop | JSON below, in `claude_desktop_config.json` |
| Cursor | JSON below, in `~/.cursor/mcp.json` |
| Pi | `~/.pi/agent/mcp.json` (user) or `.pi/mcp.json` (project, after trust); `pi mcp list` validates it |
| Any HTTP client | run `trafico mcp --http` and point it at `http://127.0.0.1:7331/mcp` (a token is required off loopback) |

The JSON Claude Desktop, Cursor and Pi take is the same everywhere:

```json
{
  "mcpServers": {
    "trafico": { "command": "trafico", "args": ["mcp"] }
  }
}
```

VS Code is the exception to the key name: its `.vscode/mcp.json` uses `servers`, not `mcpServers`.

On Windows the config's `command` may need the full path, `C:\\Users\\<you>\\.local\\bin\\trafico.exe`,
because an MCP client does not always inherit the `PATH` of your shell. In stdio mode nothing listens on
a port: the server speaks the protocol on stdin/stdout and keeps diagnostics on stderr, so it never
pollutes a response (P-01).

That list covers clients that launch the binary (stdio). A client that speaks HTTP instead reaches the
same server through `trafico mcp --http`: loopback (`127.0.0.1:7331`) by default, `--token` or
`TRAFICO_MCP_TOKEN` mandatory off loopback, endpoint announced on stderr, and `rutas` left out of the
tool list because saved routes and places do not go out a port. Assistants that live in an app or in
the cloud — Grok outside the TUI, Instinct — still cannot reach a loopback port: they need a public
endpoint with TLS and OAuth, which this project does not ship.

More detail, per-tool arguments included: [docs/mcp.md](docs/mcp.md).

## Commands

| Command | What it answers |
|---|---|
| `incidents` | Current or planned incidents, with every filter below |
| `incidents show <id>` | One incident by its `dgt:<record id>` |
| `signs` | Variable message signs, per road and direction |
| `radars` | Fixed radars, per road and direction |
| `sections` | Road sections from the INVIVE inventory, and animal-collision black spots |
| `route add \| list \| show \| remove \| check` | Saved routes of road segments, and their current state |
| `place add \| list \| remove` | Saved coordinates for `--near` |
| `watch add \| list \| show \| remove \| check \| run` | Saved watches, and the vigilance cycle |
| `watch service install \| uninstall \| status` | The scheduler unit (systemd / launchd) |
| `feeds list \| status` | Configured feeds, and their freshness and errors |
| `schema` | The published JSON Schemas, or one of them |
| `skills` | The embedded recipes for AI agents (§6.4) |
| `doctor` | Configuration, feeds and cache health in one report |
| `mcp` | The read-only MCP server agents connect to, over stdio or `--http` |
| `version`, `completion` | Version and shell completion |

### Incident filters

```
--road A-7            repeatable; a7, A 7 and A-7 are the same road
--pk 100-140          kilometre range; requires exactly one --road
--direction           positive | negative | both
--province alicante   repeatable; either half of a bilingual name works
--near casa          a saved place, or --lat/--lon with --radius 15km
--type roadworks,accident,closure
--severity            low | medium | high
--status              active | planned | all        (default: active)
--from / --to         date or RFC3339; a bare --to date includes the whole day
--limit 50 --sort     severity | pk | start
```

An incident marked `both` in the feed matches `--direction positive` and `--direction negative`,
because a closure that blocks both carriageways affects the one you are driving on.

## The JSON contract

`schema_version`, `meta` and `attribution` appear in every response; the payload sits next to them,
never nested. The JSON Schema files under `schemas/` are what the contract tests validate against in
CI.

```json
{
  "schema_version": 1,
  "meta": {
    "feed": "dgt-situations",
    "published_at": "2026-10-28T09:29:00Z",
    "fetched_at": "2026-10-28T09:30:12Z",
    "age_seconds": 72,
    "stale": false,
    "from_cache": true,
    "total": 2,
    "unlocated": 0,
    "coverage_note": "Cobertura de la DGT: no incluye las incidencias gestionadas por la SCT (Cataluña) ni por el Gobierno Vasco"
  },
  "attribution": {
    "source": "DGT, Punto de Acceso Nacional",
    "license": "CC BY",
    "url": "https://nap.dgt.es/",
    "fetched_at": "2026-10-28T09:30:12Z"
  },
  "incidents": []
}
```

Read `meta.published_at` and `meta.stale` before telling anyone what is happening *now*: when the
network is down, the tool serves the last cached data, marks it `stale: true` and warns on stderr.

Fields the feed does not publish are `null`. Nothing is inferred: the DGT omits severity on most
records, so `severity: "unknown"` there means *not published*, not *low*.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success — including data served from a stale cache, which `meta.stale` reports |
| `1` | Unexpected internal error |
| `2` | Invalid arguments, cancelled, or a destructive command missing `--yes` |
| `4` | Not found: unknown incident, route, place or watch |
| `5` | Upstream problem: the DGT rate-limited or failed |
| `6` | No network and no usable cache |
| `7` | The feed changed shape or the URL disappeared — the message includes a prefilled issue link |
| `130` | Interrupted |

There is no code 3: nothing here authenticates.

Failures also carry a JSON envelope on stderr:

```json
{"error":{"type":"usage","message":"--pk solo es válido con exactamente una --road","exit_code":2}}
```

## Configuration

Files follow the XDG base directory spec:

| What | Where |
|---|---|
| Config — feeds, places, routes, sinks | `$XDG_CONFIG_HOME/trafico-cli/config.toml` |
| Database — watches, events, previous state | `$XDG_DATA_HOME/trafico-cli/trafico.db` |
| Feed cache | `$XDG_CACHE_HOME/trafico-cli/` |

Both the config file and the database are created `0600` inside a `0700` directory, and writes are
atomic: a crash leaves the old file or the new one, never half of either. A config file with wider
permissions is rejected rather than silently accepted.

```toml
[feeds.dgt-situations]
url = "https://nap.dgt.es/datex2/v3/dgt/SituationPublication/datex2_v37.xml"
enabled = true

[places]
casa = "38.3452,-0.4810"

[stale]
max_age = "10m"

[sinks.phone]
type = "ntfy"
url = "https://ntfy.sh"
topic = "pick-a-long-random-topic"

[sinks.alerts]
type = "webhook"
url = "https://discord.com/api/webhooks/..."
template = "discord"
```

Feed URLs are compiled in and can be overridden here, so a DGT URL change is a config edit rather
than a release. Sinks are `ntfy`, `webhook` (templates `discord`, `slack`, `telegram`) and `exec`.

## Privacy

Your locations stay on your machine. Home, work and saved routes live only in the local `0600`
config, and **a notification never contains a route name, a place name or coordinates** — only the
road, the kilometre point, the incident type, the severity and the attribution. The payload has no
field where personal data could travel, which is stronger than filtering it out.

The only network destination is `nap.dgt.es`, plus whatever sinks you configure yourself.

## Watches

A watch is a saved query plus a time window. The first check records what is already happening and
stays **silent**, so creating a watch never fires a burst of alerts; `--emit-initial` opts into
announcing the baseline instead.

After that it reports three events: `incident.new`, `incident.updated` (severity, lanes or expected
end changed) and `incident.cleared` — which requires the incident to be absent from **two
consecutive** checks, so a blip in the feed cannot announce that the road opened.

Outside its window a watch does not check and does not notify. The interval has a two-minute floor
and a five-minute default, enforced before the request, so the tool stays polite to a feed that
updates every minute. A cross-process lock keeps a scheduled `watch run` and a manual
`watch check` from duplicating notifications, and `watch check` shows what *would* be notified
without consuming it.

## Attribution and scope

Traffic data is published by the **DGT (Dirección General de Tráfico)** through the Spanish National
Access Point (<https://nap.dgt.es/>) under the **Creative Commons Attribution (CC BY)** licence.
Every response carries the `attribution` block, and the human-readable output ends with `Fuente: DGT (CC BY)`.

This data is normalised and filtered by this tool; the output is not the DGT's original document.
See [`docs/feeds.md`](docs/feeds.md) for how each feed was measured and what it does and does not
contain, and [`docs/cli-spec.md`](docs/cli-spec.md) for the complete command reference — that one is
generated from the binary, and a test fails when it drifts.

**This is not an official tool.** It is an unaffiliated client. Do not use it as a substitute for
official DGT channels or for the real road signs. The DGT does not endorse, sponsor or maintain this
project.

## Development

```bash
make build          # build ./bin/trafico
make test           # go test ./...
make check          # the full quality gate: gofmt, vet, staticcheck, govulncheck, tests
make bench          # parser benchmarks
make fixtures-trim  # regenerate the trimmed feed snapshots under testdata/feeds/
```

`make check` delegates to [`scripts/check.sh`](scripts/check.sh), which is the single definition of
"green" for both local runs and CI. No test in this repository touches the network: the parser and
the whole CLI run against real captured snapshots in [`testdata/feeds/`](testdata/feeds/), and a
nightly job is the only thing that talks to the DGT.

- [`docs/ARRANQUE.md`](docs/ARRANQUE.md) — the design and backlog this project is built from.
- [`docs/feeds.md`](docs/feeds.md) — every feed measured: URLs, dialects, headers, record structure.
- [`AGENTS.md`](AGENTS.md) — the working rules for agents in this repository.

Every task runs against a review gate: a pull request naming a task must carry its review report
under [`odd/reviews/`](odd/reviews/), and CI fails without it.

## License

Code is [MIT](LICENSE). The DGT data is CC BY and keeps its own licence — see `LICENSE` for the
separation.

[![Built with NaN](https://nan.builders/badge/built-with-nan-compact.svg)](https://nan.builders/?ref=built-with-nan)
