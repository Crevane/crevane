# Phase 4: AI layer (agents, RAG, LiteLLM gateway) - what to look at

Flow (chat): browser -> gateway -> ai-orchestrator (LangGraph agent) -> LiteLLM -> {mock-llm | Claude via `real-*` aliases}
                                              \-> tools -> gateway -> CRM services (with the USER'S JWT)   \-> RAG -> pgvector
Flow (async): lead.created (Kafka) -> ai-scorer -> LiteLLM -> PUT /leads/{id}/score -> lead.scored event -> worker timeline

## Why LiteLLM (vendor neutrality)
Services only know the aliases `fast` / `smart`. `deploy/ai/litellm-config.yaml` maps them to a provider. Switching to Claude, OpenAI,
Bedrock or a local model is a config change, not a code change. It also gives you retries, cooldown (circuit breaking), fallbacks,
budgets, spend tracking and one place to observe every LLM call.
    make llm-real      # needs ANTHROPIC_API_KEY exported in your shell (stored only as a K8s Secret); uses claude-haiku-4-5
    make llm-mock      # back to the free deterministic model (default)

## One trace for a chat question (Tempo: `{ name = "agent.run" }`)
gateway -> ai-orchestrator `POST /ai/chat` -> `agent.run` -> `chat fast` (CLIENT span, tokens) -> litellm `Received Proxy Server Request`
-> `litellm_request` (model, tokens) ... -> `tool pipeline_summary` -> gateway -> pipeline -> SELECT -> `chat fast` again.
TraceQL: `{ span.agent.outcome != "ok" }` stuck/blocked runs; `{ span.gen_ai.usage.output_tokens > 500 }` expensive calls; `{ span.rag.top_score < 0.5 }` poor retrieval.

## Metrics
| Question | PromQL |
|---|---|
| Agent outcomes | `sum by (outcome) (rate(crevane_agent_runs_total[5m]))` |
| Guardrails firing | `sum by (kind) (crevane_agent_guardrail_triggers_total)` |
| Steps / tokens per run (loops, cost creep) | `histogram_quantile(0.95, sum by (le) (rate(crevane_agent_steps_bucket[5m])))`, `..._tokens_per_run_bucket` |
| Tool health | `sum by (tool,result) (rate(crevane_agent_tool_calls_total[5m]))`, `crevane_agent_tool_duration_seconds` |
| LLM spend (USD) by model | `sum by (model) (increase(litellm_spend_metric_total[1h]))` |
| Tokens by type | `sum by (gen_ai_token_type) (rate(gen_ai_client_token_usage_sum[5m]))` |
| LLM latency / errors at the gateway | `litellm_request_total_latency_metric_bucket`, `litellm_deployment_failure_responses_total` |
| Retrieval quality | `histogram_quantile(0.5, sum by (le) (rate(crevane_rag_top_score_bucket[1h])))`, `crevane_rag_no_results_total` |
| Scorer health / freshness | `crevane_scorer_leads_total{result}`, `crevane_scorer_event_age_seconds`, Kafka lag for group `ai-scorer` |

## Drills (mock provider faults; no cost)
    scripts/pf.sh crevane mock-llm 18090:80
    curl -XPOST localhost:18090/admin/faults -H 'Content-Type: application/json' -d '{"runaway_tools":true}'    # agent loop -> step_limit guardrail (6 steps, ~3k tokens)
    curl -XPOST localhost:18090/admin/faults -H 'Content-Type: application/json' -d '{"error_rate":1,"error_code":503}'  # provider outage -> clean 502 after retries
    curl -XPOST localhost:18090/admin/faults -H 'Content-Type: application/json' -d '{"latency_ms":2000}'         # slow provider -> user latency
    curl -XPOST localhost:18090/admin/faults -H 'Content-Type: application/json' -d '{}'                          # reset

## Design choices to be able to explain
- Agent = bounded state machine, not a free-running loop: max steps, token budget, input cap, all counted as metrics (alert on them).
- Prompt-injection posture: tool output is wrapped as untrusted data; tools run with the CALLER's JWT, so the model can never exceed the user's access.
- LLM output is untrusted: the scorer validates against a schema; invalid output is dead-lettered, never trusted or written.
- GenAI semantic conventions (`gen_ai.*`) for spans and metrics; business metrics (`crevane_agent_*`) for what matters to the product.
- Cost control is layered: model alias choice, max_tokens, per-run token budget, gateway budget (`max_budget`), mock model for tests/load.
- RAG: small local embedding model (bge-small, 384-d) + pgvector HNSW cosine; retrieval has its own span/metrics and a relevance threshold.
- Separate Postgres for AI/vector/LiteLLM data (different extensions, blast radius).
