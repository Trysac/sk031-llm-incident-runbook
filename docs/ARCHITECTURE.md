# Architecture

`llmincidentrunbook` is structured as a zero-dependency Go library with thin CLI entry points and self-contained POSIX skill packs:

1. **Core Library (`llmincidentrunbook.go`)**:
   - `ParseEvents`: Enforces `MaxInputBytes` (10 MiB), parses JSONL transcripts, normalizes timestamps to UTC (`RFC3339`), and performs a stable sort by timestamp and original line number.
   - `AnalyzeTimeline`: Evaluates rules `SK031-R01` through `SK031-R05` deterministically and records `first_anomaly`.
   - `BuildPostmortem` & `CheckPostmortem`: Generates blameless post-mortems in Markdown or JSON and verifies `SK031-R06` completeness.
2. **CLI (`cmd/llm-incident` and `cmd/llm-incident-runbook`)**:
   - Delegates to `RunCLI` with injected `FileReader` and `io.Writer` streams.
3. **Skill Packs (`skill/llm-incident-runbook` and `pro/llm-incident-runbook`)**:
   - Provide agent runbooks, checklists, and standalone POSIX `sh`/`awk` scripts.
