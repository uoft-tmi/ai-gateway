# AI Gateway

[![CI](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml)

AI Gateway is a security checkpoint between your apps and AI providers. It
checks who is asking, limits how often they can ask, and keeps private data out
of prompts. Email addresses are replaced before a prompt leaves, then restored
in the reply.

```
You send            Write a reply to jane@example.com
Provider receives   Write a reply to [EMAIL_1]
You get back        Here is a draft to jane@example.com: ...
```

It is written in Go with no third-party dependencies.

> [!WARNING]
> This is an early version that detects only a few kinds of data. Do not send
> real sensitive data through it.

## Try the demo

With [Go](https://go.dev/dl/) 1.26 or later:

```sh
go run ./cmd/demo
```

The demo uses a built-in mock provider, so it needs no API key. To try your own
prompt:

```sh
go run ./cmd/demo "Email sam@example.com and alex@example.com about lunch"
```

## How it works

```
app ──▶ check key ──▶ rate limit ──▶ detect ──▶ decide ──▶ redact ──▶ provider
                                                                         │
app ◀─────────────────────────── restore ◀───────────────────────────────┘
```

| Found in the prompt | What happens |
| --- | --- |
| Nothing | Forwarded unchanged |
| Email addresses | Replaced with placeholders, then restored in the reply |
| API keys, access tokens or private keys | Blocked |

- **Known callers only:** each app has its own key. The gateway stores only a
  hash of it.
- **Fails closed:** if any check fails, nothing is forwarded.
- **Streams replies:** text is passed on as it arrives, even when a placeholder
  is split across several pieces.
- **Keeps requests separate:** original values are held in memory for one
  request only. Prompts, detected values and keys are never logged.

## Run the gateway

**1. Create a key** for each app that will use the gateway:

```sh
go run ./cmd/gateway newkey my-app
```

This prints the key for the app, and a `GATEWAY_KEYS` setting for the gateway.

**2. Start the gateway** and a mock provider, in two terminals:

```sh
go run ./mockprovider
```

```sh
export GATEWAY_KEYS=my-app:...   # from step 1
go run ./cmd/gateway
```

Or, with Docker, put the `GATEWAY_KEYS` line in a file named `.env` and run
`docker compose up --build`.

**3. Send a request** with the app's key:

```sh
curl -N http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer gw_..." \
  -H "Content-Type: application/json" \
  -d '{"model": "mock", "stream": true, "messages": [{"role": "user", "content": "Write a reply to jane@example.com"}]}'
```

### Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `GATEWAY_KEYS` | Required | Allowed callers, as `id:hash` separated by commas |
| `RATE_LIMIT_PER_MINUTE` | `60` | Requests each caller can make per minute |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Address the gateway listens on |
| `PROVIDER_URL` | `http://localhost:9000` | Base URL of an OpenAI-compatible provider |

### API

`POST /v1/chat/completions` accepts `model`, `messages` and `stream`. Other
fields are rejected, so that nothing is forwarded without being checked. The
`X-Gateway-Action` response header is `allow`, `redact` or `block`.

| Status | Meaning |
| --- | --- |
| `200` | Forwarded, with any emails redacted |
| `400` | Invalid request or unsupported field |
| `401` | Missing or invalid gateway key |
| `403` | Blocked by the policy |
| `429` | Over the rate limit; `Retry-After` says how many seconds to wait |
| `502` | The provider failed |
| `503` | A safety check failed, so nothing was forwarded |

`GET /health` reports whether the gateway is running.

## Limitations

- Detection uses patterns, so it misses names, addresses, phone numbers and
  unusual formats.
- If the model rewrites a placeholder, such as `[Email 1]`, it isn't restored.
- Placeholders are also restored inside links. A malicious document in a prompt
  could use that to leak an email, so don't use untrusted content yet.
- Providers that need an API key aren't supported yet.
- Rate limits are kept in memory, so they reset on restart and aren't shared
  between gateway instances.

## Project structure

```
cmd/gateway/        gateway server
cmd/demo/           terminal demo
mockprovider/       mock provider server
internal/gateway/   keys, limits, detection, policy, redaction and streaming
internal/mockllm/   canned replies
```

## Development

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

See [AGENTS.md](AGENTS.md) for project standards.
