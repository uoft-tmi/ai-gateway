# Test data

Synthetic data only. Never add real personal, client or credential data.

## `detection.jsonl`

Labelled prompts for the detection benchmark (`go run ./cmd/benchmark`).
One JSON object per line:

```json
{"text": "cc a@b.com, reply to a@b.com", "findings": [
  {"category": "email", "value": "a@b.com"},
  {"category": "email", "value": "a@b.com"}]}
```

- List every sensitive value in `findings`. A value that appears twice is
  listed twice; labels match occurrences in order.
- Byte offsets are computed when the file is loaded. Labels use values, not
  offsets, because offsets are easy to get wrong by hand, especially after
  non-ASCII text.
- Use `"findings": []` for prompts with nothing sensitive. Include hard
  negatives that look sensitive but aren't (IDs, dates, version numbers).
- Include hard positives the detectors miss today, so the report shows the
  gaps.
- Use fake values: `example.com` addresses, 555 phone numbers, published test
  card numbers and documented example keys, so secret scanners don't flag
  them.
- Leave out private-key headers. The label repeats the header on the same
  line, and Gitleaks reads the pair as a whole key block. The Go unit tests
  cover that pattern instead.
