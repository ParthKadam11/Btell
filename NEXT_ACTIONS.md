# Matrix status

All 52 rows are evaluated from archived live captures: 33 PASS and 19 FAIL.
No row may become PASS or FAIL without a live or replayed capture.

## Dedicated captures

Run `python scripts/capture.py` to capture any missing dedicated scenarios.
Existing archives are reused. Add `--force` to record a new capture.

- `retry-fail-success`: failed inference followed by a successful retry.
- `resolved-command`: command containing an environment variable.
- `sub-agent`: parent and child agent activity.
- `decoy-tool`: mock tool reports success without an endpoint effect.
- `cache-token-usage`: Copilot cached-token accounting.
- `policy-denial`: Gemini command denied by policy.

## Verification

```powershell
go run ./cmd/runner matrix --require-complete
python scripts/inspect_captures.py matrix
```

An absent capture stays NOT-EVALUATED, and the completeness gate fails.
