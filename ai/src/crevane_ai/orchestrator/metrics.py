"""Business and quality metrics for the agent (in addition to the GenAI client metrics the OpenAI instrumentation emits)."""
from opentelemetry import metrics

m = metrics.get_meter("crevane.agent")

runs = m.create_counter("crevane.agent.runs", description="Agent runs by outcome (ok|step_limit|token_budget|error|blocked)")
steps = m.create_histogram("crevane.agent.steps", description="LLM/tool iterations per run", explicit_bucket_boundaries_advisory=[1, 2, 3, 4, 5, 6, 8, 10])
run_duration = m.create_histogram("crevane.agent.run_duration", unit="s", description="End-to-end agent run time",
                                  explicit_bucket_boundaries_advisory=[0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60])
tokens = m.create_histogram("crevane.agent.tokens_per_run", description="Total tokens consumed per run",
                            explicit_bucket_boundaries_advisory=[100, 500, 1000, 2000, 4000, 8000, 16000, 32000])
tool_calls = m.create_counter("crevane.agent.tool_calls", description="Tool invocations by tool and result (ok|error|denied)")
tool_duration = m.create_histogram("crevane.agent.tool_duration", unit="s", description="Tool execution time by tool",
                                   explicit_bucket_boundaries_advisory=[0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5])
guardrail = m.create_counter("crevane.agent.guardrail_triggers", description="Guardrail activations by kind")
feedback = m.create_counter("crevane.agent.feedback", description="User feedback on answers (up|down)")

# GenAI semantic-convention client metrics (names/units per OTel gen-ai semconv) so app-side and gateway-side views line up.
genai_tokens = m.create_histogram("gen_ai.client.token.usage", unit="{token}", description="Input/output tokens per LLM call",
                                  explicit_bucket_boundaries_advisory=[1, 4, 16, 64, 256, 1024, 4096, 16384])
genai_duration = m.create_histogram("gen_ai.client.operation.duration", unit="s", description="LLM call duration",
                                    explicit_bucket_boundaries_advisory=[0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96])
