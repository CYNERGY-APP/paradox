# Security Policy

## Reporting a vulnerability

Please do not report security problems in public issues.

Report a vulnerability privately, for example through GitHub's **Security → Report a vulnerability** on this repository. Please include the steps to reproduce and the affected version or commit.

## Scope notes

Paradox reads folders on the backend machine and stores encrypted Git tokens. When contributing or deploying, please:

- Never commit secrets, `.env` files, `backend/data/`, database files or `secret.key`.
- Never log, return or persist a Git token or API key in plain text.
- Keep path checks against `PARADOX_ALLOWED_ROOTS` in place for any code that reads from disk.
- Treat agent file content as untrusted data. It must never be executed or followed as instructions.
- Keep the server local (`PARADOX_ADDR` defaults to `127.0.0.1:8080`), since it reads folders on the machine it runs on.
