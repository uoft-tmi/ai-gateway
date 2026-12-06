"""Finds PII in text with Presidio."""

# Presidio entity -> gateway category. Only these are in scope.
CATEGORIES = {
    "PERSON": "person",
    "EMAIL_ADDRESS": "email",
    "PHONE_NUMBER": "phone",
}


def analyze(text: str) -> list[dict]:
    """Return findings as {"category", "start", "end"}, with byte offsets.

    Raise on any failure. An empty list means the text was checked and is clean.
    """
    # TODO:
    # 1. Create the Presidio AnalyzerEngine once, at startup.
    # 2. Add the recognizers from app/recognizers.py.
    # 3. Analyze the text for the entities in CATEGORIES.
    # 4. Convert Presidio's character offsets with to_byte_offsets.
    raise NotImplementedError


def to_byte_offsets(text: str, start: int, end: int) -> tuple[int, int]:
    """Convert character offsets to UTF-8 byte offsets."""
    # TODO: implement, and test with non-ASCII text.
    raise NotImplementedError
