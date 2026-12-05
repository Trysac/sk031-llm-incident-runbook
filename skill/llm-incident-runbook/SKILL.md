---
name: llm-incident-runbook
description: "Triage LLM app incidents with a runbook (hallucination, cost spike, rate limit, stuck agent) and write a post-mortem of a failed agent run: timeline, root cause, actions. Use when an LLM feature misbehaves in production or an agent run fails."
metadata:
  version: "1.0.0"
---

# LLM Incident Runbook (Lite)

## When to use

- "We have an LLM incident in production"
- "Our token cost spiked"
- "Write the post-mortem for this failed agent run"
- "Reconstruct the agent timeline"
- "We are receiving 429 rate limit errors"

## When NOT to use

- Defining SLOs and burn-rate alerts before incidents happen: use sre-runbooks-slo.
- Incidents in non-LLM infrastructure (databases, Kubernetes, networking): use your service runbooks or sre-runbooks-slo.
- A sustained cost trend rather than a spike: analyze it with llm-finops.
- Systematic evaluation of agent runs across many transcripts: use agent-trajectory-evals.
- Security incidents such as a leaked key: revoke and rotate first, then follow your security response process; agent-config-audit has a rotation plan for leaked tokens.

## Agent Flow

1. **Classify the incident** using `references/incident-types.md` (hallucination, cost spike, rate limit, or stuck agent).
2. **Contain the impact**: apply the immediate mitigation steps in the matching runbook (rate limit cap, prompt rollback, or model fallback).
3. **Gather evidence**: export the JSONL agent transcript or structured event log.
4. **Reconstruct the timeline**: run `sh scripts/timeline.sh <transcript.jsonl>` (or `llm-incident timeline --in <transcript.jsonl>`).
5. **Identify the first anomaly**: inspect the earliest rule finding (`SK031-R01`..`SK031-R05`) and isolate the root cause.
6. **Draft the post-mortem**: document impact, root cause, contributing factors, and timeline.
7. **Assign preventive actions**: verify every action item has an owner and due date (`SK031-R06`).

## Running the Lite Script Without the CLI

```sh
sh skill/llm-incident-runbook/scripts/timeline.sh path/to/transcript.jsonl
```

The script outputs findings in `file:line: RULE message` format and exits with:
- `0`: No anomalies found.
- `1`: Anomalies detected.
- `2`: Usage or input error.
