# Architecture

Diagrams for Crevane CRM. They are generated from code in [`src/`](src), so they stay reviewable in a pull request and can be updated with the system.

| Diagram | What it answers |
|---|---|
| [hld-application](hld-application.svg) ([png](hld-application.png)) | What runs, who calls whom, where state lives. Edges match the allowed network paths in `deploy/policies/crevane-netpol.yaml`. |
| [hld-observability](hld-observability.svg) ([png](hld-observability.png)) | Where each signal is produced, how it is collected, stored, queried and alerted on. |
| [wf-application](wf-application.svg) ([png](wf-application.png)) | Five scenarios step by step: sign in and cache, create a deal with async fan-out, the AI copilot loop, lead scoring, and the failure paths. |
| [wf-observability](wf-observability.svg) ([png](wf-observability.png)) | One request becoming three signals, SLO burn-rate alerting, the metric to trace to log investigation, and monitoring of the collectors. |

## Reading the diagrams

- Line colour is the signal type everywhere: **purple** traces, **amber** metrics, **teal** logs, **slate** OTLP, **red** alerts and failures, **orange dashed** Kafka events.
- Sequence panels read top to bottom. Numbered solid arrows are calls, dashed grey arrows are responses, tinted boxes group a transaction, a loop or a failure mode.

## Rebuild

```sh
src/render.sh        # Python -> SVG, then headless Chrome -> PNG (needs Google Chrome)
```

Only the SVG and PNG are needed to read the diagrams. Edit `src/hld_*.py` or `src/wf_*.py` and re-run to change them. Icons are in [`icons/`](icons), see [`icons/README.md`](icons/README.md) for sources and licenses.

## Known simplifications

- Redpanda has no logo in the open icon sets, so a generic radio glyph stands in for it.
- The data stores are drawn once per role. In the cluster, PostgreSQL is one server hosting one database per service.
- Retention and sizes shown are the local-lab values (24h). The AWS phase changes the stores, not the data flow.
