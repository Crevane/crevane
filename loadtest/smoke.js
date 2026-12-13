// Smoke: 1 VU, 30s. Proves the scenario scripts and auth work BEFORE spending cluster resources on real load.
import http from "k6/http";
import { sleep } from "k6";
import { BASE, login, ok, params } from "./lib/common.js";

export const options = {
  vus: 1, duration: "30s",
  thresholds: { http_req_failed: ["rate<0.01"], http_req_duration: ["p(95)<800"] },
};

export function setup() { return { token: login() }; }

export default function (d) {
  ok(http.get(`${BASE}/api/v1/pipeline/summary`, params(d.token, "GET /pipeline/summary")), "summary");
  ok(http.get(`${BASE}/api/v1/accounts?limit=10`, params(d.token, "GET /accounts")), "accounts");
  ok(http.get(`${BASE}/api/v1/deals?limit=10`, params(d.token, "GET /deals")), "deals");
  sleep(0.5);
}
