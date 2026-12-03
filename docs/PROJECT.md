# Project

`sk031-llm-incident-runbook` provides a deterministic CLI and agent skill pack for triaging LLM production incidents and writing structured post-mortems from agent transcripts.

## Factory run sk031 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6808 | 42902 | 0 | 0 | 0.8853 |
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6808 | 33673 | 0 | 0 | 0.7007 |
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6862 | 33471 | 0 | 0 | 0.6969 |
| 2026-12-03 | fix-1 | google/gemini-3.8-flash | no | 113113 | 1234 | 0 | 157626 | 0.1013 |
| 2026-12-03 | audit | google/gemini-3.8-flash | no | 121887 | 666 | 0 | 462150 | 0.1286 |

Total: $2.5127. Prices: vertex line, as measured by its adapter. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).
