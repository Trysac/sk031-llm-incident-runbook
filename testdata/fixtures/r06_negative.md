# Post-Mortem: Complete Report

## Root Cause
Rate limit loop without backoff.

## Actions
- Add exponential backoff (Owner: alice-sre, Due: 2025-04-01)
