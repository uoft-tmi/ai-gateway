"""Finds sensitive information in a prompt."""

import re
from dataclasses import dataclass
from typing import Protocol


@dataclass(frozen=True)
class Finding:
    category: str
    start: int
    end: int


class Detector(Protocol):
    def detect(self, prompt: str) -> list[Finding]: ...


class PlaceholderDetector:
    """Detects nothing. Replace with a real detector."""

    def detect(self, prompt: str) -> list[Finding]:
        return []


# Category name -> compiled pattern. Add new categories here.
DEFAULT_PATTERNS: dict[str, re.Pattern[str]] = {
    "email": re.compile(r"\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b"),
}


class RegexDetector:
    """Finds sensitive information by matching regular expressions."""

    def __init__(self, patterns: dict[str, re.Pattern[str]] | None = None) -> None:
        self.patterns = patterns if patterns is not None else DEFAULT_PATTERNS

    def detect(self, prompt: str) -> list[Finding]:
        findings: list[Finding] = []
        for category, pattern in self.patterns.items():
            for match in pattern.finditer(prompt):
                findings.append(Finding(category, match.start(), match.end()))
        return findings
