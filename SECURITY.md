# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem.

Use GitHub's private reporting instead: **Security tab, then "Report a vulnerability"** on this repository. If that is unavailable, email akshat.sharma.cse.2021@miet.ac.in with the subject `Crevane security`.

Include what you found, how to reproduce it, and the version or commit. You can expect an acknowledgement within a few days. This is a learning project maintained in spare time, so fix times are best effort.

## Scope

In scope: the Go services, the Python agents, the web app and the Kubernetes and Helm manifests in this repository.

Out of scope: the local-only settings that exist on purpose for a laptop cluster, listed below.

## Local-only settings (not for production)

These are intentionally relaxed for the kind cluster and must be changed before any real deployment:

- Postgres password `local-dev-only-change-me` and the seeded demo user `demo@example.com`.
- `CHAOS_ENABLED=true` on `pipeline` and `worker` (fault injection endpoints). Never enable it outside a drill environment.
- `--kubelet-insecure-tls` for metrics-server and `insecure_skip_verify` for the kubelet receiver (kind kubelets have no IP SANs).
- No TLS between services; the HTTP edge is plain HTTP on localhost.

## Handling secrets

No secret is stored in this repository. The Anthropic key is read from your shell environment and written to a Kubernetes Secret on your machine only (`make llm-real`). If you ever see a credential in a commit, report it as above.
