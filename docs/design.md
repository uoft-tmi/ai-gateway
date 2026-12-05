# Privacy-Preserving LLM Gateway

## Project summary

Build a gateway for prompts that are sent to external model providers.

**Proposal:** [Project 7: Privacy-Preserving LLM Gateway](https://docs.google.com/document/d/1oDY23HJIKzhTuS8ukdYnuBkjADiQgc19OZtcNxqMAf0/edit?usp=sharing)

**Why it matters:** Organizations send sensitive data (internal documents, source code, credentials, client data) to external LLM providers. Even with no-training agreements, that data can be retained, logged, or exposed in an incident.

**What it does:** Detects sensitive information in a prompt and applies a policy (allow, redact, block, or route to a local model) before anything leaves. Multiple gateway instances share rate limits so rules apply consistently.

**Possible extensions (from the proposal):** user-defined policies, distributed policy updates, multiple providers, failure handling, idempotency, secure audit logging.

## Core features

- Protect sensitive info
- Policy updates for multiple instances
- Agnostic providers
- Logging
- Observability for the gateway instances

## Decisions

- Language: Go for the gateway. Goroutines run the detection checks in parallel and handle streamed responses.
- PII detection uses Python. The gateway itself stays in Go. See [PII detection](#pii-detection-proposed).
- One gateway instance for v1. Rate limiting and policy loading sit behind interfaces, so more instances can be added later.
- Development: everyone runs the whole system locally with Docker Compose. Nothing is hosted for now; a shared or demo instance can be added later if needed.
- Model spending is capped by per-key budgets in the gateway itself. Everyday development uses a mock provider that costs nothing.

## Sensitive data in scope

Proposed answer to the first open question, based on the categories in the proposal. To confirm at the next team meeting.

- Credentials: API keys, passwords, access tokens, private keys
- Personal information: names, email addresses, phone numbers, student and ID numbers
- Client and internal data: client names, project codenames, internal hostnames and URLs
- Source code, especially code with embedded secrets

## PII detection (proposed)

To confirm with the team: how the Python code connects to the gateway, and which library it uses.

- A small Python service (`detector`) runs next to the gateway in Docker Compose. The gateway calls it over HTTP through the existing `Detector` interface, so `Finding`, `Action` and the public API stay the same.
- It uses [Microsoft Presidio](https://github.com/microsoft/presidio), which combines patterns with spaCy named-entity recognition, and runs locally. It covers personal information such as names, email addresses and phone numbers. Student and ID numbers, client names and project codenames need custom recognisers.
- The Go regex detectors keep handling credentials, and run in parallel with the service.
- **Fail closed:** if the service is unreachable, times out, or returns an error or an invalid response, nothing is forwarded (`503`).
- **Offsets:** `Finding` uses byte offsets, but Python string indices count characters. The service converts to UTF-8 byte offsets before replying, with tests on non-ASCII text.
- **Privacy:** neither side logs prompts or detected values. The service is reachable only inside the Compose network, and its responses carry categories and offsets, not the values.
- **Cost:** the service adds latency, memory and a larger image. The detection benchmark should measure latency as well as accuracy.

Internal API:

```
POST /detect
{"text": "Email jane.smith@example.com"}

200 OK
{"findings": [{"category": "email", "start": 6, "end": 28}]}
```

## Architecture (v1)

One gateway handles each request in this order:

1. Check the caller's key and rate limit.
2. Detect sensitive data in the prompt.
3. Apply the policy: allow, redact, block, or route to a local model.
4. Send the prompt, redacted if needed, to the external provider or the local model.
5. Restore any placeholders in the response and return it to the user.
6. Write an audit log entry for the request.

Policies are loaded from a file and reloaded when the file changes.

```mermaid
flowchart TD
    client([Client app]) --> auth{"Valid key and<br/>within rate limit?"}
    auth -- No --> reject["Reject: 401 or 429"]
    auth -- Yes --> detect["Detect sensitive data<br/>(detectors run in parallel)"]
    detect <-.-> pii["Python PII service<br/>(Presidio, proposed)"]
    detect --> policy{"Policy decision"}
    policyfile[("policy.yaml<br/>reloaded on change")] -.-> policy

    policy -- allow --> external["External provider<br/>(mock in development)"]
    policy -- redact --> redact["Swap values for placeholders<br/>(EMAIL_1, PERSON_1)"]
    redact --> external
    policy -- route_local --> local["Local model (Ollama)"]
    policy -- block --> blocked["Return error explaining<br/>what was found"]

    external --> restore["Restore placeholders<br/>in the response"]
    local --> restore
    restore --> response([Response to client])

    reject -.-> log["Log decision and metrics<br/>(no prompt content)"]
    blocked -.-> log
    response -.-> log
```

**Note:** a distributed version, with several gateway instances sharing rate limits and policy updates, is out of scope for now and could become a future v2.

## Local development

Everyone runs the full system on their own laptop with Docker Compose. One command starts the gateway, its database, and a fake LLM provider, so you can build and test without API keys or spending money.

### Prerequisites

- Git, and access to the team's GitHub repo
- Docker Desktop (includes Docker Compose)
- Go, latest stable release, to run tests and the gateway outside Docker
- Python 3, for the PII detection service and benchmark scripts
- Optional: [Ollama](https://ollama.com), to test routing prompts to a local model

### Repository layout (proposed)

```
privacy-llm-gateway/
├── cmd/gateway/        # main.go: starts the HTTP server
├── internal/
│   ├── ratelimit/      # in-memory rate limiter, behind an interface
│   ├── detect/         # Detector interface, regex patterns, PII service client
│   ├── policy/         # loads policy.yaml and decides allow / redact / block / route local
│   ├── redact/         # swaps values for placeholders and restores them
│   ├── provider/       # clients for the mock, OpenAI, Anthropic, and Ollama
│   └── audit/          # writes audit log entries to Postgres
├── detector/           # Python: PII detection service
├── mockprovider/       # fake LLM API that returns canned replies
├── policies/
│   └── policy.yaml
├── benchmark/          # Python: labelled prompts and scoring scripts
├── testdata/           # synthetic prompts only, never real data
├── docker-compose.yml
├── .env.example
└── README.md
```

### Services

`docker compose up` starts these:

| Service | Port | Purpose |
| :--- | :--- | :--- |
| gateway | 8080 | The Go gateway, with an OpenAI-compatible endpoint |
| detector | internal only | Python PII detection service |
| postgres | 5432 | Stores audit log entries |
| mockprovider | 9000 | Fake LLM API for everyday development; costs nothing |
| ollama (optional) | 11434 | Local model for the "route local" policy |

### Configuration

Copy `.env.example` to `.env` and fill it in. `.env` is listed in `.gitignore`, so keys never get committed.

```
PROVIDER=mock             # mock | openai | anthropic
OPENAI_API_KEY=           # only needed when testing a real provider
ANTHROPIC_API_KEY=
DATABASE_URL=postgres://gateway:gateway@postgres:5432/gateway?sslmode=disable
POLICY_FILE=/app/policies/policy.yaml
LOCAL_MODEL_URL=http://ollama:11434
DETECTOR_URL=http://detector:8081
```

### Example policy file

A starting point for `policies/policy.yaml`. Each rule names a detector and the action to take when it fires.

```yaml
version: 1
default_action: allow
rules:
  - name: credentials
    detector: credential      # API keys, tokens, private keys
    action: block
  - name: emails
    detector: email
    action: redact
  - name: client-names
    detector: client_name
    action: route_local
```

### First run

1. Clone the repo and enter it:
   ```
   git clone <repo-url> && cd privacy-llm-gateway
   ```
2. Create your config: `cp .env.example .env`
3. Start everything: `docker compose up --build`
4. Send a test prompt that contains a (fake) email address:
   ```
   curl -s http://localhost:8080/v1/chat/completions \
     -H "Authorization: Bearer dev-key-1" \
     -H "Content-Type: application/json" \
     -d '{"model": "mock", "messages": [{"role": "user", "content": "Email jane.smith@example.com about the Q3 report"}]}'
   ```
5. Check that it worked:
   - The mock provider received `EMAIL_1` instead of the address (it logs what it receives).
   - The reply you got back contains the real address again.
   - The audit log has one entry with a `redact` decision:
     ```
     docker compose exec postgres psql -U gateway -c "SELECT created_at, decision, rule FROM audit_log ORDER BY created_at DESC LIMIT 5;"
     ```

Getting this first run working end to end is the first milestone.

### Everyday workflow

- Run the tests: `go test -race ./...`
- Run the detection benchmark against your local gateway: `python benchmark/run.py --gateway http://localhost:8080`
- Work on a branch and open a pull request. GitHub Actions runs the tests on every pull request.
- Use the mock provider by default. Switch `PROVIDER` to a real provider only for end-to-end checks, using your own key with a spending limit set on the provider's dashboard.

### Ground rules for a privacy project

- **Synthetic data only.** Never put real personal data, client data, or real credentials into prompts, test files, issues, or chat. Use made-up values (Python's Faker library generates realistic ones) and fake keys that only look real.
- **Never commit `.env` or any API key.** If a key is committed by accident, revoke it with the provider right away; deleting the commit is not enough.
- **Keep local audit logs local.** Don't share database dumps.

## Ideas

| Idea | Why | Suggested by |
| :--- | :--- | :--- |
| **Detection benchmark and shadow mode.** Test the detector on a labelled set of prompts and measure how much it catches and how often it's wrong. Shadow mode runs the gateway without enforcing anything and records what it *would* have done in the request logs and metrics. | If the detector misses things, data leaks. If it over-flags, people stop using the gateway. Real numbers show how well it works, and shadow mode lets a team tune the rules safely before switching enforcement on. | Arish |
| **Reversible redaction.** Instead of replacing sensitive values with `[REDACTED]`, swap each one for a consistent placeholder (`Jane Smith` → `PERSON_1`, `acme-corp.com` → `DOMAIN_1`). Send the placeholder version to the provider, then put the real values back into the response before the user sees it. The mapping stays in memory for that one request only. | Plain redaction often breaks the answer, because the model can't reason about something that's just a blank. With placeholders the model still knows "PERSON_1 emailed PERSON_2" and gives a useful reply, yet the provider never sees the real data. Users get privacy without worse answers, so they keep using the gateway. | Peter |
| **Tell the user what was caught, and let them report mistakes.** When the gateway redacts or blocks, the response says what it found and which rule applied (e.g. "1 API key blocked, 2 emails redacted"). A "this was wrong" option logs a false positive or a miss. Reports are appended to a local `feedback.jsonl` file that the benchmark can import. | A silent gateway feels broken and people route around it. Explanations build trust, and each report becomes a new labelled example for Arish's detection benchmark, so the detector improves from real use. | Peter |
| Detect contexts as a whole rather than key words | | Audrey |
| **Redaction strategy comparison.** Run the same prompts three ways: raw, plain `[REDACTED]`, and reversible placeholders. Score answer quality for each. | This is the project's headline result. If placeholders keep most of the answer quality while leaking nothing, that one chart justifies the gateway. | Peter |
| **Adversarial test set.** Add prompts that try to sneak data past the detector: base64-encoded keys, secrets split across lines, "jane dot smith at example dot com", keys pasted inside code comments. | Real users (and careless scripts) don't format sensitive data neatly. Measuring recall on obfuscated inputs shows where the detector is weak, not just where it's strong. | Peter |
| **Tiered detection.** Run fast pattern detectors on every prompt, and call the slower contextual detector only when patterns find nothing conclusive or the prompt looks risky. | Contextual detection adds latency. Tiering keeps most requests fast while still catching what patterns miss, and the speed vs. recall tradeoff is easy to measure. | Peter |
| **Policy test command and linter.** A CLI that runs a folder of sample prompts through a policy file and prints what each would get, and warns about conflicting or unreachable rules. | Policies are easy to get wrong. This lets anyone check a rule change before reloading it, and it forces the team to define rule precedence explicitly. | Peter |
| **Per-key policies.** Each API key can be assigned its own policy, e.g. a stricter one for a team handling client data. | Different teams have different risk levels. One global policy is either too strict for some or too loose for others. | Peter |
| **Drop-in demo with an existing chat app.** Because the gateway exposes an OpenAI-compatible endpoint, point an existing chat interface (such as Open WebUI) at it by changing its base URL. | No frontend to build, and it shows the gateway working with real tools in a demo, with redaction notices appearing live. | Peter |
| **Sensitivity- and cost-aware routing.** Tag each provider and the local model with a trust tier, and let rules say which data categories may go to which tier (e.g. internal hostnames only to providers with a zero-retention agreement). Extend "route local" so simple, non-sensitive prompts also go to the local model, and only prompts that need a stronger model go to an external provider. | Makes "agnostic providers" meaningful for privacy, sends less data outside, and spends less money. The result is easy to show: cost and share of prompts kept local versus answer quality on a benchmark set. | Peter |
| **Resilience and failover.** Timeouts, retries with idempotency keys, a circuit breaker per provider, and failover only to providers with the same or higher trust tier. If none is available, fail closed. Test with a chaos mode in the mock provider: errors, slow replies, and streams cut off mid-response. | Covers "failure handling" and "idempotency" from the proposal. Failover that respects trust tiers is what makes this a privacy feature rather than generic infrastructure, and chaos tests give measurable results such as error rate and recovery time during an outage. | Peter |
| **Stretch goal: privacy-safe response cache.** Exact-match cache of redacted prompts only, separate per key, with short expiry. No similarity matching. | Saves cost and time on repeated prompts. Kept deliberately narrow, because a shared or similarity-based cache can leak one user's content to another and stores the kind of data the gateway exists to protect. | Peter |

## Open questions

- What information are we specifically targeting to be secure?

## Next steps

- [ ] Agree on the sensitive data categories at the next meeting
- [ ] Set up the GitHub repo with the layout, `docker-compose.yml`, and `.env.example` above
- [ ] Get the first run working end to end with the mock provider
- [ ] Build a labelled test set of 100 to 200 synthetic prompts for the detection benchmark
- [ ] Choose the v1 detection approach: patterns first, then context
- [ ] Confirm the Python PII service and Presidio
- [ ] Assign an owner to each idea in the table
