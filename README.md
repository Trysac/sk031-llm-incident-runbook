# llm-incident-runbook

Triage LLM app incidents with a runbook (hallucination, cost spike, rate limit, stuck agent) and write a post-mortem of a failed agent run: timeline, root cause, actions.

## Install

```sh
go install github.com/Trysac/sk031-llm-incident-runbook/cmd/llm-incident@latest
```

## Usage

Analyze an agent JSONL transcript, generate a post-mortem, and verify completeness:

```sh
llm-incident timeline --in testdata/fixtures/r01_positive.jsonl --format json
llm-incident postmortem --in testdata/fixtures/r01_positive.jsonl --meta testdata/fixtures/incident.yaml --format md
llm-incident check --postmortem testdata/fixtures/r06_negative.md --format json
```

Example output (`timeline --format json`):

```json
{
  "events": 5,
  "anomalies": [
    {
      "rule": "SK031-R01",
      "index": 3,
      "ts": "2025-03-01T10:00:03Z",
      "severity": "error",
      "message": "error \"429 rate limit\" repeated 4 times without strategy change"
    }
  ],
  "first_anomaly": 3
}
```

Library usage:

```go
rep, err := llmincidentrunbook.AnalyzeTimeline(data, llmincidentrunbook.DefaultConfig())
```

## Exit codes

- `0`: No findings / post-mortem passes check.
- `1`: Findings detected (`SK031-R01` through `SK031-R06`).
- `2`: Usage error or invalid input (malformed JSONL, invalid timestamp, missing flags).
