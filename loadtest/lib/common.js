// Shared helpers for all k6 scenarios.
import http from "k6/http";
import { check, fail } from "k6";
import { Counter } from "k6/metrics";

export const BASE = __ENV.BASE_URL || "http://localhost:18080";
export const EMAIL = __ENV.EMAIL || "demo@crevane.dev";
export const PASSWORD = __ENV.PASSWORD || "demo-password";

export const businessErrors = new Counter("business_errors"); // wrong answers (e.g. 5xx), distinct from the transport errors k6 counts itself

// k6 runs OUTSIDE the cluster, so tag requests to make them recognisable in logs/traces and exclude them from real-user analysis.
export const params = (token, name) => ({
  headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}`, "X-Load-Test": "k6" },
  tags: { name }, // aggregate by route NAME, never by raw URL (unbounded cardinality in k6 too)
});

export function login() {
  const r = http.post(`${BASE}/api/v1/auth/login`, JSON.stringify({ email: EMAIL, password: PASSWORD }), { headers: { "Content-Type": "application/json" }, tags: { name: "login" } });
  if (!check(r, { "login 200": (x) => x.status === 200 })) fail(`login failed: ${r.status} ${r.body}`);
  return r.json("token");
}

export function ok(res, name, accept = [200]) {
  const good = accept.includes(res.status);
  check(res, { [`${name} ok`]: () => good });
  if (res.status >= 500) businessErrors.add(1);
  return good;
}

export const uuid = () => "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => { const r = (Math.random() * 16) | 0; return (c === "x" ? r : (r & 0x3) | 0x8).toString(16); });
