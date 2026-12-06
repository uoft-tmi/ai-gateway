# ai-gateway

[![CI](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml)

A privacy-preserving gateway for prompts sent to external LLM providers. It checks each request for sensitive data and applies a policy before anything leaves.

> [!WARNING]
> This is an early scaffold. **Do not send real sensitive data through it.**

## Features

| Feature | Status |
| --- | --- |
| OpenAI-compatible chat endpoint | Partial: `model` and `messages` only |
| Detect emails and credentials with regex | Partial: a few patterns |
| Block requests that contain findings | Working |
| Forward to a provider | Mock provider only |
| Redact values and restore them in replies | Not built |
| Route to a local model | Not built |
| Load rules from `policies/policy.yaml` | Not built |
| Caller keys, rate limits and budgets | Not built |
| Audit log | Not built |

The first milestone in the [design](docs/design.md), redacting an email and restoring it in the reply, is **not built yet**. Today such a request is blocked.

## How it works

```
request ──▶ detect ──▶ decide ──▶ provider (only if allowed)
```

If detection or policy evaluation fails, nothing is forwarded.

## Quick start

You need [Docker](https://docs.docker.com/get-docker/), or [Go](https://go.dev/dl/) 1.26 or later.

```sh
git clone https://github.com/uoft-tmi/ai-gateway.git
cd ai-gateway
docker compose up --build
```

To run without Docker, use two terminals:

```sh
go run ./mockprovider
go run ./cmd/gateway
```

## Usage

Send a chat request:

```sh
curl -i http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "mock", "messages": [{"role": "user", "content": "hello"}]}'
```

The mock provider returns a canned reply. If you change the content to `Email jane.smith@example.com`, the gateway answers `403`:

```json
{"error":{"code":"blocked_by_policy","message":"request was blocked by policy"}}
```

| Status | Meaning |
| --- | --- |
| `200` | Allowed and forwarded |
| `400` | Invalid or unsupported request |
| `403` | Blocked by policy |
| `502` | The provider failed |
| `503` | Detection or policy failed, so nothing was forwarded |

Requests may contain only `model` and `messages`, each with a `role` and plain text `content`. Other fields, including `stream` and `temperature`, are rejected so that nothing reaches a provider unscanned.

`GET /health` reports whether the gateway is up.

## Configuration

The gateway reads these environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `PROVIDER` | `mock` | Only `mock` is supported |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Address to listen on |
| `MOCK_PROVIDER_URL` | `http://localhost:9000` | Where to find the mock provider |

## Project structure

```
cmd/gateway/        starts the HTTP server and wires everything together
internal/
  core/             pure logic, no network or file access (checked by a test)
    detect/         regex detectors
    policy/         chooses an action
    redact/         not built
  ports/            interfaces: Detector, Provider
  adapters/
    provider/       model clients
    ratelimit/      not built
    policysource/   not built
    audit/          not built
  pipeline/         the request steps: scan, decide, forward
  server/           HTTP handling
detector/           Python PII service (template, not used yet)
mockprovider/       fake LLM API
policies/           example policy, not loaded yet
benchmark/          detection benchmark, not built
testdata/           synthetic data only
docs/               design, threat model and folder structure
```

## Development

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

## Contributing

1. Create a branch from `main`.
2. Run the development commands above.
3. Open a pull request. CI checks formatting, runs the tests, and scans the Git history for secrets with [Gitleaks](https://github.com/gitleaks/gitleaks).

Project standards for people and coding agents are in [AGENTS.md](AGENTS.md).
