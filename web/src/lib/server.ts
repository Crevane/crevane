import "server-only";

/** Server-side config. The gateway is only reachable in-cluster; the browser only ever talks to this app. */
export const GATEWAY_URL = process.env.GATEWAY_URL ?? "http://gateway.crevane";
export const SESSION_COOKIE = "crevane_session";
export const SESSION_MAX_AGE = 60 * 60; // matches the gateway's token TTL

export const cookieOptions = {
  httpOnly: true,
  sameSite: "strict" as const,
  secure: process.env.COOKIE_SECURE === "true", // true behind TLS (AWS); false for plain-http local ingress
  path: "/",
  maxAge: SESSION_MAX_AGE,
};

// Headers that must never be forwarded in either direction.
const HOP_BY_HOP = new Set(["connection", "keep-alive", "transfer-encoding", "te", "upgrade", "proxy-authorization", "proxy-authenticate", "host", "content-length", "cookie", "set-cookie", "authorization"]);

export function forwardHeaders(req: Request, token: string | undefined): Headers {
  const h = new Headers();
  req.headers.forEach((v, k) => {
    if (!HOP_BY_HOP.has(k.toLowerCase())) h.set(k, v);
  });
  if (token) h.set("authorization", `Bearer ${token}`);
  return h; // traceparent from the browser is forwarded unchanged => one trace from the page to the database
}

export function filterResponseHeaders(src: Headers): Headers {
  const h = new Headers();
  src.forEach((v, k) => {
    if (!HOP_BY_HOP.has(k.toLowerCase()) && k.toLowerCase() !== "content-encoding") h.set(k, v);
  });
  return h;
}
