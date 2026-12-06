from fastapi.testclient import TestClient

from app.main import MAX_TEXT_CHARS, app

client = TestClient(app)


def test_health():
    assert client.get("/health").status_code == 200


# Replace this once analyze is implemented.
def test_unimplemented_detection_fails():
    response = client.post("/detect", json={"text": "hello"})
    assert response.status_code == 503
    assert "findings" not in response.json()


def test_invalid_request_is_not_echoed():
    response = client.post("/detect", json={"text": ["jane.smith@example.com"]})
    assert response.status_code == 422
    assert "jane.smith" not in response.text


def test_long_text_is_rejected():
    response = client.post("/detect", json={"text": "a" * (MAX_TEXT_CHARS + 1)})
    assert response.status_code == 422
