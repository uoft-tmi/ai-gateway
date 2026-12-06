# PII detector

A Python service that finds personal information in text. This is a template:
`/detect` returns `503` until detection is built. The gateway doesn't call it yet.

## Run

From this folder, with Python 3.12:

```sh
python3 -m venv .venv
source .venv/bin/activate
pip install -e '.[dev]'
pytest
uvicorn app.main:app --port 8081
```

## API

`POST /detect` takes `{"text": "..."}` and returns
`{"findings": [{"category": "email", "start": 6, "end": 28}]}`.
Offsets are UTF-8 bytes, with `end` exclusive.

## Parts to build

| Part | Where |
| --- | --- |
| Presidio detection and a pinned spaCy model | `app/analyzer.py`, `Dockerfile` |
| Byte offsets | `app/analyzer.py` |
| Student numbers and codenames | `app/recognizers.py` |
| Readiness check | `app/main.py` |
| Go client for `/detect` and parallel detectors | `../internal/detect/` |
| Compose service and CI job | `../docker-compose.yml`, `../.github/workflows/ci.yml` |

## Rules

- Never log or return request text or detected values.
- If detection fails, return an error, never an empty list.
- Use only synthetic data.
