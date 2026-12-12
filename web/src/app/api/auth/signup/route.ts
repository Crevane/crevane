import { authenticate } from "@/lib/auth-route";

export const POST = (req: Request) => authenticate(req, "signup");
