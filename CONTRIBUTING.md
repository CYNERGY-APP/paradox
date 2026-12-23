# Contributing to Paradox

Thanks for your interest in Paradox. This guide covers how to set up the project, the conventions the code follows, and
what a pull request needs before it can be merged.

## Ways to contribute

- **Report a bug.** Open an issue with the steps to reproduce, what you expected, what happened, and your OS, Go and Node
  versions. If the bug involves an analysis, attach the smallest set of agent Markdown files that shows it and say which
  `PARADOX_LLM_PROVIDER` you used.
- **Suggest a feature.** Open an issue that describes the problem first, then the change you have in mind. For large
  changes (a new analysis stage, a schema change, a new API surface), agree on the approach in the issue before writing
  code.
- **Send a pull request.** Small fixes such as typos, docs and obvious bugs can go straight to a pull request.

Do not report security problems in public issues. See [Security](#security).

## Development setup

Requirements:

- Go (version in `backend/go.mod`)
- Node 20+
- `git`, needed for Git-backed projects and their tests

```bash
git clone https://github.com/CYNERGY-APP/paradox.git
cd paradox
make install
cp backend/.env.template backend/.env   # optional, never commit it
make backend     # http://127.0.0.1:8080
make frontend    # http://localhost:5173, proxies /api to the backend
```

The default `heuristic` provider needs no API key, so the full pipeline runs offline. Use
`examples/simple-agent` as a quick end-to-end check: it contains deliberate cross-file conflicts.

To test with an LLM provider, set `PARADOX_LLM_PROVIDER`, `PARADOX_LLM_MODEL` and `AI_PROVIDER_API_KEY` in
`backend/.env`. See the configuration table in the [README](README.md#configuration).

## Project layout

The backend is a Go module in `backend/`, and the frontend is a Vue 3 + Vuetify app in `frontend/`. The
[README](README.md#layout) describes each package. The dependency direction is:

```text
httpapi → service → store / ingest / extract / conflict / graph / llm / gitrepo / secret
                  → domain (shared types, imported by everything)
```

- `httpapi` handlers stay thin: decode and validate the request, call a service, write the response.
- Business logic lives in `service`.
- `graph`, `domain` and the normalization code in `extract` are pure and do no I/O.
- Packages lower in the chain never import `service` or `httpapi`.

## Coding guidelines

### Go (backend)

- Format with `gofmt`. `go vet ./...` and `go test ./...` must pass.
- Wrap errors with context (`fmt.Errorf("read migrations: %w", err)`). Do not ignore errors.
- Pass `context.Context` through any call that does I/O, runs git, or calls an LLM.
- Close what you open (`rows`, files, response bodies) with `defer`.
- Write table-driven tests with the standard `testing` package, next to the code (`*_test.go`). Tests must not need
  network access or an API key. Use the heuristic extractor or a fake `llm.Provider`.
- Read configuration through `internal/config`. Add every new variable to `backend/.env.template` and the README
  configuration table.

### Database migrations

Migrations are embedded SQL files in `backend/internal/store/migrations/`, applied in file-name order.

- Add a new file with the next number, for example `0006_short_description.sql`.
- Never edit a migration that has already been merged. Existing databases will not run it again.

### Vue / TypeScript (frontend)

- Use the Composition API with `<script setup lang="ts">`.
- `npm run typecheck` must pass with no errors.
- API calls go in `src/api/`, shared types in `src/types/`, pure helpers in `src/utils/`, and reusable components in
  `src/components/<area>/`.
- Use Vuetify components and theme tokens rather than hard-coded colors.
- Render Markdown only through `src/lib/markdown.ts`, which sanitizes the output with DOMPurify.

### Extending Paradox

- **New LLM provider:** implement `llm.Provider` and register it in `llm.New`. Reuse the shared extraction schema.
- **New extractor:** implement `extract.Extractor`. Its output goes through `extract.Normalize` like every other
  extractor.
- **New conflict rule:** add it to `internal/conflict` with tests that show at least one pair it catches and one it must
  not flag.

## Checks before you open a pull request

Run these from the repository root:

```bash
make vet                         # go vet + frontend typecheck
(cd backend && gofmt -l .)       # must print nothing
(cd backend && go test ./...)
make build
```

If your change affects analysis results, run `examples/simple-agent` and compare the conflicts before and after. Put the
difference in the pull request description.

## Branches, commits and pull requests

1. Branch from `main`. Use a short, descriptive name. If you work from a tracked ticket, include its key, for example
   `CYN-1234-retry-git-clone`.
2. Keep each commit focused. Write the subject in the imperative mood ("Add DeepSeek provider", not "Added ..."). When
   the branch has a ticket key, prefix the subject with it:

   ```text
   [CYN-1234]-Retry shallow clone on transient errors

   git ls-remote succeeded but the clone timed out on slow hosts. Retry once
   with the same credentials before marking the project as failed.
   ```

3. Open the pull request against `main` and describe:
   - what changed and why,
   - how you tested it,
   - any change to configuration, the API, the database schema or the directive model.
4. Update the README when you change user-facing behavior, configuration variables, API routes or the directive model.
5. Keep pull requests small. Split unrelated changes into separate pull requests, and avoid refactors that the change
   does not need.

A maintainer reviews every pull request. Expect questions, and push follow-up commits to the same branch rather than
opening a new pull request.

## Security

Paradox reads folders on the backend machine and stores encrypted Git tokens, so treat these areas carefully:

- Never commit secrets, `.env` files, `backend/data/`, database files or `secret.key`.
- Never log, return or persist a Git token or API key in plain text.
- Keep path checks against `PARADOX_ALLOWED_ROOTS` in place for any code that reads from disk.
- Treat agent file content as untrusted data. It must never be executed or followed as instructions.

To report a vulnerability, contact the maintainers privately (for example through GitHub's
**Security → Report a vulnerability** on the repository) instead of opening a public issue. Include the steps to
reproduce and the affected version or commit.

## License

Paradox is licensed under the [Apache License 2.0](LICENSE). By submitting a contribution, you agree that it is licensed
under the same terms, as described in section 5 of the license.
