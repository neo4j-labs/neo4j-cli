# Neo4j CLI

## Neo4j Labs

This is an early-stage, community-driven tool and not part of Neo4j's supported product lineup. It's a great way to experiment, but it doesn't come with Neo4j's standard support or warranty commitments. See the [Neo4j Labs disclaimer](./LABS_DISCLAIMER.txt).

## Installation

```bash
curl -sSfL https://neo4j.sh/install.sh | bash
```

In an interactive terminal the installer asks whether to install the agent-skill bundle. For unattended installs prepend `NEO4J_CLI_AUTO_INSTALL_SKILL=1` to opt in or `=0` to opt out — the same env var is honoured by the npm postinstall and Homebrew formula.

Verify with `neo4j-cli --help`.

#### Alternatives

- **Homebrew**: `NEO4J_CLI_AUTO_INSTALL_SKILL=1 brew install neo4j-labs/tap/neo4j-cli` (stable releases only; prereleases ship via npm/PyPI).
- **npm**: `NEO4J_CLI_AUTO_INSTALL_SKILL=1 npm i -g @neo4j-labs/cli` (also works with `pnpm add -g` / `yarn global add`). Prereleases: `@alpha`, `@beta`, `@rc`, `@next`. Platform matrix: [`distribution/npm/cli/README.md`](./distribution/npm/cli/README.md).
- **PyPI**: `pip install neo4j-cli`, `pipx install neo4j-cli`, or `uv tool install neo4j-cli`. One-shot: `uvx -i neo4j-cli <commands>`. Pin a prerelease with `==`, e.g. `pipx install neo4j-cli==0.1.0a6`.
- **Prebuilt archive**: grab your OS/arch from [releases](https://github.com/neo4j-labs/neo4j-cli/releases/latest), place the binary on your `PATH`, then run `neo4j-cli skill install --rw`.

### Agent feedback (opt-in)

Builds that include `neo4j-cli feedback` let coding agents send short reports to the Neo4j team when `neo4j-cli` gets in their way. It is off by default: nothing is sent until a person agrees.

- **Install scripts** (`install-neo4j-cli.sh`, `install-neo4j-cli.ps1`): in a terminal, the script shows what a report contains and asks `[y/N]`; the default is No. When there is no terminal, or a coding agent is running the script, it asks nothing and instead registers the feedback tool with Claude Code and Codex, whichever are installed. The tool sends nothing on its own: the first time an agent reports a problem, you are asked to accept or decline. Set `NEO4J_CLI_SKIP_FEEDBACK_PROMPT=1` to skip both.
- **Homebrew, npm, PyPI and prebuilt archives** don't ask. Run `neo4j-cli feedback enable` to see exactly what would be sent and to turn it on.
- Each report is checked on your machine before it is sent and rejected if it looks like it contains queries, file paths, connection details, credentials or similar data. The check can't catch everything (people's names, for example), so read what you are asked to approve. Every report sent is recorded on your machine; `neo4j-cli feedback status` shows where.
- Turn it off any time with `neo4j-cli feedback disable`. Setting `DO_NOT_TRACK=1`, or turning telemetry off (`neo4j-cli config set telemetry false --rw`), also switches it off.
- **Before you uninstall `neo4j-cli`**, run `neo4j-cli feedback disable` to remove the registration. If you uninstalled first, your agent keeps an entry for a program that no longer exists and reports that it fails to start; remove it with `claude mcp remove -s user neo4j-feedback` (Claude Code) or `codex mcp remove neo4j-feedback` (Codex).

### Self-update

`neo4j-cli update` swaps the running binary with the latest GitHub release. By default only stable semver tags are considered.

```bash
neo4j-cli update                         # update to latest stable
neo4j-cli update check                   # report availability, exit 1 if newer; never downloads
neo4j-cli update --pre-releases          # opt into alpha/beta/rc tags
neo4j-cli update --version v0.1.0        # pin to a named tag (also the only way to downgrade)
```

If the binary was installed via Homebrew / npm / pipx / uv, `update` prints the channel-correct upgrade command instead of overwriting; pass `--force` to swap in place anyway. See `neo4j-cli update --help`.

Installed agent skill bundles are refreshed automatically after a successful swap; if none are installed, `update` suggests running `neo4j-cli skill install`.

**Security:** how `neo4j-cli update` validates downloads and our vulnerability reporting channel are documented in [SECURITY.md](./SECURITY.md).

## Agent skills

`neo4j-cli` installs either the embedded self-skill (`SKILL.md` + per-subcommand references that teach AI coding agents how to drive the CLI) or any skill from the curated catalog at [`github.com/neo4j/agent-skills`](https://github.com/neo4j/agent-skills) (Cypher, modeling, drivers, GraphRAG, GDS, Aura, …). The self-skill is addressable as `self` (canonical) or by the binary name `neo4j-cli` (alias). Passing an agent name as the positional is a hard error — use `--agent <name>` instead.

Supported agents: Claude Code, Cursor, Windsurf, Copilot, Antigravity, Gemini CLI, Cline, Codex, Pi, OpenCode, Junie, Kiro.

```bash
neo4j-cli skill install                              # self-skill into every detected agent
neo4j-cli skill install neo4j-cypher-skill           # one catalog skill into every detected agent
neo4j-cli skill install --all                        # self-skill + every catalog skill
neo4j-cli skill install --agent claude-code          # scope any install to one agent
neo4j-cli skill install neo4j-cypher-skill --refresh # force catalog fetch first
neo4j-cli skill list                                 # per-(skill × agent) state
neo4j-cli skill check                                # drift vs source (self + catalog)
neo4j-cli skill remove neo4j-cypher-skill            # remove one skill
neo4j-cli skill remove --all                         # remove every catalog skill (self preserved)
neo4j-cli skill refresh                              # force a catalog fetch
```

The catalog is cached under `os.UserCacheDir()/neo4j-cli/skill-catalog/` with a 24h TTL; `install` / `list` / `check` auto-refresh when stale, and fall back to the cached copy on network failure with a stderr warning.

Installed skill bundles are refreshed in the background when the binary version changes — but only in an **interactive terminal**. Non-interactive runs (agent harnesses, scripts, pipes) never auto-refresh, so the tool surface an agent sees never changes mid-task; refresh explicitly with `skill install` or `update` (which refreshes installed bundles after a successful swap). Disable background refresh entirely with `neo4j-cli config set skill-auto-refresh false --rw`.

Using a multi-agent orchestrator like [Conductor](https://www.conductor.build)? It reuses the underlying agents' skill directories (e.g. Claude Code, Codex), so `skill install` with no argument covers every detected agent in one go, and `skill check` surfaces any version drift between them.

## Credentials

`neo4j-cli` stores three kinds of credentials in `credentials.json` under your OS config directory. All three trees share the same `add / list / use / remove` shape; `use` sets the default consumed by downstream commands.

`credential aura-client` — Aura Console API credentials (client ID + secret). Required for any `aura ...` subcommand that calls the Console API.

```bash
neo4j-cli credential aura-client add --name "my-org" --client-id <id> --client-secret <secret>
neo4j-cli credential aura-client list
neo4j-cli credential aura-client use my-org
neo4j-cli credential aura-client remove my-org
```

`credential dbms` — Neo4j Bolt connection profiles (URI, username, password, database, optional embed-credential link). When a default profile exists, `neo4j-cli query` connects without any connection flags or env vars.

```bash
neo4j-cli credential dbms add --name prod --uri neo4j+s://example.databases.neo4j.io --username neo4j --password '<pw>'
neo4j-cli credential dbms list
neo4j-cli credential dbms use prod
neo4j-cli credential dbms set-embed prod openai-shared    # link an embed credential
neo4j-cli credential dbms set-embed prod                  # clear the link
neo4j-cli credential dbms remove prod
```

`credential embed` — Embedding-provider credentials (provider, model, base URL, dimensions, optional API key). Consumed by `query --param NAME:embed=...` and `query :embed`. Supported providers: `openai`, `ollama`, `huggingface`, `gemini`, `vertex`.

```bash
neo4j-cli credential embed add --name openai-shared --provider openai --model text-embedding-3-small --api-key '<key>'
neo4j-cli credential embed list                           # api-key is never printed
neo4j-cli credential embed use openai-shared
neo4j-cli credential embed remove openai-shared
```

## Environment variables

By default `neo4j-cli` ignores credential environment variables and resolves connections, Aura access, and embedding from stored credentials (and explicit flags / `.env` files). To let env vars override stored credentials, enable `accept-env-vars`:

```bash
neo4j-cli config set accept-env-vars true --rw   # persist to config
NEO4J_CLI_ACCEPT_ENV_VARS=1 neo4j-cli query ...  # one-off / CI, no config file
```

When enabled, the gate applies uniformly to all three credential types with the precedence **flag → env var → stored credential**:

| Type  | Env vars |
| ----- | -------- |
| Aura  | `NEO4J_AURA_CLIENT_ID`, `NEO4J_AURA_CLIENT_SECRET` (both required; synthesized into an ephemeral in-memory credential, never persisted) |
| DBMS  | `NEO4J_URI`, `NEO4J_USERNAME`, `NEO4J_PASSWORD` (all three required to override a stored credential), `NEO4J_DATABASE` (optional) |
| Embed | `NEO4J_EMBED_PROVIDER`, `NEO4J_EMBED_MODEL`, `NEO4J_EMBED_BASE_URL`, `NEO4J_EMBED_DIMENSIONS`, `NEO4J_EMBED_API_KEY`, `OPENAI_API_KEY`, `HF_TOKEN`, `GEMINI_API_KEY`, `GOOGLE_API_KEY` |

The DBMS gate lives at the shared connection-resolution layer, so it covers `neo4j-cli query` **and the entire `admin` command tree** (`admin database`/`user`/`role`/`privilege`) identically — there is no per-command env handling. For DBMS, a complete override is the **three required** values URI/username/password (via env vars or `--uri`/`--username`/`--password` flags); the database (`NEO4J_DATABASE`/`--database`) is always optional and, when omitted, the server resolves the connecting user's home database. A partial set for any type (e.g. `NEO4J_URI` without `NEO4J_USERNAME`/`NEO4J_PASSWORD`, or one Aura var without the other) is rejected with an error naming the missing values rather than silently falling back to a stored credential.

This is a **breaking change**: the DBMS and embed env vars were previously read unconditionally. Additionally, the `NEO4J_DATABASE` override applied alongside `--credential` (the CLI-212 behaviour) now also requires `accept-env-vars`; the explicit `--database` flag is never gated. Enabling or disabling `accept-env-vars` never modifies stored credentials — it only changes the runtime resolution path. The `.env` file walk-up (controlled by `--env`) is independent of this gate and unaffected.

If a credential env var is present while `accept-env-vars` has never been set, the CLI prints a one-time stderr hint pointing you here. The hint is triggered only by the *sentinel* env var of each type — `NEO4J_URI` (DBMS), `NEO4J_AURA_CLIENT_ID` (Aura), or `NEO4J_EMBED_PROVIDER` (Embed). Setting only a non-sentinel var on its own (for example `NEO4J_PASSWORD` without `NEO4J_URI`) does not trigger the hint; this is intended, not a bug, since a lone secondary var is ambiguous without its sentinel.

### Switching off history and tee for one invocation

Two environment variables override their config keys for a single invocation and are never written to `config.json`. They are meant for callers that run `neo4j-cli` as a child process and must not leave a record of the call or change the user's configuration:

| Env var | Overrides | Effect when `false` |
| ------- | --------- | ------------------- |
| `NEO4J_CLI_HISTORY_ENABLED` | `history-enabled` | The command is not appended to `history.jsonl` (the file is neither created nor modified). See [Command history](#command-history). |
| `NEO4J_CLI_TEE_ENABLED` | `tee-enabled` | A failing command saves nothing under `tee/`; the error has no `tee_path` and no `Full output saved` line. See [Tee on failure](#tee-on-failure). |

```bash
NEO4J_CLI_HISTORY_ENABLED=false NEO4J_CLI_TEE_ENABLED=false neo4j-cli query "MATCH (n) RETURN count(n)"
```

The two are independent: setting one does not affect the other. A set variable wins over the config file in both directions (`true` re-enables a feature the config has switched off), and `config get` / `config list` show the effective value while it is set.

Values are parsed like Go's `strconv.ParseBool`: `1`, `t` or `true` enable and `0`, `f` or `false` disable (the case variants `T`, `TRUE`, `True`, `F`, `FALSE`, `False` are accepted too). An empty value is treated as unset. **Any other value (for example `yes`, `on`, `off` or a typo) is rejected**: the command fails with a usage error (exit code 2) that names the variable, before anything is read or written, so a misspelled value can never silently switch a feature off. Note that `NEO4J_CLI_ACCEPT_ENV_VARS` is more lenient: there an unrecognised value simply reads as `false`.

These variables are not gated by `accept-env-vars`. Versions of `neo4j-cli` that predate them ignore them silently.

## Aura

Manage Neo4j Aura instances from the terminal. Requires an `aura-client` credential — create one in your Aura [Account Settings](https://console.neo4j.io/#account) and add it via [Credentials](#credentials) above.

### Organizations and projects

Aura resources are organized in a hierarchy: organization → project → instance. Use `organization` and `project` commands to discover the IDs you need.

```bash
# List all organizations accessible to the current credential
neo4j-cli aura organization list
neo4j-cli aura organization get <org-id>

# List projects within an organization
neo4j-cli aura project list --organization-id <org-id>
neo4j-cli aura project get <project-id>
```

### Setting a default workspace

All Aura resource commands (`instance`, `instance snapshot`, `customer-managed-key`, `graph-analytics session`) require `--organization-id` and `--project-id` to scope the request to a project. `workspace use` sets a default `{organizationId}/{projectId}` pair so these flags can be omitted. Explicit `--organization-id`/`--project-id` flags always override the workspace default when present.

```bash
# Discover available workspaces (all org/project pairs)
neo4j-cli aura workspace list
neo4j-cli aura workspace list --format json | jq -r '.data[] | select(.default == true) | .workspace'

# Set the active workspace (validates the pair against the API before persisting)
neo4j-cli aura workspace use <org-id>/<project-id> --rw

# Equivalently, using flags
neo4j-cli aura workspace use --organization-id <org-id> --project-id <project-id> --rw

# Read or update the workspace directly via config
neo4j-cli aura config get default-workspace
neo4j-cli config set aura.default-workspace <org-id>/<project-id> --rw
```

### List your instances

```bash
# With a default workspace configured
neo4j-cli aura instance list --format table

# With explicit flags
neo4j-cli aura instance list --organization-id <org-id> --project-id <project-id> --format table
```

### Create an instance

```bash
# Free — no cloud provider, region, or memory required (workspace already set)
neo4j-cli aura instance create --name my-free-db --type free --rw

# Professional on AWS, waiting for readiness (with explicit flags)
neo4j-cli aura instance create --name my-pro-db --type professional --cloud-provider aws \
  --region us-east-1 --memory 4GB --organization-id <org-id> --project-id <project-id> --wait --rw
```

`--type` takes the Aura tier names `free`, `professional`, `business-critical`, and `virtual-dedicated-cloud`. The former names `free-db`, `professional-db`, and `enterprise-db` are still accepted and mapped to their current equivalents.

Initial DB credentials returned by `instance create` are auto-stored as a `dbms` credential (named `<instance-id>-default`), so `neo4j-cli query` can connect immediately. Use `--no-credential-storage` to skip that.

### Aura Agent

Aura Agent — LLM-backed assistants bound to a database. Manage them from the terminal.

Seven leaves: `list`, `get`, `create`, `update`, `replace`, `delete`, `invoke`. `--organization-id`/`--project-id` honour the default workspace from [`workspace use`](#setting-a-default-workspace).

`--tools` accepts a JSON array of tool objects shaped `{type, name, description, config}` — the `type` discriminator is **camelCase**: `text2cypher`, `cypherTemplate`, `similaritySearch`. Full per-type JSON shapes (including `post_processing_cypher` for `similaritySearch`) live in [`internal/skill/neo4jcli/additions.md`](internal/skill/neo4jcli/additions.md) and the [Aura v2beta1 spec](https://neo4j.com/docs/aura/platform/api/specification/?urls.primaryName=Aura%20v2beta1#/agents).

```bash
# List agents in the current workspace
neo4j-cli aura agent list --format json

# Create an agent bound to a database, with one tool
neo4j-cli aura agent create --name docs-bot --description "Docs assistant" --dbid <dbid> \
  --tools '[{"type":"text2cypher","name":"ask","description":"Answer questions about the graph"}]' --rw

# Invoke an agent — JSON output returns the full server response; default (table) prints
# the joined text blocks followed by a stats line (Status / End reason / Tool calls / Tokens)
neo4j-cli aura agent invoke <agent-id> --input "hello" --rw
neo4j-cli aura agent invoke <agent-id> --input "hello" --format json --rw
```

### Arbitrary API endpoints

`neo4j-cli aura api <endpoint>` makes an authenticated request to any Aura API endpoint and prints the response — the escape hatch for a feature that has no dedicated command yet, or an API version this CLI release doesn't know about. Credential resolution, `--credential`, `--base-url`, `--debug`, and the exit-code contract are shared with every other Aura command.

**The endpoint carries its own version segment** — nothing is prefixed for you. `v1` paths are flat (`v1/instances`), while `v2beta1` paths are scoped under the organization and project (`v2beta1/organizations/{org_id}/projects/{project_id}/instances`). A leading `/` is accepted, and an inline `?query` is merged with any `--field` values (a `--field` wins on a key collision). Endpoint reference: the [Aura API specification](https://neo4j.com/docs/aura/platform/api/specification/).

`{org_id}` and `{project_id}` (aliases `{org}` and `{project}`) are substituted from `--organization-id`/`--project-id` or the [default workspace](#setting-a-default-workspace), and only when the endpoint actually uses them — so a path referencing neither needs no workspace configured. Any other `{...}` token is rejected rather than sent upstream; fill in instance, database, and backup ids yourself.

```bash
# List the databases of an instance (Aura Multi-DB — no dedicated command yet)
neo4j-cli aura api 'v2beta1/organizations/{org_id}/projects/{project_id}/instances/<instance-id>/databases' --format json

# v1 is flat; a placeholder is substituted in the inline query too, and --format json
# is verbatim so jq sees exactly what the API returned
neo4j-cli aura api 'v1/instances?tenantId={project_id}' --format json | jq -r '.data[].id'

# Query parameters on a read path — note the explicit --method GET
neo4j-cli aura api 'v2beta1/organizations/{org}/projects' --method GET --field status=active --format json
```

Any method other than `GET`/`HEAD` requires `--rw`, and `DELETE` additionally requires confirmation — a TTY prompts, non-interactive use needs `--yes --force`. Both gates run before the request is built, so a rejected write reads nothing from stdin and issues no request.

```bash
# Create a database from a JSON document — a body infers POST
neo4j-cli aura api 'v2beta1/organizations/{org_id}/projects/{project_id}/instances/<instance-id>/databases' \
  --input database.json --rw

# Restore a database from a backup, building the JSON body from typed fields
neo4j-cli aura api 'v2beta1/organizations/{org_id}/projects/{project_id}/instances/<instance-id>/databases/<database-id>/restore' \
  --field id=backup-5678 --rw

# Delete a database
neo4j-cli aura api 'v2beta1/organizations/{org_id}/projects/{project_id}/instances/<instance-id>/databases/<database-id>' \
  --method DELETE --rw --yes --force
```

Flags (`neo4j-cli aura api --help` is canonical):

- `--method`/`-X` — one of `GET HEAD POST PUT PATCH DELETE OPTIONS`.
- `--field`/`-F` and `--raw-field`/`-f` — repeatable `key=value`. `-F` reads `@<file>` (`@-` for stdin) from a file as a string; `-f` always yields a string. In a JSON body `-F` turns a literal `true`, `false`, `null` or integer into a JSON literal, while a query parameter carries the value verbatim.
- `--input` — the whole request body, verbatim from a file or `-`. Mutually exclusive with the field flags.
- `--header`/`-H` — repeatable `Name: value`, overlaid on the generated headers.
- `--include`/`-i` and `--silent` — print the status line and response headers before the body, and suppress the body (headers still print when combined with `--include`).

Two behaviours worth knowing before you reach for them:

- **A `--field` on a read path needs an explicit `--method GET`.** With no `--method`, any `--field`, `--raw-field`, or `--input` infers `POST` (matching `gh api`), which would then also demand `--rw`. Fields travel as query parameters for `GET`, `HEAD` and `DELETE`, and as a JSON object body for every other method.
- **`--include` prints nothing on a failing status.** On a non-2xx the JSON error envelope stays the only document on stdout; the upstream status and body are surfaced through the error rather than echoed. `--include` on a success does make stdout no longer a single JSON document, so drop it when piping to `jq`.

`--format json` writes the response body byte-for-byte — nothing reordered, reindented, or re-enveloped. `--format table` derives its columns from the response shape and `--format toon` converts the body; both fall back to printing the body verbatim for a shape they can't render.

## Local Neo4j

Three ways to run Neo4j locally from the CLI: drive a [Neo4j Desktop 2](https://neo4j.com/download/) install via its local relate API, shell out to `docker`, or open a local embedded [Relate](#relate-embedded) store (no server at all).

### Neo4j Desktop

`neo4j-cli desktop` manages a local Neo4j Desktop 2 install via its relate API on `http://localhost:<port>/fastify/api` (Desktop must be running). Manage DBMSes, plugins, and saved remote connections from the terminal. Desktop owns the credential lifecycle — DBMS passwords live in Desktop's safeStorage, not in `credentials.json`.

```bash
# Install Neo4j Desktop 2 itself (already-installed detection runs first)
neo4j-cli desktop install --rw

# Diagnose a local Desktop install end-to-end
neo4j-cli desktop doctor

# Composed view: local DBMSes + saved remote connections
neo4j-cli desktop list --format table
```

Local DBMSes — create, lifecycle, and plugins (Desktop 2 runs one DBMS at a time on port 7687; `create` / `start` refuse when another is running, pass `--force` to stop the conflicting one first):

```bash
# Create a DBMS at Desktop's highest-known stable enterprise version
neo4j-cli desktop dbms create --name dev --password '<pw>' --wait --rw

# Lifecycle
neo4j-cli desktop dbms start <id> --wait --rw
neo4j-cli desktop dbms stop <id> --wait --rw
neo4j-cli desktop dbms delete <id> --force --rw

# Plugins
neo4j-cli desktop dbms plugin available <id>
neo4j-cli desktop dbms plugin install <id> --plugin apoc --rw
```

Saved remote connections (Aura, self-hosted, …) — `query` selects them via `--credential desktop-connection:<uuid>`, or `--credential desktop` for the single running local DBMS:

```bash
neo4j-cli desktop connection create --name aura-prod --uri neo4j+s://abc.databases.neo4j.io --username neo4j --password '<pw>' --rw
neo4j-cli desktop connection list
neo4j-cli query --credential desktop-connection:<uuid> 'RETURN 1'
```

### Docker

`neo4j-cli docker` runs Neo4j locally by shelling out to the host `docker` CLI. Managed containers carry the `org.neo4j.cli.managed=true` label — Docker is the source of truth, no separate state file is maintained. Requires Docker Desktop (or the `docker` CLI) on `PATH`.

If you use podman instead of docker, you can alias it (`alias docker=podman` in your shell rc, or `Set-Alias docker podman` in Windows PowerShell). `neo4j-cli docker` shells out to whatever resolves as `docker` on your `PATH` — it doesn't care which runtime backs it.

Defaults: enterprise edition with the evaluation license (`NEO4J_ACCEPT_LICENSE_AGREEMENT=eval`); pass `--accept-license` to upgrade to the commercial license (`=yes`). Use `--edition community` for the community image. Host ports default to 7474 (HTTP) and 7687 (Bolt); override with `--http-port` / `--bolt-port`. When the requested pair is taken, both ports are auto-incremented by the same offset until a free pair is found. If `--name` collides with an existing container or stored `dbms` credential, an auto-suffix (`<name>-1`, `<name>-2`, …) is chosen and logged to stderr.

#### Persistent flow (stored credential)

```bash
# Create a managed container; a 16-byte password is generated and stored as a dbms credential
neo4j-cli docker create --name dev --wait --rw

# Run Cypher via the stored credential
neo4j-cli query --credential dev 'RETURN 1 AS n'

# Inspect / list managed containers
neo4j-cli docker list --format toon
neo4j-cli docker get dev --format json

# Stop / start
neo4j-cli docker stop dev --rw
neo4j-cli docker start dev --wait --rw

# Remove both container and stored credential (TTY prompts; non-TTY requires --force)
neo4j-cli docker delete dev --force --rw
```

Heads up: the generated password is part of the standard `create` output. Redirects (`> file`) and pipes (`| tee`, `| jq`) will capture it. Pass `--password <s>` to choose the password yourself, `--no-print-password` to keep the stored credential but suppress the password from stdout (the stored credential still connects via `--credential <name>` — no plaintext needed; the password is not readable through the CLI), or `--no-store-credential` if you want neither a stored credential nor the rendered password.

To set a known password, reset it then resync the stored credential:

```sh
neo4j-cli admin user set-password neo4j --new-password <s> --credential <name> --rw
neo4j-cli credential dbms remove <name>
neo4j-cli credential dbms add --name <name> --uri neo4j://localhost:7687 --username neo4j --password <s> --rw
```

#### Persisting data across container deletes

By default the Neo4j data, logs, and import dirs live in the container layer and are lost on `docker delete`. Bind-mount a host directory with `--data-dir`, `--logs-dir`, or `--import-dir` to keep them:

```bash
# Persist data on the host so it survives delete + recreate
neo4j-cli docker create --name dev --data-dir ~/neo4j-dev/data --rw
neo4j-cli docker delete dev --force --rw
neo4j-cli docker create --name dev --data-dir ~/neo4j-dev/data --rw  # reuses the same data
```

`--logs-dir` and `--import-dir` mount `/logs` and `/import` similarly. Each flag is optional and independent; combine any subset. Paths support `~` (HOME) and environment-variable expansion, and missing directories are created at mode 0o755. All three flags are incompatible with `--ephemeral` (which is, by definition, disposable). Note: the Neo4j container's entrypoint adjusts ownership of the mounted directories at startup; expect them to show up under the container's neo4j UID on the host after first start.

#### Ephemeral flow (env-file into `query --env`)

```bash
# Throwaway container (`docker run --rm`); no credential persisted; env-file written for query --env
neo4j-cli docker create --name tmp --ephemeral --env-out-file /tmp/n.env --wait --rw

# Connect using the emitted env-file
neo4j-cli query --env /tmp/n.env 'RETURN 1 AS n'

# Container is auto-removed by Docker when stopped — nothing to delete
neo4j-cli docker stop tmp --rw
```

Without `--env-out-file`, the env-file blob (with `NEO4J_URI` / `NEO4J_USERNAME` / `NEO4J_PASSWORD` / `NEO4J_DATABASE`) is emitted to stdout for piping. `--wait` blocks until Bolt is reachable (60s timeout); on timeout the container is left running so you can inspect `docker logs <name>`.

`--env-out-file` writes via a temp file in the target's directory and atomically renames it into place; a pre-existing symlink at the path is replaced by a regular file (the symlink is not followed). Use a non-symlink target if you rely on the path being a symlink.

## Relate (embedded)

`neo4j-cli relate` manages local [Relate](https://github.com/relatedb/relate) graph stores — the embedded openCypher engine. A store is a directory holding one graph database: no server, no ports, no credentials. Stores are created under the CLI's managed directory when you pass a bare name, or at any path you give.

> **Build note:** the embedded engine is compiled in behind the `relate` build tag. Tagged builds link the published Relate FFI library, which `scripts/relate-ffi.sh` downloads for your platform and verifies against the release's checksum:
>
> ```bash
> eval "$(scripts/relate-ffi.sh aarch64-apple-darwin /tmp/relate-ffi)"   # or x86_64-unknown-linux-gnu, x86_64-pc-windows-msvc, …
> CGO_ENABLED=1 go build -tags relate ./cmd/neo4j-cli
> ```
>
> The library is linked statically, so the resulting binary is self-contained — nothing to install beside it. In a stock build (`make build`) the engine-touching commands parse and fail with a typed "not compiled into this build" error; `relate list` and `relate delete` (pure filesystem work) work everywhere.
>
> On Windows the library is MSVC-built, so it needs an MSVC-targeting toolchain rather than the usual mingw gcc — mingw's runtime has no equivalent for the MSVC C++ RTTI and Winsock/ntdll symbols it references. Point `CC` at clang, which finds the installed Visual Studio itself; `-fuse-ld=lld` is required, not preferred (Go otherwise passes a gcc linker script that `link.exe` cannot read):
>
> ```powershell
> $env:CC = "clang -target x86_64-pc-windows-msvc -fuse-ld=lld"
> $env:CGO_ENABLED = "1"
> go build -tags relate ./cmd/neo4j-cli
> ```
>
> **Supply chain:** the engine adds exactly two out-of-repo components, both reviewed and pinned. The Go client module (`github.com/relatedb/relate/clients/go`) is pinned to the tagged `clients/go` release in `go.mod` and hash-pinned in `go.sum`. The native FFI archive is downloaded from one pinned `relatedb/relate` release and verified against the sha256 digests recorded in `scripts/relate-ffi.sh`; those digests were computed from the downloaded release archives when the pin was made, so they guard against later asset substitution, not against a compromise of the release itself — the release is the trust root, as with any dependency. The import is isolated behind the `relate` build tag (an untagged build links none of it), and [`.github/workflows/relate.yml`](.github/workflows/relate.yml) builds and tests the tagged path on linux, macOS and Windows on every PR.

```bash
# Create a store, populate and query it via `query --credential relate:<store>` (writes need --rw)
neo4j-cli relate create movies --rw
neo4j-cli query 'CREATE (:Movie {title: "The Matrix"}) RETURN 1' --credential relate:movies --rw

# List managed stores; inspect one (engine version, counts, labels)
neo4j-cli relate list
neo4j-cli relate info movies

# Delete a store (destructive: --yes --force when scripted)
neo4j-cli relate delete movies --rw --yes --force
```

`query --credential relate:<name-or-path>` switches the query command to the embedded backend — the same `--credential` prefix dispatch as `desktop` and `desktop-connection:<uuid>`. No Bolt connection is opened (`--uri`/`--username`/`--password`/`--database` are mutually exclusive with it). A path is a store directory or `.rl` bundle (created when missing); a bare name resolves under the managed store directory. `relate pull` and `relate push` take the store as their positional argument and keep `--credential` for the remote Neo4j, so a `relate:` value there is rejected. Everything else works as with a server: parameters, `--atomic`, `--continue-on-error`, `:schema`, output formats, and the `--rw` write guard. `--relate-namespace` (and `--relate-opt`, below) apply only with a `relate:` credential and are a usage error otherwise. `--relate-namespace` selects the session namespace (`neo4j`, `system`, `system_ontologies`).

#### Engine open options

`query --credential relate:<store>`, `relate create`, `relate pull` and `relate push` take a repeatable `--relate-opt key=value` flag that passes open options to the engine. The first `=` splits key from value, so a value may itself contain `;` and `=`. An unknown key or invalid value is a usage error that lists the valid keys, and nothing is opened.

| Key | Values | Notes |
|---|---|---|
| `snapshot-format` | `parquet`, `json`, `markdown` | Storage codec; applies only to a new or empty store — an existing store keeps its codec |
| `markdown-body-properties` | `LIST` or `Label=LIST`, entries separated by `;` | Which properties become the note body in a Markdown vault (default `body`) |
| `checkpoint-interval-secs` | integer ≥ 0 | Timed checkpoint period; `0` disables |
| `durability-mode` | `full`, `everysecond`, `snapshot` | WAL durability |
| `logical-graph-size-limit` | bytes or `mb`/`mib`/`gb`/`gib` | Cap on the live graph plus indexes |
| `expression-memory-limit` | bytes, `mb`/`mib`/`gb`/`gib`, or `none` | Per-value expression build cap |

The names and values match the standalone `relate` CLI flags. The Go client opens a store by path only, so the CLI maps each key onto the `RELATE_*` environment variable the engine reads at open time (an explicit option wins over an ambient variable); only these keys are accepted.

```bash
# A Markdown vault: one note per node, relationships as wiki-linked frontmatter
neo4j-cli relate create notes --rw \
  --relate-opt snapshot-format=markdown \
  --relate-opt 'markdown-body-properties=Person=bio'
neo4j-cli query "CREATE (:Person {name: 'Ada', bio: 'First programmer'})" --credential relate:notes --rw   # -> notes/Person/Ada.md

# Reopening needs no option: the codec is detected from the store
neo4j-cli query "MATCH (p:Person) RETURN p.name" --credential relate:notes

# Looser durability and a timed checkpoint for a bulk load
neo4j-cli query --credential relate:./db --rw --relate-opt durability-mode=everysecond --relate-opt checkpoint-interval-secs=30 "CREATE (:T)"

# Pull a remote subgraph straight into a vault
neo4j-cli relate pull people --rw --relate-opt snapshot-format=markdown --uri neo4j://localhost:7687 -u neo4j -p '<pw>' --query "MATCH (n:Person) RETURN n"
```

`neo4j-cli` has no Markdown *output* format; to print results as a Markdown table, open the same store with the standalone `relate -d <path> --markdown "..."`.

### Pull a subgraph from a server

`relate pull <name-or-path> --query '...'` streams a subgraph from a remote Neo4j over Bolt (same connection flags as `query`) and upserts it into the local store — created when missing. The query must return nodes, relationships or paths (e.g. `MATCH (a)-[r:ACTED_IN]->(m) RETURN a, r, m`); scalar-only results are refused. Entities are keyed by source identity, so a repeated pull updates in place instead of duplicating (a `pull-identity.json` sidecar beside the store carries the mapping per source). Relationships whose endpoints are not part of the pull are skipped and reported. The store is checkpointed after a successful pull.

```bash
neo4j-cli relate pull movies --credential local \
  --query 'MATCH (a:Person)-[r:ACTED_IN]->(m:Movie) RETURN a, r, m'
```

### Push a subgraph to a server

`relate push <name-or-path>` is the reverse direction: it upserts the local store's subgraph into a remote Neo4j. Nodes MERGE on their label's identity key — the remote's single-property uniqueness constraint, or an explicit `--merge-key Label.property` override. A node carrying several labels is merged once, under its first keyed label, and its remaining labels are set on the remote node, so the local label set arrives intact. A label in scope without a key is refused (`--dry-run` reports it instead). Relationships MATCH endpoints by those keys and MERGE on the (start, type, end) pattern — pass `--rel-key property` when multiple relationships of one type can exist between the same pair. The push is additive: nothing is deleted. Scope with `--labels`/`--types`; `--batch-size` bounds rows per remote statement.

```bash
# Preview, then push the whole store
neo4j-cli relate push movies --uri neo4j://localhost:7687 -u neo4j -p '<pw>' --dry-run
neo4j-cli relate push movies --uri neo4j://localhost:7687 -u neo4j -p '<pw>'
```

## Example datasets

`neo4j-cli` can load published example Neo4j datasets into a local Docker container, a Neo4j Desktop 2 DBMS, or a new Aura instance. A dataset is any GitHub `<owner>/<repo>` carrying a `relate.project-install.json` manifest — the CLI resolves the manifest, downloads the matching `.dump`, and loads it.

`dataset list` prints a curated set of suggestions, but it's only a suggestion set: any repo with a manifest works. `dataset --help` signposts the three per-target load commands.

```bash
# Browse the curated suggestions (slug / title / description / repo)
neo4j-cli dataset list

# Emit JSON for scripting (e.g. piping into jq)
neo4j-cli dataset list --format json
```

Datasets are addressed by their `<owner>/<repo>`, e.g. `neo4j-graph-examples/movies`. Loading defaults to the **latest** Neo4j; `--version` accepts `5`, `5.26`, a calver like `2026.04.0`, or `latest`. `--database` (default `neo4j`) selects the target database — on an **existing** target it must already exist, since the load overwrites that database (it does not create it).

### Into a local Docker container

A new container is created automatically when `--name` doesn't match an existing one. Loading into an **existing** managed container overwrites that database and requires `--force`.

```bash
# Load into a NEW container (created automatically), waiting for Bolt
neo4j-cli docker load neo4j-graph-examples/movies --name movies --wait --rw

# Overwrite an EXISTING container's database (requires --force)
neo4j-cli docker load neo4j-graph-examples/movies --name movies --force --rw
```

### Into a Neo4j Desktop 2 DBMS

Exactly one of `--name` (create a new DBMS) or `--dbms-id` (target an existing one) is required; they are mutually exclusive. Loading into an existing DBMS overwrites its database and requires `--force`. Prefer the interactive TTY password prompt — omit `--password` so the value never lands in argv.

```bash
# Create a NEW Desktop DBMS and load the dataset into it
neo4j-cli desktop dbms load neo4j-graph-examples/movies --name movies --rw

# Overwrite an EXISTING DBMS's database (requires --force)
neo4j-cli desktop dbms load neo4j-graph-examples/movies --dbms-id <uuid> --force --rw
```

### Into a new Aura instance

`aura instance load` always creates a **new** instance (Aura has no dump-upload API, so the dump is staged through an ephemeral local Docker container and pushed over Bolt — a local Docker daemon is required). It reuses the `instance create` flag set (`--type`, plus `--cloud-provider`/`--region`/`--memory` for paid types). `free` is the simplest. Datasets requiring the `graph-data-science` plugin can't be loaded into Aura and are rejected up front.

```bash
# Load into a new free instance (simplest)
neo4j-cli aura instance load neo4j-graph-examples/movies --name movies-demo --type free --rw

# Load into a new professional instance on AWS
neo4j-cli aura instance load neo4j-graph-examples/recommendations --name recs --type professional \
  --cloud-provider aws --region us-east-1 --memory 2GB --rw
```

## Querying Neo4j

`neo4j-cli query` runs Cypher against any Neo4j database via the Bolt protocol. Cypher comes from the positional argument or piped stdin.

```bash
neo4j-cli query 'RETURN 1 AS n'
echo 'MATCH (n) RETURN count(n)' | neo4j-cli query
```

**Preferred:** add a `dbms` credential (see [Credentials](#credentials)) and `query` connects with no further config. `aura instance create` auto-stores one for new instances.

Flags, env vars, and `.env` files are optional overrides — useful for one-offs or CI without persisting a credential. When a stored credential exists, an override must supply **all three** of URI/username/password (via `--uri`/`--username`/`--password` or the matching env vars); the database (`--database`/`NEO4J_DATABASE`) is always optional and is applied when present but never required (omitted, the server resolves the connecting user's home database). Any partial set of the three required values is rejected. Without a stored credential, resolution is flag → env var → `.env` file (auto-discovered walking up from cwd) → built-in default.

> **Env var reads require opt-in.** The `NEO4J_*` connection env vars below are only read when `accept-env-vars` is enabled — see [Environment variables](#environment-variables). Explicit flags and `.env` files are unaffected by this gate.

`.env` discovery walks up from cwd and stops at the first `.git` ancestor or your `$HOME` boundary (whichever comes first), so a `.env` outside your repo or above your home directory is never loaded. When the loaded `.env` lives strictly above cwd, an `info: loading .env from <path>` line is printed to stderr so the overlay is never silent.

| Setting  | Flag         | Env var          | Default                   |
| -------- | ------------ | ---------------- | ------------------------- |
| URI      | `--uri`      | `NEO4J_URI`      | `neo4j://localhost:7687`  |
| Username | `--username` | `NEO4J_USERNAME` | `neo4j`                   |
| Password | `--password` | `NEO4J_PASSWORD` | prompted on TTY           |
| Database | `--database` | `NEO4J_DATABASE` | `neo4j`                   |

`http://` and `https://` URIs are auto-rewritten to `neo4j://<host>:7687` and `neo4j+s://<host>:7687` respectively (path/query stripped). For self-signed certs use `neo4j+ssc://`.

To query a local embedded Relate store instead of a server, pass `--credential relate:<name-or-path>` (mutually exclusive with the connection flags above) — see [Relate (embedded)](#relate-embedded).

Pass parameters with `--param key=value` (repeatable). Values that parse as JSON are typed; everything else is a string:

```bash
neo4j-cli query 'MATCH (p:Person {name:$name}) RETURN p' --param name=Alice
neo4j-cli query 'RETURN $ids' --param 'ids=[1,2,3]'
echo 'MATCH (p:Person {name:$name}) RETURN p' | neo4j-cli query --param name=Alice
```

Output is a table by default; pass `--format json` for a stable envelope (`columns`, `rows`, `truncated`, `arrays_truncated`). When stdout is not a terminal (piped or redirected), `--format` defaults to `json`. Applies to both `query` and `:schema`. Large results are capped at 100 rows and arrays inside cells at 100 items — tune with `--max-rows` / `--truncate-arrays-over` (0 = unlimited).

### Multiple statements

A single Cypher string may contain multiple statements. They are split on a `;` at the **end of a line** (followed only by trailing whitespace, or at the end of input) — a `;` in the middle of a line is kept verbatim, and the terminating `;` is stripped. A trailing `;` on a single statement is therefore harmless.

```bash
neo4j-cli query 'MATCH (n:Person) RETURN count(n) AS people;
MATCH (m:Movie) RETURN count(m) AS movies'
```

By default each statement runs in its own transaction, in order, **failing fast** on the first error (statements that already committed are not rolled back). Pass `--atomic` to run every statement inside a single transaction that **rolls back** if any statement fails:

```bash
neo4j-cli query 'CREATE (:Person {name:"Alice"});
CREATE (:Person {name:"Bob"})' --rw --atomic
```

When more than one statement runs, results are combined: `--format json` emits a JSON **array** of result envelopes (one per statement, in order); `--format table` and `--format toon` print **stacked blocks** separated by a blank line. A single statement renders exactly as before. Truncation warnings are prefixed `statement N:` only when more than one statement ran.

Schema introspection:

```bash
neo4j-cli query :schema
```

### Embedding parameters

Bind a vector parameter inline by passing `--param NAME:embed=<text>` — the text is sent to the configured embedding provider and the resulting `[]float32` is bound to `$NAME` for both the EXPLAIN preflight and the real run. The sibling `query :embed [text]` leaf computes a vector standalone without opening a Bolt connection.

```bash
neo4j-cli query --param q:embed='sci-fi movies' --param k=5 \
  "CALL db.index.vector.queryNodes('idx', \$k, \$q) YIELD node, score RETURN node, score"

neo4j-cli query :embed "hello world" --format json
echo "hello world" | neo4j-cli query :embed --format toon
```

Embedding settings resolve with this precedence (highest first): flag → env var → `.env` file → stored embed credential → provider built-in default. The `NEO4J_EMBED_*` and provider API-key env vars are only read when `accept-env-vars` is enabled — see [Environment variables](#environment-variables); flags and `.env` files are unaffected.

| Setting    | Flag                  | Env var                  |
| ---------- | --------------------- | ------------------------ |
| Credential | `--embed-credential`  | —                        |
| Provider   | `--embed-provider`    | `NEO4J_EMBED_PROVIDER`   |
| Model      | `--embed-model`       | `NEO4J_EMBED_MODEL`      |
| Base URL   | `--embed-base-url`    | `NEO4J_EMBED_BASE_URL`   |
| Dimensions | `--embed-dimensions`  | `NEO4J_EMBED_DIMENSIONS` |
| API key    | (none — see below)    | `NEO4J_EMBED_API_KEY`, `OPENAI_API_KEY`, `HF_TOKEN`, `GEMINI_API_KEY`, `GOOGLE_API_KEY` |

API-key precedence (highest first): per-provider OS env (`OPENAI_API_KEY` for openai; `HF_TOKEN` for huggingface; `GEMINI_API_KEY` then `GOOGLE_API_KEY` for gemini) → generic OS env (`NEO4J_EMBED_API_KEY`) → per-provider `.env` value → generic `.env` value → stored credential `api-key`. Ollama needs no API key. Vertex AI does not use an API key at all — it authenticates via Application Default Credentials (`gcloud auth application-default login` or `GOOGLE_APPLICATION_CREDENTIALS` pointing at a service-account JSON), so the API-key precedence rules above do not apply when `--embed-provider vertex`.

`--embed-credential <name>` selects a stored embed credential explicitly; without it the resolver falls back to the embed credential linked from the resolved dbms credential (via `credential dbms add --embed-credential` or `credential dbms set-embed`), then to `credential embed`'s default. So one `--credential <name>` can drive both DB connection and embedding when the dbms credential carries an embed link.

Provider defaults: OpenAI base URL `https://api.openai.com/v1`, Ollama `http://localhost:11434`, HuggingFace `https://router.huggingface.co/hf-inference/models` (serverless mode). Setting `--embed-base-url` switches HuggingFace to dedicated-endpoint mode. Gemini base URL `https://generativelanguage.googleapis.com/v1beta` (called as `{base}/models/{model}:embedContent`). Vertex AI builds the URL from `--vertex-project` and `--vertex-location` (no `--embed-base-url` knob) and authenticates via Application Default Credentials (`gcloud auth application-default login` or `GOOGLE_APPLICATION_CREDENTIALS`).

## Command history

`neo4j-cli history` shows a local log of recently run commands. Every invocation is appended to a `history.jsonl` file in the config dir (alongside `config.json`, mode `0600`).

```bash
# Show the last 20 commands, newest first
neo4j-cli history list

# Show the last 5, or emit the full structured log
neo4j-cli history list --limit 5
neo4j-cli history list --format json

# Empty the log (requires --force)
neo4j-cli history clear --force
```

`history list` prints the human form `[time] <command> {invoker:...}` by default; `--format json|table|toon` emits the structured entries and `--limit N` caps how many are shown (0 = all).

### Privacy

History recording is **on by default**. Known secret flags are redacted to `***` — `--password`/`-p`, `--client-secret`, `--api-key`, `--instance-password`, the `user:pass@` userinfo in `--uri`, and `--param` values under a secret-looking key (e.g. `token`, `secret`). Disable recording with `neo4j-cli config set history-enabled false --rw`, and cap retained entries with `neo4j-cli config set history-limit <n> --rw` (default `1000`; `0` disables recording). To skip recording for a single invocation without changing the config, set `NEO4J_CLI_HISTORY_ENABLED=false` in that command's environment (see [Environment variables](#environment-variables)).

**However, the `neo4j-cli query` positional Cypher body and `--param` values are stored largely UNREDACTED** (a deliberate decision to keep history useful). They can contain inline secrets — e.g. `CREATE USER ... SET PASSWORD '...'`, connection strings, or PII — and a secret under an innocuous param key (or embedded directly in Cypher text) is **not** redacted.

Because the history is designed to be read by agents and may be sent to an LLM for distillation or reporting, that flow transmits the recorded commands **off-machine**. Avoid embedding secrets in Cypher, `--param`, or `--uri`; prefer the `--password` TTY prompt or the `NEO4J_PASSWORD` environment variable.

## Tee on failure

When a command fails, `neo4j-cli` saves the command's full emitted output (stdout + stderr, combined and redacted of secrets) to a `<timestamp>_<command>.log` file in the `tee/` subdirectory of the config dir (mode `0600`). The path is surfaced as `tee_path` in the JSON/toon error envelope and as a `Full output saved: <path>` line on stderr, so the captured output can be read after the fact without re-running the command. Output is captured into a bounded ~5 MiB buffer (head kept, footer appended on overflow) and is only persisted on failure — never on success or user cancellation.

Tee is **on by default**. Disable it with `neo4j-cli config set tee-enabled false --rw`, and cap retained files per command type with `neo4j-cli config set tee-limit <n> --rw` (default `20`; `0` disables tee). To switch it off for a single invocation without changing the config, set `NEO4J_CLI_TEE_ENABLED=false` in that command's environment (see [Environment variables](#environment-variables)). Writing is best-effort: a tee error never changes the command's exit code and simply omits `tee_path`.

## Write operations

Write commands are gated by `--rw`. `neo4j-cli query` runs `EXPLAIN` first when `--rw` is absent and blocks mutating Cypher before execution.

```bash
neo4j-cli aura instance delete <id> --rw
neo4j-cli config set telemetry false --rw
neo4j-cli query 'CREATE (:Person {name:"Alice"})' --rw
```

### Auto-detect: when `--rw` is required

When `neo4j-cli` runs in an interactive terminal, `--rw` is auto-applied for write commands — humans typing at a prompt don't need the flag. Two cases still require `--rw` explicitly:

- **Agent harnesses** (Claude Code, Codex, Cursor, Gemini CLI, Junie, GitHub Copilot, Cline, Antigravity, Replit, OpenCode, Auggie, Goose, Devin, Kiro, pi, …). Detection is by env var, with `AI_AGENT` taking precedence when set. The signals mirror [`unjs/std-env`](https://github.com/unjs/std-env/blob/main/src/agents.ts) and [`vercel/detect-agent`](https://github.com/vercel/detect-agent/blob/main/agents.json); Kiro is detected only when stdout is not a terminal, so a person in the Kiro IDE terminal is not treated as an agent.
- **Non-interactive scripts** (CI, piped invocations, `nohup`, redirected stdout).

Precedence: `--rw` set → allow; agent detected → require `--rw`; stdout is a TTY → allow; otherwise → require `--rw`.

Set `DO_NOT_TRACK=1` to disable telemetry without writing config.

## Feedback / Issues

Please use [GitHub issues](https://github.com/neo4j-labs/neo4j-cli/issues) to provide feedback and report any issues that you have encountered.

## Building locally

Clone the repository and run:

```bash
make build
```

This produces `bin/neo4j-cli`. To run without building:

```bash
make run-neo4j
```

## Developing and contributing

Read [CONTRIBUTING.md](./CONTRIBUTING.md)
