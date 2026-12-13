// Spike: a sudden 5x jump. Question: "how does the system behave when traffic outruns the autoscaler?"
// The target (130 rps) deliberately exceeds the gateway's per-tenant rate limit, so HTTP 429 is EXPECTED and counted as correct behaviour:
// load shedding that protects the backends is a feature, 5xx is the failure.
import { login } from "./lib/common.js";
import { crmRequest } from "./lib/mix.js";

export const options = {
  scenarios: {
    spike: {
      executor: "ramping-arrival-rate", startRate: 20, timeUnit: "1s", preAllocatedVUs: 60, maxVUs: 250,
      stages: [{ target: 20, duration: "1m" }, { target: 130, duration: "10s" }, { target: 130, duration: "2m" }, { target: 20, duration: "10s" }, { target: 20, duration: "2m" }],
    },
  },
  thresholds: { business_errors: ["count<20"] }, // 5xx only; 429 is shed load, not an error
};
export const setup = () => ({ token: login() });
export default (d) => { crmRequest(d.token, [200, 201, 429]); };
