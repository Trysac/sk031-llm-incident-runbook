# Deterministic UTC Timeline Sorting and Rule Engine for LLM Incident Triage

Status: accepted (generated, pending human review)

## Context

LLM applications and autonomous agents fail via silent tool errors, retry storms, token spikes, and unverified outputs. Teams need an offline, deterministic tool and skill pack to reconstruct UTC timelines, detect SK031-R01..R06 anomalies, and validate blameless post-mortems without external dependencies or network calls.

## Decision

Implement a pure standard-library Go package (llmincidentrunbook) with stable UTC timestamp sorting, a six-rule anomaly detector (SK031-R01..SK031-R06), JSON and Markdown formatters, CLI entry points, and standalone POSIX sh/awk scripts for the Lite and Pro skill packs.

## Consequences

Output is byte-identical across runs, requires zero external dependencies, enforces input size bounds, and works both as a compiled Go CLI and as portable POSIX shell scripts.
