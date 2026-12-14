# Agents

## Orchestrator

The orchestrator coordinates engagements as described in ORCHESTRATION.md.

- User steering requests must be handled immediately.
- The orchestrator must release the agent slot after an engagement stops.
- If an engagement fails, mark the agent free.

## Scanner

The scanner runs the `vpn-connect` skill before scanning private targets.
The scanner must keep the agent busy until the engagement completes successfully.
