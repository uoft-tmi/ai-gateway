"""HTTP entry point: detect, decide, then forward."""

import logging
from uuid import uuid4

from fastapi import FastAPI
from pydantic import BaseModel

from gateway.detection import Detector, PlaceholderDetector, RegexDetector
from gateway.policy import Action, DefaultPolicy, Policy
from gateway.providers import EchoProvider, Provider

logger = logging.getLogger("uvicorn.error")


class PromptRequest(BaseModel):
    prompt: str


class PromptResponse(BaseModel):
    request_id: str
    action: Action
    output: str | None = None


def create_app(
    detector: Detector | None = None,
    policy: Policy | None = None,
    provider: Provider | None = None,
) -> FastAPI:
    detector = detector or RegexDetector()
    policy = policy or DefaultPolicy()
    provider = provider or EchoProvider()
    app = FastAPI(title="ai-gateway")

    @app.get("/health")
    async def health() -> dict[str, str]:
        return {"status": "ok"}

    @app.post("/v1/prompt")
    async def prompt(request: PromptRequest) -> PromptResponse:
        request_id = str(uuid4())
        action = policy.decide(detector.detect(request.prompt))
        # Never log the prompt itself.
        logger.info("request_id=%s action=%s", request_id, action)

        # Only ALLOW forwards. Until REDACT and ROUTE_LOCAL are implemented,
        # they send nothing, the same as BLOCK.
        output = None
        if action is Action.ALLOW:
            output = await provider.complete(request.prompt)
        return PromptResponse(request_id=request_id, action=action, output=output)

    return app


app = create_app()
