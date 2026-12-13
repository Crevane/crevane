// AI path: the agent is slow, expensive and non-deterministic, so it gets its OWN test with its own (looser) thresholds and a low rate.
// Runs against the MOCK model (LLM_MODEL=fast) so it costs $0: this tests our orchestration, queueing and guardrails, not Anthropic.
import http from "k6/http";
import { check } from "k6";
import { Trend } from "k6/metrics";
import { BASE, login, params } from "./lib/common.js";

const tokens = new Trend("answer_tokens");
const QUESTIONS = ["How many accounts do we have?", "Summarise my pipeline", "Which deals are at risk?", "What does the playbook say about renewals?", "Show recent activity"];

export const options = {
  scenarios: { ai: { executor: "constant-arrival-rate", rate: Number(__ENV.RPS || 3), timeUnit: "1s", duration: __ENV.DURATION || "4m", preAllocatedVUs: 20, maxVUs: 60 } },
  thresholds: { http_req_failed: ["rate<0.02"], "http_req_duration{name:POST /ai/chat}": ["p(95)<5000"] },
};
export const setup = () => ({ token: login() });
export default (d) => {
  const q = QUESTIONS[Math.floor(Math.random() * QUESTIONS.length)];
  const r = http.post(`${BASE}/api/v1/ai/chat`, JSON.stringify({ message: q }), { ...params(d.token, "POST /ai/chat"), timeout: "30s" });
  check(r, { "chat 200": (x) => x.status === 200, "outcome ok": (x) => x.status === 200 && x.json("outcome") === "ok" });
  if (r.status === 200) tokens.add(r.json("tokens"));
};
