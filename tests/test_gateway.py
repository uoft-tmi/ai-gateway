from fastapi.testclient import TestClient

from gateway.detection import Finding
from gateway.main import create_app


class FlagEverything:
    def detect(self, prompt: str) -> list[Finding]:
        return [Finding("test", 0, len(prompt))]


def test_health() -> None:
    client = TestClient(create_app())
    assert client.get("/health").json() == {"status": "ok"}


def test_clean_prompt_is_forwarded() -> None:
    client = TestClient(create_app())
    body = client.post("/v1/prompt", json={"prompt": "hello"}).json()
    assert body["action"] == "allow"
    assert body["output"] == "hello"


def test_flagged_prompt_is_not_forwarded() -> None:
    client = TestClient(create_app(detector=FlagEverything()))
    body = client.post("/v1/prompt", json={"prompt": "secret"}).json()
    assert body["action"] == "block"
    assert body["output"] is None


def test_prompt_with_email_is_blocked() -> None:
    client = TestClient(create_app())
    body = client.post("/v1/prompt", json={"prompt": "my email is a@b.com"}).json()
    assert body["action"] == "block"
    assert body["output"] is None
