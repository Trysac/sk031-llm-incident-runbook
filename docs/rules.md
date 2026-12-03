# Rules

## SK031-R01 — Repeated Error Without Strategy Change

- **What**: Detects the same error occurring more than `N` consecutive times (default `N = 3`) with the same strategy or tool.
- **Why**: Agents stuck in retry loops waste budget and latency without making progress.
- **Fix**: Introduce exponential backoff, switch fallback tools/models, or break the loop after a small retry budget.
- **Heuristic caveat**: Legitimate polling loops that report transient status in the `error` field can trigger this rule unless marked with a polling strategy.

## SK031-R02 — Step Token Spike

- **What**: Detects any event whose `tokens` count exceeds `K` times the transcript median (default `K = 5.0`).
- **Why**: Unbounded tool outputs or recursive context stuffing cause sudden cost spikes and context-window overflows.
- **Fix**: Truncate tool outputs, summarize intermediate context, and enforce per-step token budgets.
- **Heuristic caveat**: Short runs where most steps use near-zero tokens and one synthesis step generates a long report may exceed `5x` the median.

## SK031-R03 — Ignored Tool Error

- **What**: Detects a tool invocation that fails (`status: "error"` or non-empty `error`) followed immediately by normal execution without a `retry`, `fallback`, `error_handler`, `verify`, or `abort` step.
- **Why**: Continuing after a failed tool call often leads the model to hallucinate the missing data.
- **Fix**: Route tool errors to explicit retry, fallback, or graceful abort states before proceeding.
- **Heuristic caveat**: Optional enrichment tools whose failure is benign should log `status: "degraded"` rather than `error`.

## SK031-R04 — Excessive Pause Between Events

- **What**: Detects a time gap between consecutive sorted events greater than the threshold (default `300` seconds).
- **Why**: Long silent gaps indicate hung tool calls, missing client timeouts, or deadlocked agent loops.
- **Fix**: Set strict per-call timeouts on LLM and tool requests.
- **Heuristic caveat**: Human-in-the-loop approval pauses exceed 300s by design; adjust `pause_threshold_s` when analyzing interactive runs.

## SK031-R05 — Final Response Without Verification

- **What**: Detects a `final`, `final_answer`, or `response` event emitted when `verified` is not `true` and no prior `verify` step succeeded.
- **Why**: Unverified final outputs increase customer-visible hallucinations and policy violations.
- **Fix**: Add a lightweight schema, citation, or guardrail verification step before emitting the final response.
- **Heuristic caveat**: Read-only greeting or refusal responses may not require an external verification step.

## SK031-R06 — Incomplete Post-Mortem

- **What**: Detects a post-mortem missing a concrete `root_cause`, `action`, or `owner` (or using placeholders like `TBD`, `TODO`, `none`).
- **Why**: Post-mortems without a root cause or owned remediation items do not prevent recurrence.
- **Fix**: Populate the `Root Cause` section and assign every action item a specific owner and due date.
- **Heuristic caveat**: Draft documents checked before incident review completes will trigger `SK031-R06` until owners are assigned.
