TITLE="LLM provider latency"
SYMPTOM="Copilot answers feel slow; users start abandoning the chat. Classic CRM pages are fine."
INJECT_DESC="mock-llm adds 4s to every completion (a degraded upstream provider)."
SIGNALS="Copilot dashboard: LLM latency p95 jumps while gateway/pipeline RED stays flat. Trace waterfall: one long 'chat' span under ai-orchestrator, nearly all in the litellm -> mock-llm call. Possible copilot-run-health / copilot-availability burn."
FIND="Open a slow copilot trace in Tempo; the time is in ONE child span, so it is a dependency, not our code. Compare with a CRM trace (fast)."
ROOT_CAUSE="Upstream LLM provider degradation."
MITIGATION="Fail over to a second provider/model alias in LiteLLM, lower max_tokens, enable streaming so users see progress, add timeouts+fallbacks."
RUNBOOK="docs/runbooks/copilot-run-health.md"
inject() { mock_llm '{"latency_ms":4000}'; }
fix()    { mock_llm '{}'; }
