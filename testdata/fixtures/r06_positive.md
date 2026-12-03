# Post-Mortem: Incomplete Report

## Root Cause
Rate limit loop without backoff.

## Actions
- Add exponential backoff (Owner: TBD)
