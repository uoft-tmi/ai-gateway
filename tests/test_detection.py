import pytest

from gateway.detection import Finding, RegexDetector


@pytest.mark.parametrize(
    "prompt",
    [
        "my email is a@b.com",
        "contact j.doe@mail.utoronto.ca today",
        "send it to first_last+tag@example.org.",
    ],
)
def test_detects_email(prompt: str) -> None:
    findings = RegexDetector().detect(prompt)
    assert len(findings) == 1
    assert findings[0].category == "email"


@pytest.mark.parametrize(
    "prompt",
    [
        "hello",
        "follow me @handle",
        "user@localhost",
        "my email isn't working",
    ],
)
def test_ignores_non_email(prompt: str) -> None:
    assert RegexDetector().detect(prompt) == []


def test_finding_positions_cover_the_email() -> None:
    prompt = "my email is a@b.com, reply soon"
    [finding] = RegexDetector().detect(prompt)
    assert finding == Finding("email", 12, 19)
    assert prompt[finding.start : finding.end] == "a@b.com"


def test_finds_every_email() -> None:
    prompt = "cc a@b.com and c@d.ca"
    assert len(RegexDetector().detect(prompt)) == 2
