"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Search } from "lucide-react";
import { useEffect, useState } from "react";

import { Avatar, Badge, Button, Card, EmptyState, ErrorState, Input, Skeleton } from "@/components/ui/primitives";
import { api, ApiError, type Account } from "@/lib/api";
import { timeAgo } from "@/lib/utils";

function useDebounced<T>(value: T, ms = 300): T {
  const [v, setV] = useState(value);
  useEffect(() => { const t = setTimeout(() => setV(value), ms); return () => clearTimeout(t); }, [value, ms]);
  return v;
}

export default function AccountsPage() {
  const qc = useQueryClient();
  const [q, setQ] = useState("");
  const dq = useDebounced(q);
  const [sel, setSel] = useState<Account | null>(null);
  const [adding, setAdding] = useState(false);
  const [form, setForm] = useState({ name: "", industry: "", size: "" });

  const list = useQuery({ queryKey: ["accounts", dq], queryFn: () => api.accounts({ q: dq, limit: 50 }) });
  const contacts = useQuery({ queryKey: ["contacts", sel?.id], queryFn: () => api.contacts(sel!.id), enabled: !!sel });
  const create = useMutation({
    mutationFn: () => api.createAccount({ name: form.name, industry: form.industry, size: Number(form.size) || 0 }),
    onSuccess: () => { setAdding(false); setForm({ name: "", industry: "", size: "" }); void qc.invalidateQueries({ queryKey: ["accounts"] }); void qc.invalidateQueries({ queryKey: ["account-count"] }); },
  });
  const [c, setC] = useState({ name: "", email: "" });
  const addContact = useMutation({
    mutationFn: () => api.createContact(sel!.id, c),
    onSuccess: () => { setC({ name: "", email: "" }); void qc.invalidateQueries({ queryKey: ["contacts", sel?.id] }); },
  });

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-2xl font-semibold tracking-tight">Accounts</h1><p className="text-sm text-muted-foreground">Companies you sell to</p></div>
        <div className="flex gap-2">
          <div className="relative"><Search size={14} className="absolute left-3 top-2.5 text-muted-foreground" /><Input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search accounts…" className="w-56 pl-9" aria-label="Search accounts" /></div>
          <Button onClick={() => setAdding((a) => !a)}><Plus size={16} /> New</Button>
        </div>
      </div>
      {adding && (
        <Card className="animate-in p-4"><form className="grid gap-3 sm:grid-cols-4" onSubmit={(e) => { e.preventDefault(); create.mutate(); }}>
          <Input required placeholder="Company name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} aria-label="Company name" />
          <Input placeholder="Industry" value={form.industry} onChange={(e) => setForm({ ...form, industry: e.target.value })} aria-label="Industry" />
          <Input type="number" min="0" placeholder="Employees" value={form.size} onChange={(e) => setForm({ ...form, size: e.target.value })} aria-label="Employees" />
          <Button type="submit" disabled={create.isPending}>Create</Button>
          {create.isError && <div className="sm:col-span-4"><ErrorState message={create.error instanceof ApiError ? create.error.message : "Failed to create"} /></div>}
        </form></Card>
      )}
      <div className="grid gap-4 lg:grid-cols-5">
        <Card className="overflow-hidden lg:col-span-3">
          {list.isError ? <div className="p-4"><ErrorState message="Could not load accounts." onRetry={() => list.refetch()} /></div> : (
            <table className="w-full text-sm">
              <thead className="border-b bg-muted/30 text-left text-xs uppercase tracking-wide text-muted-foreground"><tr><th className="p-3 font-medium">Account</th><th className="p-3 font-medium">Industry</th><th className="p-3 text-right font-medium">Size</th><th className="p-3 text-right font-medium">Added</th></tr></thead>
              <tbody>
                {list.isLoading ? [0, 1, 2, 3, 4].map((i) => <tr key={i}><td colSpan={4} className="p-3"><Skeleton className="h-8" /></td></tr>)
                  : list.data?.items.length === 0 ? <tr><td colSpan={4}><EmptyState title={dq ? "No accounts match" : "No accounts yet"} hint={dq ? "Try a different search." : "Create your first account to get started."} /></td></tr>
                  : list.data?.items.map((a) => (
                    <tr key={a.id} tabIndex={0} onClick={() => setSel(a)} onKeyDown={(e) => e.key === "Enter" && setSel(a)}
                      className={"cursor-pointer border-b last:border-0 hover:bg-muted/40 " + (sel?.id === a.id ? "bg-accent/50" : "")}>
                      <td className="p-3"><span className="flex items-center gap-3"><Avatar name={a.name} /><span className="font-medium">{a.name}</span></span></td>
                      <td className="p-3">{a.industry ? <Badge tone="primary">{a.industry}</Badge> : <span className="text-muted-foreground">—</span>}</td>
                      <td className="p-3 text-right tabular-nums">{a.size || "—"}</td>
                      <td className="p-3 text-right text-muted-foreground">{timeAgo(a.created_at)}</td>
                    </tr>))}
              </tbody>
            </table>)}
        </Card>
        <Card className="p-5 lg:col-span-2">
          {!sel ? <EmptyState title="Select an account" hint="Pick a row to see its contacts." /> : (
            <div className="animate-in space-y-4">
              <div className="flex items-center gap-3"><Avatar name={sel.name} className="h-11 w-11 text-sm" /><div><h2 className="font-semibold">{sel.name}</h2><p className="text-xs text-muted-foreground">{sel.industry || "No industry"} · {sel.size || "?"} employees</p></div></div>
              <h3 className="text-sm font-medium">Contacts</h3>
              {contacts.isLoading ? <Skeleton className="h-16" /> : !contacts.data?.items.length ? <p className="text-sm text-muted-foreground">No contacts yet.</p> :
                <ul className="space-y-2">{contacts.data.items.map((x) => <li key={x.id} className="flex items-center gap-3 rounded-md border p-2"><Avatar name={x.name} /><div className="min-w-0"><p className="text-sm font-medium">{x.name}</p><p className="truncate text-xs text-muted-foreground">{x.email}</p></div></li>)}</ul>}
              <form className="flex gap-2" onSubmit={(e) => { e.preventDefault(); addContact.mutate(); }}>
                <Input required placeholder="Name" value={c.name} onChange={(e) => setC({ ...c, name: e.target.value })} aria-label="Contact name" />
                <Input required type="email" placeholder="Email" value={c.email} onChange={(e) => setC({ ...c, email: e.target.value })} aria-label="Contact email" />
                <Button type="submit" size="icon" aria-label="Add contact" disabled={addContact.isPending}><Plus size={16} /></Button>
              </form>
              {addContact.isError && <ErrorState message={addContact.error instanceof ApiError ? addContact.error.message : "Failed"} />}
            </div>)}
        </Card>
      </div>
    </div>
  );
}
