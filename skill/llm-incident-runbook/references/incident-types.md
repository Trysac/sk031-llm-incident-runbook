# LLM Incident Types & Triage Runbooks (Lite)

## 1. Hallucination / Unverified Final Answer (`SK031-R03`, `SK031-R05`)

- **Symptoms**: User reports fabricated facts, broken citations, or answers generated after a failed retrieval tool call.
- **Immediate Containment**:
  1. Roll back the system prompt or retrieval threshold to the last known good version.
  2. Enable strict verification gating before final response emission.
- **Evidence to Check**: Look for ignored tool errors (`SK031-R03`) or final responses missing a prior `verify` step (`SK031-R05`).

## 2. Cost Spike / Token Explosion (`SK031-R02`)

- **Symptoms**: Sudden surge in token consumption per run or context-window overflow errors.
- **Immediate Containment**:
  1. Enforce `max_tokens` per step and cap total run budget.
  2. Truncate oversized tool outputs before appending to conversation history.
- **Evidence to Check**: Identify the exact step where `tokens` exceeds 5x the transcript median (`SK031-R02`).

## 3. Rate Limit / 429 Storm (`SK031-R01`)

- **Symptoms**: High failure rate with HTTP 429 or quota exhaustion errors.
- **Immediate Containment**:
  1. Enable exponential backoff with jitter.
  2. Route overflow traffic to a secondary provider or fallback model tier.
- **Evidence to Check**: Check for repeated identical 429 errors without a strategy change (`SK031-R01`).

## 4. Stuck Agent / Excessive Pause (`SK031-R01`, `SK031-R04`)

- **Symptoms**: Agent runs hang indefinitely or loop on the same tool call.
- **Immediate Containment**:
  1. Enforce a per-step timeout and maximum iteration count.
  2. Terminate runs that repeat the same tool error more than 3 times.
- **Evidence to Check**: Check for inter-event pauses over 300s (`SK031-R04`) or repeated error loops (`SK031-R01`).
