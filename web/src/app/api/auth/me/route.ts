import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { SESSION_COOKIE } from "@/lib/server";

// Decodes (does not verify) the JWT payload to show the profile in the UI. Authorisation is always enforced by the backend.
export async function GET() {
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ code: "unauthorized" }, { status: 401 });
  try {
    const payload = JSON.parse(Buffer.from(token.split(".")[1] ?? "", "base64url").toString("utf8"));
    if (payload.exp * 1000 < Date.now()) return NextResponse.json({ code: "unauthorized" }, { status: 401 });
    return NextResponse.json({ user_id: payload.sub, tenant_id: payload.tid, role: payload.role });
  } catch {
    return NextResponse.json({ code: "unauthorized" }, { status: 401 });
  }
}
