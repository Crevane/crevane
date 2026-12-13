TITLE="Agent loop / token runaway"
SYMPTOM="LLM spend and latency climb with no change in user traffic; some chats hit the step limit."
INJECT_DESC="mock model always asks for another tool call, so the agent loops until the guardrail stops it."
SIGNALS="Tokens-per-run and steps-per-run histograms shift right; cost panel climbs; guardrail 'max steps' outcomes appear; tail sampler keeps these traces (high token count). Traces show a deep repeating tool/LLM pattern."
FIND="Copilot dashboard: tokens/run and steps/run. Open a kept trace: the same tool is called repeatedly."
ROOT_CAUSE="Model never produces a final answer (prompt/tool regression); only the step/budget guardrails prevent unbounded cost."
MITIGATION="Hard step + token + wall-clock budgets (already present), per-tenant budget in LiteLLM, kill-switch to a cheaper model, roll back the prompt."
RUNBOOK="docs/runbooks/copilot-run-health.md"
inject() { mock_llm '{"runaway_tools":true}'; }
fix()    { mock_llm '{}'; }
