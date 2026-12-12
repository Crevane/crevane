import "server-only";

import { NextResponse } from "next/server";

import { cookieOptions, forwardHeaders, GATEWAY_URL, SESSION_COOKIE } from "@/lib/server";

/** Shared handler for login/signup: exchange credentials with the gateway, store the JWT in an httpOnly cookie,
 *  and return only non-sensitive profile fields to the browser. */
export async function authenticate(req: Request, path: "login" | "signup") {
  let res: Response;
  try {
    res = await fetch(`${GATEWAY_URL}/api/v1/auth/${path}`, {
      method: "POST",
      headers: { ...Object.fromEntries(forwardHeaders(req, undefined)), "content-type": "application/json" },
      body: await req.text(),
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
  } catch {
    return NextResponse.json({ code: "bad_gateway", message: "authentication service unavailable" }, { status: 502 });
  }
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    return NextResponse.json({ code: body.code ?? "error", message: body.message ?? "Request failed" }, { status: res.status });
  }
  const { token, ...profile } = body as { token: string } & Record<string, unknown>;
  const out = NextResponse.json(profile, { status: res.status });
  out.cookies.set(SESSION_COOKIE, token, cookieOptions);
  return out;
}
