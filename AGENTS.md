# Project standards

Instructions for coding agents and contributors. See `README.md` for setup and
`docs/design.md` for the design.

## Commands

Before finishing any change, run:

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

## Code

- Add doc comments to exported identifiers.
- Add or update tests for behaviour changes.
- Manage dependencies with `go get`, and explain new ones in the pull
  request.
- Keep changes within the scope of the issue.

## Privacy

- Never log prompts or detected values.
- Use only synthetic sensitive data in code and tests.
- Never commit secrets. Keep them in `.env`, which is ignored by Git.
- If detection or policy evaluation fails, don't forward the prompt.

## Shared interfaces

`Finding`, `Action`, the `Detector`, `Policy` and `Provider` interfaces, and the
API request and response formats connect the features.
Changes to them need team review.
