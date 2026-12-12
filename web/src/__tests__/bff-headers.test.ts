import { describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));

import { filterResponseHeaders, forwardHeaders } from "@/lib/server";

describe("BFF header handling", () => {
  it("never forwards the browser's cookie or authorization; attaches the server-side bearer token", () => {
    const req = new Request("http://x", { headers: { cookie: "crevane_session=SECRET", authorization: "Bearer attacker", traceparent: "00-aaaa-bbbb-01", "content-type": "application/json" } });
    const h = forwardHeaders(req, "real-token");
    expect(h.get("cookie")).toBeNull();
    expect(h.get("authorization")).toBe("Bearer real-token");
    expect(h.get("traceparent")).toBe("00-aaaa-bbbb-01"); // browser trace continues into the backend
    expect(h.get("content-type")).toBe("application/json");
  });
  it("does not leak upstream set-cookie or hop-by-hop headers to the browser", () => {
    const out = filterResponseHeaders(new Headers({ "set-cookie": "x=1", connection: "keep-alive", "content-encoding": "gzip", "content-type": "text/event-stream" }));
    expect([...out.keys()]).toEqual(["content-type"]);
  });
});
