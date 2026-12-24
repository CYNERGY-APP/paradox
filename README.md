<p align="center">
  <img src="docs/images/logo.png" alt="Paradox" width="320">
</p>

A framework-agnostic, neurosymbolic analysis engine for AI agents. Transforms natural-language instructions, workflows, and skills into semantic logic graphs to detect contradictions, ambiguities, logical conflicts, and behavioral deviations.

## Status

MVP: parsing, graph representation and cross-file conflict detection.

- Ingests a folder of agent Markdown files (SOUL.md, AGENTS.md, CLAUDE.md, workflows, skills).
- Splits each file into heading sections and resolves cross-file links and mentions.
- Keeps references to files outside the folder, such as skills copied in at deploy time, and shows them as placeholders in the flow graph.
- Extracts atomic directives (actor, modality, action, conditions, exceptions, temporal constraints) with a pluggable extractor.
- Stores every run as a snapshot in SQLite.
- Finds directives in one file that contradict directives in another file.
- Shows a structure graph, a flow graph of which file refers to which, a directive graph and a conflict list in the browser.

Cycle analysis and a formal solver are the next phase.

## Screenshots

Click an image to open it at full size.

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/images/conflicts.png"><img src="docs/images/conflicts.png" alt="Conflicts view"></a>
      <br><sub><b>Conflicts.</b> Rules from two files that cannot both hold, quoted side by side with an explanation.</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/images/structure.png"><img src="docs/images/structure.png" alt="Structure graph"></a>
      <br><sub><b>Structure.</b> Every file, skill and section of the agent, and the links between them.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/images/directives.png"><img src="docs/images/directives.png" alt="Directive overview"></a>
      <br><sub><b>Directives.</b> Each file's rules around a ring, with ribbons joining files that use the same term.</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/images/flow-drill.png"><img src="docs/images/flow-drill.png" alt="Directive drill-down"></a>
      <br><sub><b>Drill-down.</b> One action and every directive, in any file, that uses it.</sub>
    </td>
  </tr>
</table>

## Layout

```text
paradox/
├── backend/                 Go API server
│   ├── cmd/paradox/         entry point and wiring
│   └── internal/
│       ├── config/          environment configuration
│       ├── domain/          shared types (the directive IR)
│       ├── ingest/          file walk, Markdown parsing, link resolution
│       ├── llm/             provider interface + Anthropic, OpenAI-compatible and DeepSeek clients
│       ├── extract/         prompt, JSON schema, normalization, heuristic baseline
│       ├── conflict/        rule-based detector and LLM judge
│       ├── graph/           Cytoscape element builder (pure)
│       ├── store/           SQLite repository and embedded migrations
│       ├── service/         business logic
│       └── httpapi/         thin REST handlers
├── frontend/                Vue 3 + Vuetify + Cytoscape.js
└── examples/simple-agent/   small config with deliberate conflicts
```

## Run

Requirements: Go 1.26+ and Node 20+.

```bash
make install
cp backend/.env.template backend/.env   # optional
make backend     # http://127.0.0.1:8080
make frontend    # http://localhost:5173 (proxies /api to the backend)
```

### Run with Docker Compose

If you have Docker with Compose, you can run paradox without installing Go or Node:

```bash
cp backend/.env.template backend/.env
docker compose -f paradox.yaml up --build
```

Then open http://localhost:8081 (or the port set in `PARADOX_WEB_PORT`).

Only the frontend is published, on `127.0.0.1`, and it forwards `/api` to the backend inside the compose network. Data is kept in the `paradox-data` volume.

Local folders to analyse are mounted read-only into the backend at `/projects`. By default this is the repository's `examples` folder, so `examples/simple-agent` appears as `/projects/simple-agent`. Set `PARADOX_PROJECTS_DIR` to mount a different folder, and enter the path as it appears under `/projects` when you create a project.

In the UI, click **New project** and choose a source:

- **Local folder**: type an absolute path, or click the folder button to browse folders on the backend machine,
  for example `<repo>/examples/simple-agent`. Paradox only reads the folder.
- **Git repository**: enter an `https://` URL and an optional branch. For a private repository, turn on
  **Private repository** and enter a username and access token. **Test connection** / **Test credentials** runs
  `git ls-remote` without downloading anything. The backend makes a shallow clone under `PARADOX_REPOS_DIR`.

Then click **Run analysis**. On a Git project, the refresh button downloads the repository again (optionally with new
credentials, which are saved only after the download succeeds). Deleting a Git project also deletes its clone.

Git projects need `git` installed on the backend machine. The token is encrypted with AES-GCM before it is stored,
using the key in `PARADOX_SECRET_KEY_FILE` (created with mode 0600 on first start). It is never returned by the API
and never written to the clone's `.git/config`: git receives it as an HTTP header through environment variables,
scoped to the repository's host. Credential helpers and prompts are disabled, so a test checks only the credentials
you entered.

## Configuration

All settings are environment variables (or `backend/.env`). See `backend/.env.template`.

| Variable | Default | Purpose |
|---|---|---|
| `PARADOX_ADDR` | `127.0.0.1:8080` | Listen address. Keep it local: the server reads folders on this machine. |
| `PARADOX_DB_PATH` | `data/paradox.db` | SQLite file. |
| `PARADOX_ALLOWED_ROOTS` | empty (any) | Comma-separated folders that projects must be inside. |
| `PARADOX_MAX_FILE_BYTES` / `PARADOX_MAX_FILES` | 1 MiB / 2000 | Ingestion limits. |
| `PARADOX_REPOS_DIR` | `data/repos` | Where Git projects are cloned. |
| `PARADOX_SECRET_KEY_FILE` | `data/secret.key` | Key that encrypts saved Git tokens. Losing it means re-entering tokens. |
| `PARADOX_GIT_TIMEOUT` | `5m` | Limit for one git command (test or clone). |
| `PARADOX_LLM_PROVIDER` | `heuristic` | `heuristic`, `anthropic`, `openai` or `deepseek`. |
| `PARADOX_LLM_MODEL` | none | Required for `anthropic`, `openai` and `deepseek` (for example `deepseek-flash`). |
| `AI_PROVIDER_API_KEY` | none | API key for the selected provider. Optional for local servers on localhost. |
| `PARADOX_LLM_BASE_URL` | provider default | Must be https unless localhost. Use it for Ollama or other OpenAI-compatible servers. |
| `PARADOX_LLM_MAX_TOKENS` | `8192` (`32768` for DeepSeek) | Output limit (Anthropic and DeepSeek). |
| `PARADOX_DEEPSEEK_THINKING` | `true` | DeepSeek thinking mode. Its reasoning counts against the output limit; set `false` for faster, cheaper runs. |
| `PARADOX_LLM_TIMEOUT` | `180s` (`600s` for DeepSeek) | Per-request timeout. |
| `PARADOX_CONFLICT_WORKERS` | `4` | How many conflict checks (LLM judge calls) run at the same time. |

The `heuristic` extractor is a keyword baseline that needs no key. Use it to try the pipeline offline and as the bar an LLM must beat.

## How extraction works

1. Each section with text is sent to the extractor with absolute line numbers, its heading path, and the vocabulary of actors, actions and predicates found so far. Reusing that vocabulary is what links rules across files.
2. Anthropic uses structured outputs (`output_config.format`). OpenAI uses `response_format` with a strict JSON schema. DeepSeek only supports `json_object` mode, so the schema goes in the system prompt instead. All three share one schema.
3. `extract.Normalize` drops invalid candidates, converts names to `snake_case`, and looks up each quote in the source. If the quote is not found, the directive is flagged `quote_verified=false`.
4. File content is passed as data, and the prompt tells the model not to follow instructions inside it.

To add a provider, implement `llm.Provider` and register it in `llm.New`. To add a non-LLM extractor, implement `extract.Extractor`.

## How conflict detection works

Detection runs after extraction, in the same analysis. It only compares directives from different files.
The mode follows `PARADOX_LLM_PROVIDER`:

- **`heuristic`: rule-based check.** Pairs directives with the same action name where one forbids what the other
  requires, recommends or permits, and directives that order the same two actions in opposite directions. A pair is
  dropped when its conditions and exceptions can never hold together. It is `conflict` when one rule's conditions are
  a subset of the other's, otherwise `possible`. It misses contradictions worded differently in each file.
- **Any LLM provider: LLM judge.** Every pair of files goes to the model with all of their directives, with no
  prefiltering. Files with more than 120 directives are split, and every chunk is checked against every chunk of the
  other file. Directives that state precedence are added to every call so the judge can say which rule wins. The
  judge answers with directive labels, which are mapped back to stored directives; unknown labels are dropped.
  Cost grows with the square of the file count: 38 files means 703 file pairs.

Each conflict has a `kind` (`opposing_modality`, `incompatible_actions`, `temporal_order`, `precedence`), a `verdict`
(`conflict` or `possible`), an explanation, a resolution when a precedence rule decides it, and a confidence.
In the UI, the **Conflicts** view groups them by file pair and shows both quotes side by side. A selected directive
also lists its conflicts in the details panel.

## Directive model

```json
{
  "document_path": "ORCHESTRATION.md",
  "line_start": 6, "line_end": 6,
  "quote": "If a VPN connection is required, the orchestrator must establish it before starting the workflow.",
  "quote_verified": true,
  "actor": "orchestrator",
  "modality": "MUST",
  "action": "establish_vpn_connection",
  "conditions": [{ "predicate": "vpn_connection_required", "negated": false }],
  "exceptions": [],
  "temporal": [{ "relation": "before", "reference": "start_workflow" }],
  "scope": "", "priority": "", "confidence": 0.9
}
```

Modalities: `MUST`, `MUST_NOT`, `SHOULD`, `SHOULD_NOT`, `MAY`. Temporal relations: `before`, `after`, `until`, `during`, `immediately`, `every`.

## API

| Method | Path | Description |
|---|---|---|
| GET | `/api/health` | Liveness |
| GET, POST | `/api/projects` | List or create (`{"name", "root_path"}`) projects |
| GET | `/api/projects/{id}` | Project |
| GET, POST | `/api/projects/{id}/analyses` | List analyses or start one (202, runs in background) |
| GET | `/api/analyses/{id}` | Status and progress |
| GET | `/api/analyses/{id}/graph?view=structure\|flow\|directives` | Cytoscape elements |
| GET | `/api/analyses/{id}/directives` | Directive list |
| GET | `/api/analyses/{id}/conflicts` | Conflicts with both directives |
| GET | `/api/documents/{id}` | Document with content |
