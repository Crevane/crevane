# Phase 5: Frontend and end-to-end tracing - what to look at

Open the app: `make ingress-up web-forward` then http://localhost:8080 (demo@crevane.dev / demo-password).
Stack: Next.js (standalone) + TypeScript, Tailwind v4, TanStack Query. Dark-first, violet accent, light/dark toggle.

## Architecture (security-relevant)
browser -> ingress-nginx -> **web (BFF)** -> gateway -> services. The JWT lives in an **httpOnly, SameSite=Strict cookie**; the browser JS
never sees it (`document.cookie` is empty of it). The BFF attaches it server-side, strips cookie/authorization from what it forwards, and
never returns upstream `set-cookie`. CSP, X-Frame-Options, nosniff are set on every response. Pages are gated by `src/proxy.ts`.

## One trace from a click to the database
Tempo: `{ resource.service.name = "web-browser" }`. A single trace contains:
`web-browser (click / ai.chat.send)` -> `POST (fetch)` -> `ingress-nginx` -> `web (BFF)` -> `gateway` -> `accounts/pipeline/ai-orchestrator` -> `SELECT` / `litellm` ...
The browser generates the W3C `traceparent`; every hop continues it. Trace context is only injected for same-origin requests.
Browser telemetry goes to same-origin `/otlp` -> collector (no public collector endpoint, size/rate limited at the ingress).

## Browser signals
- Spans: document load, clicks, fetches, `ai.chat.send`, JS errors (`js-error ...`), React render errors.
- Web Vitals as spans (`web-vital LCP|INP|CLS|FCP|TTFB`): TraceQL `{ name =~ "web-vital.*" && span.web_vital.rating = "poor" }`.

## Things you can break and observe
- Open the Copilot, ask "How is the pipeline?" -> copy the `trace xxxxxxxx` shown under the answer into Grafana.
- Pipeline page: change a deal stage on a `won` deal -> the optimistic update rolls back and a 409 toast shows; find the 409 in Tempo.
- Kill the gateway (`kubectl -n crevane scale deploy/gateway --replicas=0`) -> UI shows 502 states; web `/healthz` stays green (liveness != dependency).
- Fault-inject the AI provider (Phase 4 drills) and watch the copilot degrade to a friendly error while the rest of the app is fine.

## Interview material
- Why a BFF + httpOnly cookie instead of localStorage JWT (XSS blast radius, CSRF mitigated by SameSite=Strict + same-origin).
- RUM vs synthetic monitoring; why Web Vitals are tail-latency problems (use p75, per route, per device).
- Context propagation across async/streaming boundaries; why same-origin-only injection matters (privacy, CORS preflights).
- Tail sampling trade-offs: you keep errors/slow traces but a 25% baseline means ~1 in 4 healthy requests is inspectable.
- Clock skew breaks traces: a VM clock drifting while the Mac sleeps produced a 47-minute "span" -> use NTP, alert on `node_timex_offset_seconds`.
