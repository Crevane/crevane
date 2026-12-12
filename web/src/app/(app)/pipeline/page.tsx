"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { GripVertical, Plus } from "lucide-react";
import { useState } from "react";

import { STAGE_META } from "@/components/stage";
import { Badge, Button, Card, EmptyState, ErrorState, Input, Skeleton } from "@/components/ui/primitives";
import { api, ApiError, STAGES, type Deal, type StageT } from "@/lib/api";
import { cn, money, timeAgo } from "@/lib/utils";

export default function PipelinePage() {
  const qc = useQueryClient();
  const deals = useQuery({ queryKey: ["deals"], queryFn: () => api.deals({ limit: 100 }) });
  const accounts = useQuery({ queryKey: ["accounts-all"], queryFn: () => api.accounts({ limit: 100 }) });
  const [dragging, setDragging] = useState<string | null>(null);
  const [over, setOver] = useState<StageT | null>(null);
  const [toast, setToast] = useState("");
  const [adding, setAdding] = useState(false);

  const move = useMutation({
    mutationFn: ({ id, stage }: { id: string; stage: StageT }) => api.moveDeal(id, stage),
    // Optimistic update: the card moves immediately and rolls back if the server rejects it.
    onMutate: async ({ id, stage }) => {
      await qc.cancelQueries({ queryKey: ["deals"] });
      const prev = qc.getQueryData<{ items: Deal[] }>(["deals"]);
      qc.setQueryData<{ items: Deal[] }>(["deals"], (d) => d && { ...d, items: d.items.map((x) => (x.id === id ? { ...x, stage } : x)) });
      return { prev };
    },
    onError: (e, _v, ctx) => {
      if (ctx?.prev) qc.setQueryData(["deals"], ctx.prev);
      setToast(e instanceof ApiError ? e.message : "Could not move the deal");
      setTimeout(() => setToast(""), 4000);
    },
    onSettled: () => { void qc.invalidateQueries({ queryKey: ["deals"] }); void qc.invalidateQueries({ queryKey: ["pipeline-summary"] }); },
  });

  const [form, setForm] = useState({ account_id: "", name: "", amount: "" });
  const create = useMutation({
    mutationFn: () => api.createDeal({ account_id: form.account_id, name: form.name, amount_cents: Math.round(Number(form.amount) * 100) }),
    onSuccess: () => { setAdding(false); setForm({ account_id: "", name: "", amount: "" }); void qc.invalidateQueries({ queryKey: ["deals"] }); void qc.invalidateQueries({ queryKey: ["pipeline-summary"] }); },
  });

  const byStage = (s: StageT) => (deals.data?.items ?? []).filter((d) => d.stage === s);
  const nameOf = (id: string) => accounts.data?.items.find((a) => a.id === id)?.name ?? "";

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div><h1 className="text-2xl font-semibold tracking-tight">Pipeline</h1><p className="text-sm text-muted-foreground">Drag deals between stages</p></div>
        <Button onClick={() => setAdding((a) => !a)}><Plus size={16} /> New deal</Button>
      </div>
      {adding && (
        <Card className="animate-in p-4">
          <form className="grid gap-3 sm:grid-cols-4" onSubmit={(e) => { e.preventDefault(); create.mutate(); }}>
            <select required value={form.account_id} onChange={(e) => setForm({ ...form, account_id: e.target.value })} aria-label="Account" className="h-9 rounded-md border bg-muted/40 px-2 text-sm">
              <option value="">Account…</option>{accounts.data?.items.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
            </select>
            <Input required placeholder="Deal name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} aria-label="Deal name" />
            <Input required type="number" min="0" step="0.01" placeholder="Amount (USD)" value={form.amount} onChange={(e) => setForm({ ...form, amount: e.target.value })} aria-label="Amount" />
            <Button type="submit" disabled={create.isPending}>{create.isPending ? "Creating…" : "Create"}</Button>
            {create.isError && <div className="sm:col-span-4"><ErrorState message={create.error instanceof ApiError ? create.error.message : "Failed to create"} /></div>}
          </form>
        </Card>
      )}
      {toast && <div role="alert" className="animate-in rounded-md border border-danger/30 bg-danger/10 px-4 py-2 text-sm text-danger">{toast}</div>}
      {deals.isError ? <ErrorState message="Could not load deals." onRetry={() => deals.refetch()} /> : (
        <div className="flex gap-4 overflow-x-auto pb-4">
          {STAGES.map((stage) => {
            const list = byStage(stage);
            const total = list.reduce((a, d) => a + d.amount_cents, 0);
            const meta = STAGE_META[stage];
            return (
              <section key={stage} aria-label={meta.label}
                onDragOver={(e) => { e.preventDefault(); setOver(stage); }} onDragLeave={() => setOver(null)}
                onDrop={() => { if (dragging) move.mutate({ id: dragging, stage }); setDragging(null); setOver(null); }}
                className={cn("flex w-72 shrink-0 flex-col rounded-lg border bg-card/40 transition-colors", over === stage && "border-primary bg-accent/40")}>
                <header className="flex items-center justify-between border-b p-3">
                  <span className="flex items-center gap-2 text-sm font-medium"><i className="h-2 w-2 rounded-full" style={{ background: meta.color }} />{meta.label}<Badge>{list.length}</Badge></span>
                  <span className="text-xs text-muted-foreground">{money(total, "USD", true)}</span>
                </header>
                <div className="flex max-h-[62vh] flex-1 flex-col gap-2 overflow-y-auto p-2">
                  {deals.isLoading ? [0, 1].map((i) => <Skeleton key={i} className="h-20" />)
                    : list.length === 0 ? <EmptyState title="No deals" />
                    : list.map((d) => (
                      <div key={d.id} draggable onDragStart={() => setDragging(d.id)} onDragEnd={() => setDragging(null)}
                        className={cn("group cursor-grab rounded-md border bg-card p-3 text-sm shadow-sm transition-all hover:border-primary/60 active:cursor-grabbing", dragging === d.id && "opacity-40")}>
                        <div className="flex items-start justify-between gap-2"><p className="font-medium leading-snug">{d.name}</p><GripVertical size={14} className="shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100" /></div>
                        <p className="mt-0.5 truncate text-xs text-muted-foreground">{nameOf(d.account_id)}</p>
                        <div className="mt-2 flex items-center justify-between"><span className="font-semibold">{money(d.amount_cents, d.currency, true)}</span><span className="text-xs text-muted-foreground">{timeAgo(d.updated_at)}</span></div>
                        {/* Keyboard-accessible alternative to drag and drop */}
                        <select aria-label={`Move ${d.name}`} value={d.stage} onChange={(e) => move.mutate({ id: d.id, stage: e.target.value as StageT })} className="mt-2 h-7 w-full rounded border bg-muted/40 px-1 text-xs">
                          {STAGES.map((s) => <option key={s} value={s}>{STAGE_META[s].label}</option>)}
                        </select>
                      </div>))}
                </div>
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}
