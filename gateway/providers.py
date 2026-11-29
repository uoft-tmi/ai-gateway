"""Sends prompts to a model."""

from typing import Protocol


class Provider(Protocol):
    async def complete(self, prompt: str) -> str: ...


class EchoProvider:
    """Returns the prompt without any network call. Replace with a real provider."""

    async def complete(self, prompt: str) -> str:
        return prompt
