// A realistic CRM traffic mix: mostly reads, some writes. Weighted so the read:write ratio looks like a real tenant, not a benchmark.
import http from "k6/http";
import { ok, params, uuid } from "./common.js";

export function crmRequest(token, accept = [200]) {
  const p = Math.random();
  if (p < 0.35) return ok(http.get(`${__ENV.BASE_URL || "http://localhost:18080"}/api/v1/pipeline/summary`, params(token, "GET /pipeline/summary")), "summary", accept);
  if (p < 0.65) return ok(http.get(`${__ENV.BASE_URL || "http://localhost:18080"}/api/v1/accounts?limit=10`, params(token, "GET /accounts")), "accounts", accept);
  if (p < 0.85) return ok(http.get(`${__ENV.BASE_URL || "http://localhost:18080"}/api/v1/deals?limit=10`, params(token, "GET /deals")), "deals", accept);
  if (p < 0.95) return ok(http.get(`${__ENV.BASE_URL || "http://localhost:18080"}/api/v1/products?limit=10`, params(token, "GET /products")), "products", accept);
  // write path: exercises Postgres + outbox + Kafka + worker
  const body = JSON.stringify({ name: `k6-${uuid().slice(0, 8)}`, industry: "saas", size: 50 });
  return ok(http.post(`${__ENV.BASE_URL || "http://localhost:18080"}/api/v1/accounts`, body, params(token, "POST /accounts")), "create account", [200, 201]);
}
