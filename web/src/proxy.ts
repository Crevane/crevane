import { NextResponse, type NextRequest } from "next/server";

// Gate page routes: unauthenticated users go to /login; signed-in users skip /login.
export function proxy(req: NextRequest) {
  const signedIn = req.cookies.has("crevane_session");
  const { pathname } = req.nextUrl;
  const isAuthPage = pathname === "/login" || pathname === "/signup";
  if (!signedIn && !isAuthPage) return NextResponse.redirect(new URL("/login", req.url));
  if (signedIn && isAuthPage) return NextResponse.redirect(new URL("/", req.url));
  return NextResponse.next();
}

export const config = { matcher: ["/((?!api|_next/static|_next/image|favicon.ico|healthz).*)"] };
