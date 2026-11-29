"""Finds sensitive information in a prompt."""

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
