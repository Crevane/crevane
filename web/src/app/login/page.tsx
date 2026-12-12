"use client";

import { Sparkles } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Button, Card, ErrorState, Input } from "@/components/ui/primitives";
import { api, ApiError } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [f, setF] = useState({ company: "", name: "", email: "demo@crevane.dev", password: "" });
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF((s) => ({ ...s, [k]: e.target.value }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      if (mode === "login") await api.login(f.email, f.password);
      else await api.signup(f);
      router.replace("/");
      router.refresh();
    } catch (e) {
      setErr(e instanceof ApiError ? (e.status === 429 ? "Too many attempts. Wait a minute and retry." : e.message) : "Something went wrong");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="relative grid min-h-screen place-items-center overflow-hidden p-4">
      <div className="pointer-events-none absolute -top-40 left-1/2 h-[500px] w-[800px] -translate-x-1/2 rounded-full bg-primary/20 blur-[120px]" aria-hidden />
      <Card className="animate-in relative w-full max-w-sm p-7">
        <div className="mb-6 flex flex-col items-center gap-2 text-center">
          <span className="grid h-11 w-11 place-items-center rounded-xl bg-primary text-primary-foreground glow"><Sparkles size={20} /></span>
          <h1 className="text-xl font-semibold tracking-tight">{mode === "login" ? "Welcome back" : "Create your workspace"}</h1>
          <p className="text-sm text-muted-foreground">{mode === "login" ? "Sign in to Crevane CRM" : "Start selling smarter with AI"}</p>
        </div>
        <form onSubmit={submit} className="space-y-3">
          {mode === "signup" && (<><Input placeholder="Company" value={f.company} onChange={set("company")} required aria-label="Company" /><Input placeholder="Your name" value={f.name} onChange={set("name")} required aria-label="Your name" /></>)}
          <Input type="email" placeholder="Email" value={f.email} onChange={set("email")} required autoComplete="email" aria-label="Email" />
          <Input type="password" placeholder="Password" value={f.password} onChange={set("password")} required minLength={mode === "signup" ? 8 : 1} autoComplete={mode === "login" ? "current-password" : "new-password"} aria-label="Password" />
          {err && <ErrorState message={err} />}
          <Button type="submit" size="lg" className="w-full" disabled={busy}>{busy ? "Please wait…" : mode === "login" ? "Sign in" : "Create account"}</Button>
        </form>
        <button className="mt-4 w-full text-center text-sm text-muted-foreground hover:text-foreground" onClick={() => { setMode(mode === "login" ? "signup" : "login"); setErr(""); }}>
          {mode === "login" ? "New here? Create a workspace" : "Already have an account? Sign in"}
        </button>
        {mode === "login" && <p className="mt-3 text-center text-xs text-muted-foreground">Demo: demo@crevane.dev / demo-password</p>}
      </Card>
    </div>
  );
}
