"""Decides what to do with a prompt, given what was detected."""

from enum import StrEnum
from typing import Protocol

from gateway.detection import Finding


class Action(StrEnum):
    ALLOW = "allow"
    REDACT = "redact"
    BLOCK = "block"
    ROUTE_LOCAL = "route_local"


class Policy(Protocol):
    def decide(self, findings: list[Finding]) -> Action: ...


class DefaultPolicy:
    """Blocks any prompt with findings. Replace with configurable rules."""

    def decide(self, findings: list[Finding]) -> Action:
        return Action.BLOCK if findings else Action.ALLOW
