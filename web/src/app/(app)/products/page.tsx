"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, Minus, Plus, ShoppingCart } from "lucide-react";
import { useState } from "react";

import { Button, Card, EmptyState, ErrorState, Input, Skeleton } from "@/components/ui/primitives";
import { api, ApiError } from "@/lib/api";
import { money } from "@/lib/utils";

export default function ProductsPage() {
  const qc = useQueryClient();
  const products = useQuery({ queryKey: ["products"], queryFn: api.products });
  const accounts = useQuery({ queryKey: ["accounts-all"], queryFn: () => api.accounts({ limit: 100 }) });
  const [cart, setCart] = useState<Record<string, number>>({});
  const [account, setAccount] = useState("");
  const [adding, setAdding] = useState(false);
  const [f, setF] = useState({ sku: "", name: "", price: "" });

  const create = useMutation({
    mutationFn: () => api.createProduct({ sku: f.sku, name: f.name, price_cents: Math.round(Number(f.price) * 100) }),
    onSuccess: () => { setAdding(false); setF({ sku: "", name: "", price: "" }); void qc.invalidateQueries({ queryKey: ["products"] }); },
  });
  const quote = useMutation({
    mutationFn: () => api.createQuote({ account_id: account, items: Object.entries(cart).filter(([, q]) => q > 0).map(([product_id, quantity]) => ({ product_id, quantity })) }),
    onSuccess: () => setCart({}),
  });

  const items = products.data?.items ?? [];
  const lines = items.filter((p) => (cart[p.id] ?? 0) > 0);
  const total = lines.reduce((a, p) => a + p.price_cents * (cart[p.id] ?? 0), 0);
  const adj = (id: string, d: number) => setCart((c) => ({ ...c, [id]: Math.max(0, (c[id] ?? 0) + d) }));

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div><h1 className="text-2xl font-semibold tracking-tight">Products &amp; quotes</h1><p className="text-sm text-muted-foreground">Prices are always taken from the catalog on the server</p></div>
        <Button onClick={() => setAdding((a) => !a)}><Plus size={16} /> New product</Button>
      </div>
      {adding && (
        <Card className="animate-in p-4"><form className="grid gap-3 sm:grid-cols-4" onSubmit={(e) => { e.preventDefault(); create.mutate(); }}>
          <Input required placeholder="SKU" value={f.sku} onChange={(e) => setF({ ...f, sku: e.target.value })} aria-label="SKU" />
          <Input required placeholder="Name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} aria-label="Name" />
          <Input required type="number" min="0" step="0.01" placeholder="Price (USD)" value={f.price} onChange={(e) => setF({ ...f, price: e.target.value })} aria-label="Price" />
          <Button type="submit" disabled={create.isPending}>Create</Button>
          {create.isError && <div className="sm:col-span-4"><ErrorState message={create.error instanceof ApiError ? create.error.message : "Failed"} /></div>}
        </form></Card>
      )}
      <div className="grid gap-4 lg:grid-cols-3">
        <div className="grid gap-3 sm:grid-cols-2 lg:col-span-2">
          {products.isLoading ? [0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-28" />)
            : products.isError ? <div className="sm:col-span-2"><ErrorState message="Could not load products." onRetry={() => products.refetch()} /></div>
            : !items.length ? <div className="sm:col-span-2"><EmptyState title="No products" hint="Add a product to start building quotes." /></div>
            : items.map((p) => (
              <Card key={p.id} className="flex flex-col justify-between p-4">
                <div><p className="font-medium">{p.name}</p><p className="font-mono text-xs text-muted-foreground">{p.sku}</p></div>
                <div className="mt-3 flex items-center justify-between"><span className="text-lg font-semibold">{money(p.price_cents, p.currency)}</span>
                  <div className="flex items-center gap-1"><Button variant="secondary" size="icon" aria-label={`Remove one ${p.name}`} onClick={() => adj(p.id, -1)}><Minus size={14} /></Button><span className="w-6 text-center text-sm tabular-nums">{cart[p.id] ?? 0}</span><Button variant="secondary" size="icon" aria-label={`Add one ${p.name}`} onClick={() => adj(p.id, 1)}><Plus size={14} /></Button></div>
                </div>
              </Card>))}
        </div>
        <Card className="h-fit space-y-4 p-5 lg:sticky lg:top-20">
          <h2 className="flex items-center gap-2 font-medium"><ShoppingCart size={16} /> Quote builder</h2>
          {!lines.length ? <p className="text-sm text-muted-foreground">Add products to build a quote.</p> : <>
            <ul className="space-y-1 text-sm">{lines.map((p) => <li key={p.id} className="flex justify-between"><span>{cart[p.id]} × {p.name}</span><span className="tabular-nums">{money(p.price_cents * (cart[p.id] ?? 0))}</span></li>)}</ul>
            <div className="flex justify-between border-t pt-3 font-semibold"><span>Total</span><span>{money(total)}</span></div>
            <select value={account} onChange={(e) => setAccount(e.target.value)} aria-label="Account for quote" className="h-9 w-full rounded-md border bg-muted/40 px-2 text-sm"><option value="">Select account…</option>{accounts.data?.items.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}</select>
            <Button className="w-full" disabled={!account || quote.isPending} onClick={() => quote.mutate()}><FileText size={16} /> {quote.isPending ? "Creating…" : "Create quote"}</Button>
          </>}
          {quote.isSuccess && <p role="status" className="animate-in rounded-md border border-success/30 bg-success/10 p-3 text-sm text-success">Quote created · {money(quote.data.total_cents)}</p>}
          {quote.isError && <ErrorState message={quote.error instanceof ApiError ? quote.error.message : "Failed to create quote"} />}
        </Card>
      </div>
    </div>
  );
}
