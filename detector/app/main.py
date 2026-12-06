"""HTTP API for the PII detection service.

Never log or return request text or detected values.
"""

import logging

from fastapi import FastAPI, HTTPException, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

from app import analyzer

# Longer text is rejected, never truncated.
MAX_TEXT_CHARS = 100_000

logger = logging.getLogger("detector")
app = FastAPI(title="PII detector")


class DetectRequest(BaseModel):
    text: str = Field(max_length=MAX_TEXT_CHARS)


class Finding(BaseModel):
    category: str
    start: int  # UTF-8 byte offset
    end: int  # UTF-8 byte offset, exclusive


class DetectResponse(BaseModel):
    findings: list[Finding]


@app.exception_handler(RequestValidationError)
def invalid_request(request: Request, exc: RequestValidationError) -> JSONResponse:
    # FastAPI's default response repeats the input, which may be sensitive.
    return JSONResponse(status_code=422, content={"detail": "invalid request"})


@app.get("/health")
def health() -> dict[str, str]:
    # TODO: return 503 until the model has loaded.
    return {"status": "ok"}


@app.post("/detect")
def detect(request: DetectRequest) -> DetectResponse:
    try:
        findings = analyzer.analyze(request.text)
        return DetectResponse(findings=findings)
    except Exception as exc:
        # Log the type only: the message could contain request text.
        logger.error("detection failed: %s", type(exc).__name__)
        raise HTTPException(status_code=503, detail="detection failed") from None
