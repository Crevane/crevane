// Load: ramp to a steady plateau and hold. Question answered: "does the system meet its SLOs at expected peak traffic, and does the HPA scale?"
// OPEN model (arrival rate): requests keep arriving at the target rate even if responses slow down, exactly like real users.
import { login } from "./lib/common.js";
import { crmRequest } from "./lib/mix.js";

const PEAK = Number(__ENV.PEAK_RPS || 80); // stays under the gateway's 6000/min (=100 rps) per-tenant limit

export const options = {
  scenarios: {
    load: {
      executor: "ramping-arrival-rate", startRate: 5, timeUnit: "1s", preAllocatedVUs: 40, maxVUs: 200,
      stages: [{ target: 20, duration: "1m" }, { target: PEAK, duration: "2m" }, { target: PEAK, duration: "5m" }, { target: 0, duration: "1m" }],
    },
  },
  // Thresholds mirror the SLOs in deploy/slo/20-slos.yaml so a load test failure means "this release would burn error budget".
  thresholds: { http_req_failed: ["rate<0.005"], "http_req_duration{name:GET /accounts}": ["p(95)<300"], "http_req_duration": ["p(99)<1000"] },
};
export const setup = () => ({ token: login() });
export default (d) => { crmRequest(d.token); };
