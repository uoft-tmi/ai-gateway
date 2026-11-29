# ai-gateway

A privacy-preserving gateway for prompts sent to external LLM providers. It detects sensitive information and applies a policy (**allow**, **redact**, **block**, or **route to a local model**) before anything leaves.

> **Status:** Early prototype. The pieces are placeholders, and the design is open to change.

## Why

Organizations send sensitive data (internal documents, source code, credentials, client data) to external LLM providers, where it can be retained, logged, or exposed in an incident.

## Getting started

### 1. Install uv

[uv](https://docs.astral.sh/uv/) manages the Python version, virtual environment, and dependencies.

```sh
# macOS / Linux
curl -LsSf https://astral.sh/uv/install.sh | sh

# Windows (PowerShell)
powershell -ExecutionPolicy ByPass -c "irm https://astral.sh/uv/install.ps1 | iex"
```

### 2. Create the virtual environment

From the project root:

```sh
uv sync
```

This creates `.venv/` and installs the versions locked in `uv.lock`. It uses the Python version in `.python-version`, downloading it if needed.

### 3. Activate it (optional)

`uv run` uses `.venv/` automatically. To run `python` or `pytest` directly, activate it first:

```sh
# macOS / Linux
source .venv/bin/activate

# Windows (PowerShell)
.venv\Scripts\Activate.ps1
```

Run `deactivate` to leave.

### 4. Run and test

```sh
uv run uvicorn gateway.main:app --reload
uv run pytest
```

With the server running, try a request from another terminal (macOS / Linux):

```sh
curl localhost:8000/v1/prompt -H 'Content-Type: application/json' -d '{"prompt": "hello"}'
```

### Managing dependencies

```sh
uv add <package>        # runtime dependency
uv add --dev <package>  # development dependency
```

Commit both `pyproject.toml` and `uv.lock` after either command.

## Contributing

1. Create a branch from `main`.
2. Before pushing, format and check your code:

   ```sh
   uv run ruff format
   uv run ruff check --fix
   uv run mypy
   uv run pytest
   ```

3. Open a pull request. CI runs the same checks without modifying files.

CI also scans the Git history for secrets with [Gitleaks](https://github.com/gitleaks/gitleaks).

Project standards for people and coding agents are in `AGENTS.md`. Ruff and mypy settings are in `pyproject.toml`, and editor settings are in `.editorconfig`.

## How it works

```
request ──▶ detect ──▶ decide ──▶ forward (only if allowed)
```

| File | Responsibility | Current placeholder |
| --- | --- | --- |
| `gateway/detection.py` | Find sensitive information | Detects nothing |
| `gateway/policy.py` | Choose an action | Blocks if anything is found |
| `gateway/providers.py` | Call a model | Echoes the prompt |
| `gateway/main.py` | API, decision logging, health check | |

**Do not send real sensitive data through this prototype.** It does not detect anything yet.

## Core goals

- [ ] Protect sensitive information
- [ ] Update policies across gateway instances
- [ ] Work with any provider
- [ ] Log decisions without storing sensitive data
- [ ] Observe gateway instances

The first target is a single instance.

## Ideas

- Detection benchmark and shadow mode
- Duplicate prompt caching
- Context-aware detection
- User-defined policies
- Failure handling and idempotency
- Secure audit logging

## Open questions

- What information are we specifically trying to protect?
