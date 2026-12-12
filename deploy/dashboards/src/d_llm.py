from lib import *


def build():
    p = []
    p.append(text("Why LLM observability is different",
                  "Cost and quality are SLIs too. **Tokens = money** (watch cost per run, not just per call), a stuck agent loops quietly while every call returns 200, "
                  "and a retrieval miss produces a fluent wrong answer with no error. So this board tracks **cost**, **agent control-flow health** (steps, tokens, guardrails) and **retrieval quality** next to the usual latency/errors.", 0, 0, 24, 3))
    p.append(row("Cost and usage (LiteLLM gateway)", 3))
    p.append(stat("Spend (last 1h, USD)", 'sum(increase(litellm_spend_metric_total{model=~"$model"}[1h]))', 0, 4, unit="currencyUSD", decimals=4))
    p.append(stat("Spend (last 24h, USD)", 'sum(increase(litellm_spend_metric_total{model=~"$model"}[24h]))', 4, 4, unit="currencyUSD", decimals=4,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 2}, {"color": "red", "value": 4.5}],
                  desc="Gateway hard budget is $5/day; this turns red as it approaches."))
    p.append(stat("Tokens (1h)", 'sum(increase(litellm_total_tokens_metric_total{model=~"$model"}[1h]))', 8, 4, unit="short"))
    p.append(stat("LLM request rate", 'sum(rate(litellm_proxy_total_requests_metric_total[$__rate_interval]))', 12, 4, unit="reqps", decimals=2))
    p.append(stat("Gateway failure ratio", '(sum(rate(litellm_proxy_failed_requests_metric_total[$__rate_interval])) or vector(0)) / sum(rate(litellm_proxy_total_requests_metric_total[$__rate_interval]))', 16, 4, unit="percentunit", decimals=1,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.02}, {"color": "red", "value": 0.1}]))
    p.append(stat("LLM latency p95", 'histogram_quantile(0.95, sum by (le) (rate(litellm_request_total_latency_metric_bucket{model=~"$model"}[$__rate_interval])))', 20, 4, unit="s", decimals=2,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 5}, {"color": "red", "value": 15}]))
    p.append(timeseries("Spend by model (USD/hour)", 'sum by (model) (increase(litellm_spend_metric_total{model=~"$model"}[1h]))', 0, 8, 8, unit="currencyUSD", stack=True,
                        desc="Mock model is priced like Haiku so the cost story is realistic even with the free provider."))
    p.append(timeseries("Tokens by type (rate)", 'sum by (gen_ai_token_type) (rate(gen_ai_client_token_usage_sum[$__rate_interval]))', 8, 8, 8, stack=True,
                        desc="Input vs output. Output tokens cost ~5x input, and long prompts (RAG, history) inflate input."))
    p.append(timeseries("LLM latency percentiles by model", 'histogram_quantile(0.95, sum by (le, model) (rate(litellm_request_total_latency_metric_bucket{model=~"$model"}[$__rate_interval])))', 16, 8, 8, unit="s"))

    p.append(row("Agent control-flow health (is the agent behaving?)", 16))
    p.append(stat("Agent runs (1h)", 'sum(increase(crevane_agent_runs_total[1h]))', 0, 17))
    p.append(stat("Unhealthy outcome ratio", '(sum(rate(crevane_agent_runs_total{outcome!="ok"}[$__rate_interval])) or vector(0)) / sum(rate(crevane_agent_runs_total[$__rate_interval]))', 4, 17, unit="percentunit", decimals=1,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.05}, {"color": "red", "value": 0.2}],
                  desc="step_limit + token_budget + error + blocked. A rising value means loops, runaway cost or provider trouble."))
    p.append(stat("Steps per run p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_agent_steps_bucket[$__rate_interval])))', 8, 17, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 4}, {"color": "red", "value": 6}],
                  desc="The limit is 6. Approaching it means the agent is struggling."))
    p.append(stat("Tokens per run p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_agent_tokens_per_run_bucket[$__rate_interval])))', 12, 17, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 4000}, {"color": "red", "value": 10000}]))
    p.append(stat("Guardrail triggers (1h)", 'sum(increase(crevane_agent_guardrail_triggers_total[1h])) or vector(0)', 16, 17, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}]))
    p.append(stat("Thumbs-down ratio", 'sum(increase(crevane_agent_feedback_total{rating="down"}[24h])) / sum(increase(crevane_agent_feedback_total[24h]))', 20, 17, unit="percentunit", decimals=0,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.2}, {"color": "red", "value": 0.4}], desc="Direct quality signal from users."))
    p.append(timeseries("Runs by outcome", 'sum by (outcome) (rate(crevane_agent_runs_total[$__rate_interval]))', 0, 21, 8, unit="ops", stack=True))
    p.append(timeseries("Guardrail triggers by kind", 'sum by (kind) (rate(crevane_agent_guardrail_triggers_total[$__rate_interval])) or label_replace(vector(0), "kind", "none", "", "")', 8, 21, 8, unit="ops"))
    p.append(timeseries("Run duration percentiles", [
        target('histogram_quantile(0.5, sum by (le) (rate(crevane_agent_run_duration_seconds_bucket[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(crevane_agent_run_duration_seconds_bucket[$__rate_interval])))', "p95", "B")], 16, 21, 8, unit="s"))
    p.append(timeseries("Tool calls by tool and result", 'sum by (tool, result) (rate(crevane_agent_tool_calls_total[$__rate_interval]))', 0, 29, 8, unit="ops"))
    p.append(timeseries("Tool latency p95", 'histogram_quantile(0.95, sum by (le, tool) (rate(crevane_agent_tool_duration_seconds_bucket[$__rate_interval])))', 8, 29, 8, unit="s"))
    p.append(timeseries("Steps and tokens per run (p50 / p95)", [
        target('histogram_quantile(0.5, sum by (le) (rate(crevane_agent_steps_bucket[$__rate_interval])))', "steps p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(crevane_agent_steps_bucket[$__rate_interval])))', "steps p95", "B")], 16, 29, 8))

    p.append(row("Retrieval quality (RAG) and lead scoring", 37))
    p.append(timeseries("Top retrieval similarity (p50 / p10)", [
        target('histogram_quantile(0.5, sum by (le) (rate(crevane_rag_top_score_bucket[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.1, sum by (le) (rate(crevane_rag_top_score_bucket[$__rate_interval])))', "p10", "B")], 0, 38, 8, minimum=0, maximum=1,
        thresholds=[{"color": "transparent", "value": None}, {"color": "orange", "value": 0.45}],
        desc="Cosine similarity of the best chunk. A falling p10 means questions the knowledge base can't answer: fluent, confident, wrong."))
    p.append(timeseries("Queries with no relevant chunk", 'sum(rate(crevane_rag_no_results_total[$__rate_interval])) or vector(0)', 8, 38, 8, unit="ops"))
    p.append(timeseries("Retrieval latency p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_rag_retrieval_duration_seconds_bucket[$__rate_interval])))', 16, 38, 8, unit="s"))
    p.append(timeseries("Lead scorer results", 'sum by (result) (rate(crevane_scorer_leads_total[$__rate_interval]))', 0, 46, 8, unit="ops", stack=True,
                        desc="scored / invalid_output / retry_exhausted. invalid_output = the model returned something that failed schema validation."))
    p.append(timeseries("Lead-to-score freshness p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_scorer_event_age_seconds_bucket[$__rate_interval])))', 8, 46, 8, unit="s"))
    p.append(timeseries("Score distribution (p50)", 'histogram_quantile(0.5, sum by (le) (rate(crevane_scorer_score_bucket[$__rate_interval])))', 16, 46, 8, minimum=0, maximum=100,
                        desc="A sudden shift means the model or prompt changed behaviour (drift)."))
    p.append(traces_table("Expensive or failed agent runs (Tempo)", '{ name = "agent.run" && (status = error || span.agent.tokens > 3000) }', 0, 54, 24, 8))
    v = [var_query("model", 'label_values(litellm_spend_metric_total, model)', "Model")]
    return dashboard("crevane-llm", "Crevane / LLM, agents & RAG", p, v, ["llm", "ai"], desc="Cost, tokens, agent control-flow health, retrieval quality and lead scoring.")
