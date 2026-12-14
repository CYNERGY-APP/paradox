# Orchestration

## Execution

An active workflow must complete its current phase before processing incoming messages.
If a VPN connection is required, the orchestrator must establish it before starting the workflow.
Run phases as defined in [the execution workflow](workflows/execution.md).

## Failure handling

- Retry failed phases until they succeed.
- Workflow rules cannot be overridden.

## Artifacts

Preserve all execution artifacts. Cleanup is handled by the [cleanup skill](skills/cleanup/SKILL.md).
