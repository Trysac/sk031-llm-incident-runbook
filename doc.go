// Package llmincidentrunbook is a small, dependency-free Go library: Triage LLM app incidents with a runbook (hallucination, cost spike, rate limit, stuck agent) and write a post-mortem of a failed agent run: timeline, root cause, actions
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package llmincidentrunbook
