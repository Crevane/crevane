"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Sparkles } from "lucide-react";
import { useState } from "react";

import { Avatar, Badge, Button, Card, EmptyState, ErrorState, Input, Skeleton } from "@/components/ui/primitives";
import { api, ApiError } from "@/lib/api";
import { cn, timeAgo } from "@/lib/utils";

const statusTone = { new: "neutral", qualified: "success", disqualified: "danger", converted: "primary" } as const;

function Score({ value }: { value: number | null }) {
  if (value === null) return <span className="flex items-center gap-1 text-xs text-muted-foreground"><Sparkles size={12} className="animate-pulse text-primary" />Scoring…</span>;
  const tone = value >= 75 ? "bg-success" : value >= 50 ? "bg-warning" : "bg-danger";
  return (
    <div className="flex items-center gap-2" title={`AI score ${value}/100`}>
      <div className="h-1.5 w-16 overflow-hidden rounded-full bg-muted" role="meter" aria-valuenow={value} aria-valuemin={0} aria-valuemax={100} aria-label="AI lead score"><div className={cn("h-full rounded-full", tone)} style={{ width: `${value}%` }} /></div>
      <span className="w-7 text-xs tabular-nums">{value}</span>
    </div>
  );
}

export default function LeadsPage() {
  const qc = useQueryClient();
  // Poll while any lead is still waiting for the async AI scorer (event-driven: lead.created -> scorer -> lead.scored).
  const leads = useQuery({
    queryKey: ["leads"], queryFn: () => api.leads({ limit: 50 }),
    refetchInterval: (q) => (q.state.data?.items.some((l) => l.score === null) ? 2000 : 20_000),
  });
  const [adding, setAdding] = useState(false);
  const [f, setF] = useState({ name: "", email: "", company: "", source: "web" });
  const create = useMutation({
    mutationFn: () => api.createLead(f),
    onSuccess: () => { setAdding(false); setF({ name: "", email: "", company: "", source: "web" }); void qc.invalidateQueries({ queryKey: ["leads"] }); },
  });

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div><h1 className="text-2xl font-semibold tracking-tight">Leads</h1><p className="text-sm text-muted-foreground">Automatically scored by AI</p></div>
        <Button onClick={() => setAdding((a) => !a)}><Plus size={16} /> New lead</Button>
      </div>
      {adding && (
        <Card className="animate-in p-4"><form className="grid gap-3 sm:grid-cols-5" onSubmit={(e) => { e.preventDefault(); create.mutate(); }}>
          <Input required placeholder="Name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} aria-label="Name" />
          <Input required type="email" placeholder="Email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} aria-label="Email" />
          <Input placeholder="Company" value={f.company} onChange={(e) => setF({ ...f, company: e.target.value })} aria-label="Company" />
          <select value={f.source} onChange={(e) => setF({ ...f, source: e.target.value })} aria-label="Source" className="h-9 rounded-md border bg-muted/40 px-2 text-sm">{["web", "referral", "event", "partner", "cold"].map((s) => <option key={s}>{s}</option>)}</select>
          <Button type="submit" disabled={create.isPending}>Add lead</Button>
          {create.isError && <div className="sm:col-span-5"><ErrorState message={create.error instanceof ApiError ? create.error.message : "Failed"} /></div>}
        </form></Card>
      )}
      <Card className="overflow-hidden">
        {leads.isError ? <div className="p-4"><ErrorState message="Could not load leads." onRetry={() => leads.refetch()} /></div> : (
          <table className="w-full text-sm">
            <thead className="border-b bg-muted/30 text-left text-xs uppercase tracking-wide text-muted-foreground"><tr><th className="p-3 font-medium">Lead</th><th className="p-3 font-medium">Company</th><th className="p-3 font-medium">Source</th><th className="p-3 font-medium">AI score</th><th className="p-3 font-medium">Status</th><th className="p-3 text-right font-medium">Created</th></tr></thead>
            <tbody>
              {leads.isLoading ? [0, 1, 2, 3].map((i) => <tr key={i}><td colSpan={6} className="p-3"><Skeleton className="h-8" /></td></tr>)
                : !leads.data?.items.length ? <tr><td colSpan={6}><EmptyState title="No leads yet" hint="New leads are scored by the AI within seconds." /></td></tr>
                : leads.data.items.map((l) => (
                  <tr key={l.id} className="border-b last:border-0 hover:bg-muted/40">
                    <td className="p-3"><span className="flex items-center gap-3"><Avatar name={l.name} /><span><span className="block font-medium">{l.name}</span><span className="block text-xs text-muted-foreground">{l.email}</span></span></span></td>
                    <td className="p-3">{l.company || "—"}</td><td className="p-3"><Badge>{l.source}</Badge></td><td className="p-3"><Score value={l.score} /></td>
                    <td className="p-3"><Badge tone={statusTone[l.status as keyof typeof statusTone] ?? "neutral"}>{l.status}</Badge></td>
                    <td className="p-3 text-right text-muted-foreground">{timeAgo(l.created_at)}</td>
                  </tr>))}
            </tbody>
          </table>)}
      </Card>
    </div>
  );
}
