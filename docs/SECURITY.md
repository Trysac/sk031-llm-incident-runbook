# Security

- **No network or execution**: The library and scripts never open network sockets, call external LLM APIs, or execute analyzed transcripts.
- **Bounded input**: Every parser enforces `MaxInputBytes` (10 MiB) and returns a typed `INPUT_TOO_LARGE` error when exceeded.
- **Sanitized errors**: Error messages are capped at 200 characters and never echo full transcript payloads.
