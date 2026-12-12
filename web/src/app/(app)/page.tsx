"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight, Briefcase, DollarSign, Target, Trophy } from "lucide-react";
import { Bar, BarChart, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

import { STAGE_META } from "@/components/stage";
import { Avatar, Card, EmptyState, ErrorState, Skeleton } from "@/components/ui/primitives";
import { api, STAGES } from "@/lib/api";
import { money, timeAgo } from "@/lib/utils";

function Kpi({ label, value, hint, icon: Icon, loading }: { label: string; value: string; hint?: string; icon: React.ElementType; loading: boolean }) {
  return (
    <Card className="animate-in p-5">
      <div className="flex items-center justify-between text-sm text-muted-foreground">{label}<Icon size={16} className="text-primary" /></div>
      {loading ? <Skeleton className="mt-3 h-8 w-28" /> : <p className="mt-2 text-2xl font-semibold tracking-tight">{value}</p>}
      {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
    </Card>
  );
}

export default function Dashboard() {
  const summary = useQuery({ queryKey: ["pipeline-summary"], queryFn: api.pipelineSummary, refetchInterval: 30_000 });
  const accounts = useQuery({ queryKey: ["account-count"], queryFn: api.accountCount });
  const activity = useQuery({ queryKey: ["activities"], queryFn: () => api.activities(12), refetchInterval: 15_000 });

  const stages = STAGES.map((s) => ({ stage: s, ...(summary.data?.stages.find((x) => x.stage === s) ?? { count: 0, amount_cents: 0 }) }));
  const open = stages.filter((s) => !["won", "lost"].includes(s.stage));
  const openValue = open.reduce((a, s) => a + s.amount_cents, 0);
  const weighted = stages.reduce((a, s) => a + s.amount_cents * STAGE_META[s.stage].weight, 0);
  const won = stages.find((s) => s.stage === "won");
  const closed = (won?.count ?? 0) + (stages.find((s) => s.stage === "lost")?.count ?? 0);
  const winRate = closed ? Math.round(((won?.count ?? 0) / closed) * 100) : 0;
  const chart = stages.map((s) => ({ name: STAGE_META[s.stage].label, stage: s.stage, value: s.amount_cents / 100, count: s.count }));

  return (
    <div className="space-y-6">
      <div><h1 className="text-2xl font-semibold tracking-tight">Dashboard</h1><p className="text-sm text-muted-foreground">Your pipeline at a glance</p></div>
      {summary.isError && <ErrorState message="Could not load the pipeline." onRetry={() => summary.refetch()} />}
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Kpi label="Open pipeline" value={money(openValue, "USD", true)} hint={`${open.reduce((a, s) => a + s.count, 0)} open deals`} icon={Target} loading={summary.isLoading} />
        <Kpi label="Weighted forecast" value={money(weighted, "USD", true)} hint="Stage-probability weighted" icon={DollarSign} loading={summary.isLoading} />
        <Kpi label="Win rate" value={`${winRate}%`} hint={`${won?.count ?? 0} won of ${closed} closed`} icon={Trophy} loading={summary.isLoading} />
        <Kpi label="Accounts" value={String(accounts.data?.count ?? 0)} icon={Briefcase} loading={accounts.isLoading} />
      </div>
      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="p-5 lg:col-span-2">
          <h2 className="mb-4 font-medium">Pipeline value by stage</h2>
          {summary.isLoading ? <Skeleton className="h-64 w-full" /> : (
            <div className="h-64" role="img" aria-label="Bar chart of pipeline value by stage">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={chart} margin={{ left: 0, right: 8 }}>
                  <XAxis dataKey="name" tickLine={false} axisLine={false} fontSize={12} stroke="hsl(240 5% 65%)" />
                  <YAxis tickFormatter={(v: number) => money(v * 100, "USD", true)} tickLine={false} axisLine={false} fontSize={12} width={56} stroke="hsl(240 5% 65%)" />
                  <Tooltip cursor={{ fill: "hsl(240 6% 50% / .12)" }} contentStyle={{ background: "hsl(240 8% 10%)", border: "1px solid hsl(240 6% 20%)", borderRadius: 8, color: "#fff" }}
                    formatter={(v, _n, p) => [`${money(Number(v) * 100)} · ${p.payload.count} deals`, "Value"]} />
                  <Bar dataKey="value" radius={[6, 6, 0, 0]}>{chart.map((c) => <Cell key={c.stage} fill={STAGE_META[c.stage].color} />)}</Bar>
                </BarChart>
              </ResponsiveContainer>
            </div>
          )}
        </Card>
        <Card className="p-5">
          <div className="mb-3 flex items-center justify-between"><h2 className="font-medium">Recent activity</h2><span className="flex items-center gap-1 text-xs text-muted-foreground"><span className="h-1.5 w-1.5 animate-pulse rounded-full bg-success" />live</span></div>
          {activity.isLoading ? <div className="space-y-3">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-10" />)}</div>
            : activity.isError ? <ErrorState message="Could not load activity." onRetry={() => activity.refetch()} />
            : !activity.data?.items.length ? <EmptyState title="No activity yet" hint="Create an account or a deal to get started." />
            : <ul className="space-y-3">{activity.data.items.map((a, i) => (
                <li key={i} className="flex gap-3"><Avatar name={a.type} /><div className="min-w-0"><p className="text-sm leading-snug">{a.summary}</p><p className="flex items-center gap-1 text-xs text-muted-foreground">{timeAgo(a.occurred_at)}<ArrowUpRight size={10} />{a.type}</p></div></li>))}</ul>}
        </Card>
      </div>
    </div>
  );
}
