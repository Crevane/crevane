import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { filterResponseHeaders, forwardHeaders, GATEWAY_URL, SESSION_COOKIE } from "@/lib/server";

// Authenticated pass-through to the gateway. The JWT lives in an httpOnly cookie and is attached here, server-side.
// Streaming (SSE) responses are passed through untouched.
export const dynamic = "force-dynamic";

async function proxy(req: Request, ctx: { params: Promise<{ path: string[] }> }) {
  const { path } = await ctx.params;
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ code: "unauthorized", message: "not signed in" }, { status: 401 });

  const url = new URL(req.url);
  const upstream = `${GATEWAY_URL}/api/v1/${path.map(encodeURIComponent).join("/")}${url.search}`;
  const hasBody = !["GET", "HEAD"].includes(req.method);
  let res: Response;
  try {
    res = await fetch(upstream, {
      method: req.method,
      headers: forwardHeaders(req, token),
      body: hasBody ? await req.arrayBuffer() : undefined,
      cache: "no-store",
      signal: AbortSignal.timeout(60_000),
    });
  } catch {
    return NextResponse.json({ code: "bad_gateway", message: "backend unavailable" }, { status: 502 });
  }
  if (res.status === 401) {
    // Token expired/revoked: clear the cookie so the client redirects to /login.
    const out = new NextResponse(res.body, { status: 401, headers: filterResponseHeaders(res.headers) });
    out.cookies.delete(SESSION_COOKIE);
    return out;
  }
  return new NextResponse(res.body, { status: res.status, headers: filterResponseHeaders(res.headers) });
}

export { proxy as GET, proxy as POST, proxy as PUT, proxy as DELETE, proxy as PATCH };
