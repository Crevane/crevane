import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";

import { proxy } from "@/proxy";

const req = (path: string, signedIn: boolean) =>
  new NextRequest(`http://localhost${path}`, { headers: signedIn ? { cookie: "crevane_session=x" } : {} });

describe("auth gate", () => {
  it("redirects anonymous users to /login", () => {
    const res = proxy(req("/pipeline", false));
    expect(res.status).toBe(307);
    expect(res.headers.get("location")).toBe("http://localhost/login");
  });
  it("lets anonymous users reach /login", () => expect(proxy(req("/login", false)).headers.get("location")).toBeNull());
  it("sends signed-in users away from /login", () => expect(proxy(req("/login", true)).headers.get("location")).toBe("http://localhost/"));
  it("lets signed-in users through", () => expect(proxy(req("/accounts", true)).headers.get("location")).toBeNull());
});
