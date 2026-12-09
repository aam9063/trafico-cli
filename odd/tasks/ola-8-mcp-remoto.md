# Ola 8 · MCP remoto

Transporte HTTP para clientes que no lanzan binarios locales. Sigue a la ola 7 (stdio) y a
`docs/mcp.md`, que documenta por qué los asistentes en la nube quedaron afuera.

## Specs

- **S1** — «podemos empezar a hacerlo compatible con grok bot, muse, instinct y demás agentes». El
  binario gana un transporte **streamable HTTP** además de stdio, para que un cliente que no puede
  lanzar procesos locales alcance el mismo servidor: las mismas herramientas, el mismo contrato JSON y
  el mismo `attribution`. Ningún cliente aprende dos formatos.
- **S2** — «bind a loopback por defecto». Sin flags, `trafico mcp --http` escucha en `127.0.0.1` y en
  nada más. Una dirección no-loopback no arranca sin token explícito: el servidor se niega, no advierte.
- **S3** — «auth por token». El token lo provee el usuario (`--token` o `TRAFICO_MCP_TOKEN`); el binario no inventa secretos ni los persiste. Cada request lo presenta como `Authorization: Bearer <token>`, se compara en tiempo constante y no aparece nunca en stdout, en stderr ni en logs. En loopback el token es opcional; fuera de loopback es obligatorio (S2).
- **S4** — «regla de oro intacta». En modo remoto **`rutas` no se expone**: ni nombres de rutas ni
  lugares guardados salen de la máquina por un puerto. Las otras cinco herramientas sí, porque
  devuelven datos públicos de la DGT y nada del usuario. La exclusión es código y test, no una nota.
- **S5** — El servidor no desactiva las defensas que trae el SDK y les suma la suya: rechaza una
  petición cuyo `Origin` no sea vacío ni local, y deja activa la protección de DNS rebinding del
  transporte (una petición que llega por loopback con un `Host` no local se rechaza con 403).
- **S6** — P-01 sigue en pie. En modo HTTP el protocolo no viaja por stdout, así que stdout queda libre
  y **vacío**: endpoint, token y diagnósticos van a stderr, nunca a la salida estándar.
- **S7** — Límites explícitos: tamaño máximo de cuerpo, timeout por request y máximo de sesiones
  concurrentes. Sin límites, un servidor local es un agujero de memoria.
- **S8** — **OAuth queda fuera de esta ola**, con motivo escrito: un asistente en la nube necesita un
  endpoint público con TLS, un servidor de autorización y consentimiento por cliente. Eso no es una
  flag: es infraestructura, y además cambia quién puede preguntar por las carreteras. Abrirlo necesita
  su propia ola y su propia decisión del usuario.
- **S9** — Ningún test de PR toca la red externa. Las sesiones HTTP se prueban contra `httptest` sobre
  loopback, con las fixtures y el fetcher falsos que ya usa la suite.
- **S10** — Los recetarios de `docs/mcp.md` y `README.md` se actualizan en la misma ola: un cliente con
  `type: "http"` apuntando a `http://127.0.0.1:<puerto>/mcp`, y la lista de quién queda afuera y por qué.

## Alcance medido

- **El transporte no hay que inventarlo.** `github.com/modelcontextprotocol/go-sdk@v1.8.0` (ya en
  `go.mod`) trae `NewStreamableHTTPHandler` y `StreamableHTTPOptions` en `mcp/streamable.go`, con
  `Stateless`, `JSONResponse`, `MaxRequestBodyBytes` (4 MiB por defecto), `SessionTimeout` y
  `DisableLocalhostProtection` — que viene **activa**: rechaza con 403 una petición que entra por
  loopback con un `Host` no local, que es el ataque de DNS rebinding. El cliente HTTP del SDK existe en
  el mismo archivo (`StreamableClientTransport`), con `DisableStandaloneSSE` para no abrir el stream de
  GET contra un servidor sin sesiones. La ola no suma dependencias ni toca el release de tres targets.
- **La costura existe.** `internal/app` sigue siendo la única puerta de consultas; el modo remoto es otra
  presentación encima, igual que la CLI, la TUI y el stdio.
- **La exclusión de `rutas` ya tiene dónde vivir.** `internal/mcp/registry.go` declara cada herramienta
  con su marca y `exposeTools` ya filtra; el modo remoto añade un segundo criterio al mismo filtro en vez
  de una lista aparte.
- **La configuración ya tiene dónde vivir.** `$XDG_CONFIG_HOME/trafico-cli/config.toml` ya guarda feeds,
  lugares y rutas: el token va ahí, no en una tercera convención.

## Decisiones

- **Una flag y un modo, no dos servidores.** `trafico mcp` sigue siendo stdio sin flags (la v1 no cambia);
  `trafico mcp --http` abre el transporte nuevo. Dos binarios o dos subcomandos habrían duplicado la
  superficie de ayuda y de tests.
- **Stateless y JSON.** El servidor es de solo lectura: `Stateless` evita estado por sesión y
  `JSONResponse` devuelve `application/json` en vez de un stream SSE, así que no hay GET persistente que
  mantener ni timeout de escritura que mate una respuesta abierta.
- **Cross-origin por middleware, no por la opción deprecada.** Se envuelve el handler con
  `http.NewCrossOriginProtection()` y se deja la opción `CrossOriginProtection` del SDK sin usar, que es
  lo que el propio SDK recomienda.
- **Solo streamable HTTP.** `NewSSEHandler` existe pero SSE es el transporte viejo; documentarlo sería
  invitar a configurar algo que el ecosistema está dejando atrás.
- **Sin TLS adentro.** El proceso no negocia certificados: si alguien quiere TLS, pone un proxy delante
  y eso es su decisión documentada, no un modo del binario con rutas de claves y renovación.
- **Fallar cerrado.** Dirección no-loopback sin token, `Origin` de navegador, cuerpo demasiado grande o
  auth ausente terminan en `401`/`403`/`413` con mensaje en español, no en arranque con advertencia.

## Tasks

| ID | Spec | Descripción | Rama | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2 | `trafico mcp --http`: flags `--http`/`--bind`/`--token`, bind a loopback, handler streamable stateless con `JSONResponse`, y test de arranque/cierre | `tr/ola-8-mcp-remoto` | `b910e78` (transporte) + `a3d8969` (flags) |
| T2 | S3, S5, S7 | Auth bearer en tiempo constante, `Origin` vía `http.NewCrossOriginProtection`, límite de cuerpo, timeout por request y tope de concurrencia, con tests de rechazo | `tr/ola-8-mcp-remoto` | `b910e78` |
| T3 | S4 | Exclusión de `rutas` en modo remoto dentro de `exposeTools`, y test que falla si aparece | `tr/ola-8-mcp-remoto` | `b910e78` |
| T4 | S6 | Endpoint y token por stderr, stdout vacío, y test que lo pinea | `tr/ola-8-mcp-remoto` | `b910e78` + `a3d8969` |
| T5 | S9 | Sesiones HTTP completas contra `httptest`: handshake, `tools/list`, una llamada real, `401` sin token | `tr/ola-8-mcp-remoto` | `b910e78` |
| T6 | S10 | Recetas nuevas en `docs/mcp.md` y `README.md`: cliente HTTP local, quién queda afuera y por qué | `tr/ola-8-mcp-remoto` | `aa234a7` |

## Log

- **L1** — «Haz un recap de que integraciones tiene el mcp (para qué agentes está disponible) y podemos
  empezar a hacerlo compatible con grok bot, muse, instinct y demás agentes».
- **L2** — Respuesta del usuario sobre Instinct: «es este https://instinct.com/». El relevamiento lo
  ubica como asistente personal invite-only, sin documentación para desarrolladores ni pantalla de MCP
  personalizado: no hay cliente que configurar.
- **L3** — Alcance elegido: «Recetas + verificación de handshake real», con «Solo Grok y Muse por ahora».
  Entregado en PR #88 (recetas de Grok Build y Muse Code, mergeado a `dev`).
- **L4** — Decisión de alcance del usuario: «Abrir la ola de transporte remoto», que la define como
  «spike y diseño: flag de transporte, bind a loopback por defecto, auth por token y regla de oro
  intacta», asumiendo que «es cambio de alcance y toca la superficie de seguridad».
- **L5** — Verificación de cierre: `internal/mcp` y `internal/cli` en verde; sesión HTTP real contra el
  binario (initialize `200`, cinco herramientas sin `rutas`, `estado_feeds` con `attribution` y
  `meta.published_at`, `401` con y sin challenge, `405` en un GET, stdout vacío, token ausente de toda
  salida); `--bind` sin `--http` y `--http` fuera de loopback sin token salen con código 2. Dos
  correcciones propias antes del commit: `RunHTTP` esperaba al contexto con el servidor ya detenido
  (deadlock en la ruta de error) y el anuncio por stderr anidaba paréntesis.
