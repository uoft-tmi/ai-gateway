# Folder structure

The code in `internal/` is split by how it depends on the outside world. The rule: **dependencies point inward**. Adapters and the pipeline depend on ports and core. Core depends on nothing of ours.

```
cmd/gateway/    starts the server and wires everything together
internal/
  core/         pure logic
  ports/        interfaces
  adapters/     implementations that talk to the outside world
  pipeline/     the request steps
  server/       HTTP handling
```

## core

The privacy-critical logic: detecting sensitive values (`detect`), deciding an action (`policy`) and swapping values for placeholders (`redact`).

It is pure. It does no network, file or environment access, so it can be tested fast with no services running. A test in `internal/core/core_test.go` fails if core imports anything that breaks this, or any of our packages outside core.

## ports

The interfaces the pipeline needs, plus the request types they share: `Detector`, `Provider`, `Request` and `Message`. A port says what is needed, never how.

More ports (`Limiter`, `PolicySource`, `AuditSink`) will be added with their first adapter.

## adapters

The implementations of ports that touch the outside world: model providers, rate limit stores, policy sources and the audit log. Moving to several instances means adding adapters, such as a Redis rate limiter, without changing the pipeline.

## pipeline

The steps a request goes through: scan everything that will be sent, ask the policy for an action, and forward to the provider only if the action allows it. It uses ports, so it never knows which adapter is behind them. It knows nothing about HTTP.

If detection or policy fails, nothing is forwarded.

## server

The HTTP layer. It validates the request, calls the pipeline, and turns the result into a status code and JSON body.

## Adding a feature

| You want to | Put it in |
| :--- | :--- |
| Add a detection pattern or policy rule | `core` |
| Support a new model provider | `adapters/provider` |
| Add a new kind of external dependency | A port in `ports`, then an adapter |
| Add a step to request handling | `pipeline` |
| Change a status code or response body | `server` |
