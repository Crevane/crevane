"use client";

import { Bot, Send, Sparkles, ThumbsDown, ThumbsUp, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/primitives";
import { api } from "@/lib/api";
import { streamChat } from "@/lib/chat-stream";
import { withSpan } from "@/lib/telemetry";
import { cn } from "@/lib/utils";

interface Msg { id: number; role: "user" | "assistant"; content: string; status?: string; done?: boolean; rating?: "up" | "down"; meta?: string }

const SUGGESTIONS = ["How is our pipeline looking?", "List deals in negotiation", "What is the discount approval policy?", "What happened recently?"];

/** Strips the <tool_output> wrappers the backend uses to mark untrusted data; the UI shows the content only. */
const clean = (s: string) => s.replace(/<\/?tool_output>/g, "").trim();

export function Copilot({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [msgs, setMsgs] = useState<Msg[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const session = useRef<string>("");
  const abort = useRef<AbortController | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const idRef = useRef(0);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [msgs]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  useEffect(() => () => abort.current?.abort(), []);

  const send = async (text: string) => {
    const message = text.trim();
    if (!message || busy) return;
    setInput("");
    setBusy(true);
    const aid = ++idRef.current + 1;
    const history = msgs.filter((m) => m.done !== false && m.content).map((m) => ({ role: m.role, content: m.content }));
    setMsgs((m) => [...m, { id: aid - 1, role: "user", content: message }, { id: aid, role: "assistant", content: "", status: "Thinking…", done: false }]);
    idRef.current = aid;
    abort.current = new AbortController();
    const patch = (fn: (m: Msg) => Msg) => setMsgs((all) => all.map((m) => (m.id === aid ? fn(m) : m)));

    try {
      // The span parents the streaming fetch, so the whole agent run (LLM calls, tools, SQL) hangs off this UI action in Tempo.
      await withSpan("ai.chat.send", { "ai.message.chars": message.length }, () =>
        streamChat({ message, session_id: session.current, history }, (e) => {
          if (e.type === "status") patch((m) => ({ ...m, status: e.text }));
          else if (e.type === "token") patch((m) => ({ ...m, content: m.content + e.text, status: undefined }));
          else if (e.type === "error") patch((m) => ({ ...m, content: e.message, status: undefined, done: true }));
          else if (e.type === "done") {
            session.current = e.session_id;
            patch((m) => ({ ...m, content: clean(m.content), done: true, meta: `${e.steps} step${e.steps === 1 ? "" : "s"} · ${e.tokens} tokens · trace ${e.trace_id.slice(0, 8)}` }));
          }
        }, abort.current?.signal),
      );
    } catch (err) {
      if ((err as Error).name !== "AbortError") patch((m) => ({ ...m, content: "Connection lost. Please try again.", status: undefined, done: true }));
    } finally {
      patch((m) => ({ ...m, status: undefined, done: true }));
      setBusy(false);
    }
  };

  const rate = (id: number, rating: "up" | "down") => {
    setMsgs((all) => all.map((m) => (m.id === id ? { ...m, rating } : m)));
    void api.feedback(rating, session.current).catch(() => undefined);
  };

  if (!open) return null;
  return (
    <>
      <div className="fixed inset-0 z-40 bg-black/50 md:bg-transparent" onClick={onClose} aria-hidden />
      <aside role="dialog" aria-label="AI Copilot" className="fixed inset-y-0 right-0 z-50 flex w-full max-w-md animate-in flex-col border-l bg-card shadow-2xl">
        <header className="flex items-center justify-between border-b px-4 py-3">
          <div className="flex items-center gap-2"><span className="grid h-7 w-7 place-items-center rounded-md bg-primary text-primary-foreground"><Sparkles size={14} /></span><div><p className="text-sm font-semibold leading-none">Copilot</p><p className="text-xs text-muted-foreground">Answers from your CRM data</p></div></div>
          <Button variant="ghost" size="icon" onClick={onClose} aria-label="Close copilot"><X size={16} /></Button>
        </header>

        <div className="flex-1 space-y-4 overflow-y-auto p-4" aria-live="polite">
          {msgs.length === 0 && (
            <div className="space-y-3 pt-6 text-center">
              <Bot className="mx-auto text-primary" size={32} />
              <p className="font-medium">How can I help?</p>
              <div className="flex flex-wrap justify-center gap-2">
                {SUGGESTIONS.map((s) => <button key={s} onClick={() => send(s)} className="rounded-full border bg-muted/40 px-3 py-1.5 text-xs hover:border-primary hover:text-primary transition-colors">{s}</button>)}
              </div>
            </div>
          )}
          {msgs.map((m) => (
            <div key={m.id} className={cn("flex", m.role === "user" ? "justify-end" : "justify-start")}>
              <div className={cn("max-w-[88%] whitespace-pre-wrap rounded-2xl px-3.5 py-2 text-sm", m.role === "user" ? "bg-primary text-primary-foreground" : "bg-muted")}>
                {m.status && <span className="flex items-center gap-2 text-muted-foreground"><span className="inline-flex gap-0.5"><i className="h-1.5 w-1.5 animate-bounce rounded-full bg-primary [animation-delay:-.2s]" /><i className="h-1.5 w-1.5 animate-bounce rounded-full bg-primary [animation-delay:-.1s]" /><i className="h-1.5 w-1.5 animate-bounce rounded-full bg-primary" /></span>{m.status}</span>}
                {m.content}
                {m.role === "assistant" && m.done && m.content && (
                  <div className="mt-2 flex items-center justify-between gap-3 border-t border-foreground/10 pt-1.5 text-xs text-muted-foreground">
                    <span title="Look this trace id up in Grafana → Tempo">{m.meta}</span>
                    <span className="flex gap-1">
                      <button aria-label="Helpful" aria-pressed={m.rating === "up"} onClick={() => rate(m.id, "up")} className={cn("rounded p-1 hover:bg-background", m.rating === "up" && "text-success")}><ThumbsUp size={13} /></button>
                      <button aria-label="Not helpful" aria-pressed={m.rating === "down"} onClick={() => rate(m.id, "down")} className={cn("rounded p-1 hover:bg-background", m.rating === "down" && "text-danger")}><ThumbsDown size={13} /></button>
                    </span>
                  </div>
                )}
              </div>
            </div>
          ))}
          <div ref={endRef} />
        </div>

        <form className="flex gap-2 border-t p-3" onSubmit={(e) => { e.preventDefault(); void send(input); }}>
          <input value={input} onChange={(e) => setInput(e.target.value)} placeholder="Ask about deals, accounts, playbooks…" maxLength={4000} aria-label="Message"
            className="h-10 flex-1 rounded-md border bg-muted/40 px-3 text-sm focus:border-primary" autoFocus />
          <Button type="submit" size="icon" disabled={busy || !input.trim()} aria-label="Send" className="h-10 w-10"><Send size={16} /></Button>
        </form>
      </aside>
    </>
  );
}
