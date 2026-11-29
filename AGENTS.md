# Project standards

Instructions for coding agents and contributors. See `README.md` for setup.

## Commands

Before finishing any change, run:

```sh
uv run ruff format
uv run ruff check --fix
uv run mypy
uv run pytest
```

## Code

- Add type hints to public functions and shared interfaces.
- Add or update tests for behaviour changes.
- Manage dependencies with `uv add`, and explain new ones in the pull request.
- Keep changes within the scope of the issue.

## Privacy

- Never log prompts or detected values.
- Use only synthetic sensitive data in code and tests.
- Never commit secrets. Keep them in `.env`, which is ignored by Git.
- If detection or policy evaluation fails, don't forward the prompt.

## Shared interfaces

`Finding`, `Action`, the `Detector`, `Policy` and `Provider` protocols, and the
API request and response formats connect the features. Changes to them need team
review.
