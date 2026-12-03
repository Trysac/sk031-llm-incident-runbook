# Usage

`llm-incident` (also available as `llm-incident-runbook`) reconstructs deterministic UTC timelines from agent transcripts, detects operational anomalies (`SK031-R01`..`SK031-R06`), and generates blameless post-mortems.

## Commands

### `timeline`

Orders events by timestamp in UTC and runs rules `SK031-R01` through `SK031-R05`.

```sh
llm-incident timeline --in transcript.jsonl [--format json|md]
```

- `--in FILE`: Path to JSONL transcript (required).
- `--format json|md`: Output format (default: `json`).

### `postmortem`

Builds a structured post-mortem from a transcript and optional incident metadata.

```sh
llm-incident postmortem --in transcript.jsonl [--meta incident.yaml] [--format md|json]
```

- `--in FILE`: Path to JSONL transcript (required).
- `--meta FILE`: Optional `incident.yaml` or JSON metadata (`id`, `title`, `impact`, `root_cause`, `owner`, `action`, `due`).
- `--format md|json`: Output format (default: `md`).

### `check`

Checks a post-mortem file (Markdown or JSON) for completeness (`SK031-R06`).

```sh
llm-incident check --postmortem postmortem.md [--format json|md]
```

- `--postmortem FILE`: Path to post-mortem file (required).
- `--format json|md`: Output format (default: `json`).

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Clean run: no anomalies found, or post-mortem generated / verified. |
| `1` | One or more anomalies (`SK031-R01`..`SK031-R06`) found. |
| `2` | Usage error, missing file, malformed JSON, or invalid timestamp. |
