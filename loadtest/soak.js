// Soak: modest load for a long time. Question: "does anything leak?" (memory, goroutines, connections, disk, cardinality). Run 30m+; watch the
// USE dashboards for slopes, not values. A flat line is a pass; a slow upward ramp is a leak that a 5-minute test can never see.
import { login } from "./lib/common.js";
import { crmRequest } from "./lib/mix.js";

export const options = {
  scenarios: { soak: { executor: "constant-arrival-rate", rate: Number(__ENV.RPS || 25), timeUnit: "1s", duration: __ENV.DURATION || "30m", preAllocatedVUs: 20, maxVUs: 80 } },
  thresholds: { http_req_failed: ["rate<0.005"], http_req_duration: ["p(95)<500"] },
};
export const setup = () => ({ token: login() });
export default (d) => { crmRequest(d.token); };
