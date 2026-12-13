TITLE="LLM provider outage"
SYMPTOM="Copilot returns errors / degraded canned answers; CRM keeps working."
INJECT_DESC="mock-llm returns HTTP 503 for 100% of completions."
SIGNALS="litellm failed-request counter and copilot error outcomes rise; copilot-availability SLO burns; gateway availability does NOT (blast radius contained). Logs: provider 503 with trace_id."
FIND="Copilot dashboard error panel, then Loki: {service_name=\"litellm\"} |= \"503\". Check whether the agent degrades gracefully (outcome label)."
ROOT_CAUSE="Upstream provider returning 503."
MITIGATION="LiteLLM fallbacks to a secondary model; circuit-break; show a clear degraded-mode message; page the vendor/status page."
RUNBOOK="docs/runbooks/copilot-availability.md"
inject() { mock_llm '{"error_rate":1.0,"error_code":503}'; }
fix()    { mock_llm '{}'; }
