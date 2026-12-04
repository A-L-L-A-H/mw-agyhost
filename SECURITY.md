# Security Policy

Report vulnerabilities privately to the repository owner. Do not include exploit steps in public issues.

## Supported versions

Only the latest release line receives security fixes.

## Threat model highlights

- Prompt-injected model output is untrusted.
- Local IPC must validate peer SID and bearer token.
- Discovery must verify process owner and Authenticode before trust.
- Mutations require tiered confirmation and hash-chained audit records.
