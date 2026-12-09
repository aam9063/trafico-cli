# trafico-cli · MCP

`trafico mcp` convierte el binario en un servidor **Model Context Protocol (MCP)**. Sin flags habla por
**stdio**, el transporte local que consumen Claude Desktop, Cursor, Codex, Pi, Grok Build y Muse Code;
con `--http` habla **streamable HTTP** en loopback, para un cliente que no lanza procesos. El resultado
es que un agente pregunta en lenguaje natural («¿qué pasa en la A-7 en el kilómetro 100?») y recibe el
mismo JSON congelado que `trafico incidents --json` imprime: el agente aprende un formato, el mismo de
`schemas/`.

La v1 es **solo lectura**, por diseño.

## Probarlo sin agente

Antes de enredarte con configuraciones de cliente, comprueba que el servidor contesta. Esta línea
conduce una sesión real por stdio y pide la lista de herramientas:

```bash
# Las pausas importan: el servidor termina cuando se cierra stdin, y lo que se
# escriba antes de que escuche se pierde.
(
  echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"probe","version":"0"}}}'
  sleep 1
  echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  sleep 1
  echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  sleep 1
) | trafico mcp
```

Si sale un `result.tools` con seis nombres, el binario está bien y lo que falte es la configuración del
cliente. Con `prompts/list` salen las cuatro recetas y con `resources/list` los esquemas.

El servidor **negocia la versión** en vez de exigir una: responde `2025-06-18` o `2025-11-25` según lo
que pida el cliente, y a un cliente que pide una versión más nueva le contesta `2025-11-25` en lugar de
fallar. Una sesión completa devuelve 6 tools, 4 prompts y 2 resources, y los diagnósticos nunca se
mezclan con el protocolo (P-01).

Para mirarlo con interfaz, el inspector oficial ejecuta cualquier servidor stdio:

```bash
npx @modelcontextprotocol/inspector trafico mcp
```

En Windows el `command` de la configuración puede necesitar la ruta completa,
`C:\Users\<tú>\.local\bin\trafico.exe`, porque el cliente MCP no siempre hereda el `PATH`
de tu shell.

## Conectar el agente

El binario ya instalado es todo lo que hace falta: en stdio el servidor no abre puerto ni pid, escribe
el protocolo en stdout y lee en stdin (diagnósticos solo en stderr, P-01). El modo HTTP, el único que
abre un puerto, se explica más abajo.

### Si tu cliente tiene CLI, es una línea

| Cliente | Comando |
| --- | --- |
| Claude Code | `claude mcp add trafico --scope user -- trafico mcp` |
| Codex CLI | `codex mcp add trafico -- trafico mcp` (escribe `~/.codex/config.toml`) |
| Gemini CLI | `gemini mcp add -s user trafico trafico mcp` |
| Grok Build | `grok mcp add trafico -- trafico mcp` (escribe `[mcp_servers.trafico]` en `~/.grok/config.toml`) |
| Muse Code | Sin subcomando `add`: se declara en `~/.config/muse/settings.json` (ver abajo) |
| VS Code / Copilot | `code --add-mcp '{"name":"trafico","command":"trafico","args":["mcp"]}'` |

En Claude Code, `claude mcp list` debe responder `trafico: trafico mcp - ✔ Connected`: esa marca sale de
un handshake real contra el binario, así que si dice Connected el servidor arranca y contesta.

El resto de los clientes se configura con el JSON de abajo.

Todos comparten la misma forma, y VS Code es la excepción al nombre de la clave: su
`.vscode/mcp.json` usa `servers`, no `mcpServers`.

### Claude Desktop

`claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "trafico": {
      "command": "trafico",
      "args": ["mcp"]
    }
  }
}
```

### Cursor

`~/.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "trafico": {
      "command": "trafico",
      "args": ["mcp"]
    }
  }
}
```

### Pi

`~/.pi/agent/mcp.json` para servidores de usuario, o `.pi/mcp.json` en el proyecto (se lee tras
conceder confianza al proyecto). El formato es el mismo `mcpServers`, y `pi mcp list` lo valida:

```json
{
  "mcpServers": {
    "trafico": {
      "command": "trafico",
      "args": ["mcp"]
    }
  }
}
```

En cualquiera de los tres la config usa `trafico mcp` sin flags: el transporte por defecto es stdio,
que es el que estos clientes lanzan, y no hay ningún token. El servidor hereda la configuración del
usuario (`$XDG_CONFIG_HOME/trafico-cli/config.toml`): feeds, lugares guardados y rutas son los mismos
que usa la CLI. Las ubicaciones, rutas y lugares guardados nunca salen de la máquina: el servidor
responde al cliente MCP que ya controla el usuario, no abre sinks.

### Grok Build

La TUI de Grok lee sus servidores de `[mcp_servers]` en `~/.grok/config.toml`, y el subcomando escribe
la entrada por vos:

```bash
grok mcp add trafico -- trafico mcp
grok mcp list          # ¿quedó registrado?
grok inspect --json    # qué configuración descubre para este directorio
```

A mano queda igual de corto:

```toml
[mcp_servers.trafico]
command = "trafico"
args = ["mcp"]
enabled = true
startup_timeout_sec = 30   # default 30
tool_timeout_sec = 6000    # default 6000
```

Dos detalles del cliente: en el `.grok/config.toml` del proyecto sólo se leen `[mcp_servers]`,
`[plugins]` y `[permission]`, así que el resto va en el archivo de usuario; y su superficie de escritorio
(Agents Window) lee `~/.cursor/mcp.json` por compatibilidad, o sea que la receta de Cursor de arriba
también le sirve.

### Muse Code

Muse Code no tiene subcomando para agregar servidores: se declaran en el bloque `mcp_servers` de
`~/.config/muse/settings.json` (o `$XDG_CONFIG_HOME/muse/settings.json` cuando la variable está
definida). Cada servidor lleva el `transport` explícito:

```json
{
  "schema_version": 1,
  "mcp_servers": {
    "trafico": {
      "transport": "stdio",
      "command": "trafico",
      "args": ["mcp"],
      "enabled": true,
      "mode": "optional"
    }
  }
}
```

- `schema_version` no es decoración: sin esa clave Muse Code rechaza el archivo al arrancar. Si ya
tenés un `settings.json`, agregá la clave una vez y dejá el resto como está.
- `mode` por defecto es `required`: si `trafico` no está en el `PATH`, la sesión entera aborta.
`optional` lo saltea con un aviso, que es lo que querés para una herramienta de consulta.
- Las herramientas llegan con prefijo `mcp__trafico__<tool>`, y `/mcp` dentro de una sesión lista el
inventario conectado. `muse mcp login` es sólo para servidores remotos, no para éste.

### Transporte HTTP (sin sesiones)

Un cliente que no lanza procesos locales pero sí habla HTTP —o uno que corre en otra máquina de tu
red— puede apuntar al mismo servidor por **streamable HTTP**:

```bash
trafico mcp --http                                    # escucha en 127.0.0.1:7331
trafico mcp --http --bind 127.0.0.1:9000 --token "$TRAFICO_MCP_TOKEN"
```

```json
{
  "mcpServers": {
    "trafico": {
      "url": "http://127.0.0.1:7331/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

- **Loopback por defecto.** Una dirección que no sea de loopback no arranca sin `--token` (o
  `TRAFICO_MCP_TOKEN`): el servidor se niega, no advierte.
- El endpoint se anuncia por **stderr** y stdout queda vacío, igual que en stdio (P-01).
- En modo HTTP **`rutas` no está en la lista**: devuelve nombres de rutas y lugares guardados, y eso no
  sale por un puerto. Las otras cinco herramientas sí, porque devuelven datos públicos de la DGT.
- El token no se imprime ni se guarda: si querés uno, lo generás vos (`openssl rand -hex 32`).
- El servidor no guarda sesiones: un `GET` a `/mcp` responde 405 y las respuestas son JSON.
- Detrás de un proxy con TLS el transporte queda cifrado; el binario no negocia certificados.

### Quiénes siguen afuera

Un asistente que vive en una app o en la nube —Grok fuera de la TUI, Instinct— no alcanza ni siquiera
el modo HTTP: no puede llegar a tu `127.0.0.1`. Conectarlo pide un endpoint público con TLS y OAuth, que
es otra ola y otra decisión, porque cambia quién puede preguntar por las carreteras. Instinct suma otro
motivo: no publica documentación para desarrolladores ni pantalla de MCP personalizado, así que tampoco
hay contrato que seguir.

## Herramientas (v1, solo lectura)

| Herramienta | Equivale a | Qué puede pedir |
|---|---|---|
| `incidencias` | `trafico incidents --json` | `road`, `pk_from`, `pk_to`, `direction`, `province`, `type`, `severity`, `status`, `from`/`to` (instantes RFC3339), `limit`, `sort`, `near` + `radius_km` |
| `paneles` | `trafico signs --json` | `road`, `direction`, `province`, `limit` |
| `radares` | `trafico radars --json` | `road`, `direction`, `province`, `limit` |
| `tramos` | `trafico sections --kind <kind> --json` | `kind` (obligatorio: `invive` o `animals`), `road`, `direction`, `province`, `limit` |
| `rutas` | `trafico route list --json` (sin `name`) / `trafico route check --json` (con `name`) | `name` (opcional) |
| `estado_feeds` | `trafico feeds list --json` (sin `check`) / `trafico feeds status --json` (con `check`) | `check` (booleano, opcional) |

Detalles que el agente debe saber:

- Toda respuesta lleva `attribution` y `meta.published_at`; el `published_at` es `null` en los feeds
  que no publican fecha (radares, tramos): `null`, nunca una fecha inventada.
- Los filtros son los mismos que en la CLI, con dos formas de llamar: el rango de punto kilométrico
  va como `pk_from`/`pk_to` numéricos (no como el texto `100-140` del flag) y la ventana de
  fechas son instantes RFC3339 (`2026-01-17T00:00:00Z`), porque el agente es quien calcula «el
  fin de semana».
- Los errores de uso llegan como error de herramienta (`isError`) con el mismo mensaje en español
  que imprimiría la CLI.
- Hay las cuatro recetas de la guía del agente (§6.4 de `docs/ARRANQUE.md`) como **prompts**
  (`estado-carretera`, `mi-ruta`, `obras-fin-de-semana`, `paneles`), y los JSON Schemas publicados
  como **resources** (`trafico://schemas/<nombre>`), para que el agente los descubra por el protocolo.

## Solo lectura, con la puerta abierta

Viene de decisión del usuario (ODD ola-7-mcp L2: «lecturas pero deja la puerta abierta a rutas y
vigilancia»):

- El **registro de herramientas** lleva una marca `Mutating` por herramienta; el servidor no expone
  ninguna herramienta marcada como de escritura, y un test falla si la v1 expone una. La puerta está
  abierta en código y en test, no en una nota al pie.
- **Escribir rutas y vigilancias es el punto de extensión documentado** (y aún sin implementar vía
  MCP): las funciones que correspondería exponer (`app.AddRoute`, `app.RemoveRoute`, el ciclo de
  vigilancias) existen en la aplicación y siguen siendo territorio de la CLI. Una futura ola las
  declararía en el registro con `Mutating: true` y con su criterio de confirmación, y sólo entonces
  se expondrían.
- La regla de oro no se mueve: el servidor MCP **no envía ubicaciones, nombres de rutas ni lugares
  guardados a ningún sitio** — lee feeds de la DGT y responde al cliente local.
