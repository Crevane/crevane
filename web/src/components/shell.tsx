"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, Building2, LayoutDashboard, LogOut, Moon, Package, Sparkles, Sun, Target, Users } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState, useSyncExternalStore } from "react";

import { Avatar, Badge, Button } from "@/components/ui/primitives";
import { api } from "@/lib/api";
import { cn, timeAgo } from "@/lib/utils";

const NAV = [
  { href: "/", label: "Dashboard", icon: LayoutDashboard },
  { href: "/pipeline", label: "Pipeline", icon: Target },
  { href: "/accounts", label: "Accounts", icon: Building2 },
  { href: "/leads", label: "Leads", icon: Users },
  { href: "/products", label: "Products & quotes", icon: Package },
];

// The <html> class is the source of truth for the theme (set before first paint by an inline script).
const themeListeners = new Set<() => void>();
function subscribeTheme(cb: () => void) {
  themeListeners.add(cb);
  const obs = new MutationObserver(cb);
  obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
  return () => { themeListeners.delete(cb); obs.disconnect(); };
}

export function Shell({ children, onOpenCopilot }: { children: React.ReactNode; onOpenCopilot: () => void }) {
  const path = usePathname();
  const router = useRouter();
  const qc = useQueryClient();
  const light = useSyncExternalStore(subscribeTheme, () => document.documentElement.classList.contains("light"), () => false);
  const [bellOpen, setBellOpen] = useState(false);

  const notes = useQuery({ queryKey: ["notifications"], queryFn: () => api.notifications(8), refetchInterval: 20_000 });
  const unread = notes.data?.items.filter((n) => !n.read).length ?? 0;

  const toggleTheme = () => {
    const next = !light;
    document.documentElement.classList.toggle("light", next);
    localStorage.setItem("theme", next ? "light" : "dark");
  };
  const logout = async () => {
    await api.logout();
    qc.clear();
    router.replace("/login");
  };

  return (
    <div className="flex min-h-screen">
      <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r bg-card/50 p-4 md:flex">
        <div className="mb-6 flex items-center gap-2 px-2">
          <span className="grid h-8 w-8 place-items-center rounded-lg bg-primary text-primary-foreground glow">
            <Sparkles size={16} />
          </span>
          <span className="text-lg font-semibold tracking-tight">Crevane</span>
        </div>
        <nav className="flex flex-1 flex-col gap-1" aria-label="Main">
          {NAV.map(({ href, label, icon: Icon }) => {
            const active = href === "/" ? path === "/" : path.startsWith(href);
            return (
              <Link key={href} href={href} aria-current={active ? "page" : undefined}
                className={cn("flex items-center gap-3 rounded-md px-3 py-2 text-sm transition-colors", active ? "bg-accent text-foreground font-medium" : "text-muted-foreground hover:bg-muted hover:text-foreground")}>
                <Icon size={16} />
                {label}
              </Link>
            );
          })}
        </nav>
        <Button variant="primary" onClick={onOpenCopilot} className="mb-3 w-full"><Sparkles size={14} /> Ask Copilot</Button>
        <Button variant="ghost" onClick={logout} className="w-full justify-start"><LogOut size={14} /> Sign out</Button>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-3 border-b bg-background/80 px-4 backdrop-blur md:px-8">
          <nav className="flex gap-1 md:hidden" aria-label="Mobile">
            {NAV.map(({ href, icon: Icon, label }) => (
              <Link key={href} href={href} aria-label={label} className={cn("rounded-md p-2", path === href ? "bg-accent" : "text-muted-foreground")}><Icon size={18} /></Link>
            ))}
          </nav>
          <div className="hidden text-sm text-muted-foreground md:block">{NAV.find((n) => (n.href === "/" ? path === "/" : path.startsWith(n.href)))?.label}</div>
          <div className="relative flex items-center gap-1">
            <Button variant="ghost" size="icon" onClick={toggleTheme} aria-label="Toggle theme">{light ? <Moon size={16} /> : <Sun size={16} />}</Button>
            <Button variant="ghost" size="icon" onClick={() => setBellOpen((o) => !o)} aria-label={`Notifications${unread ? ` (${unread} unread)` : ""}`} aria-expanded={bellOpen} className="relative">
              <Bell size={16} />
              {unread > 0 && <span className="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-primary" />}
            </Button>
            <Button variant="ghost" size="icon" onClick={onOpenCopilot} aria-label="Open copilot" className="md:hidden"><Sparkles size={16} /></Button>
            {bellOpen && (
              <div className="absolute right-0 top-11 z-30 w-80 animate-in rounded-lg border bg-card p-2 shadow-xl" role="dialog" aria-label="Notifications">
                {notes.data?.items.length ? notes.data.items.map((n) => (
                  <div key={n.id} className="flex gap-3 rounded-md p-2 hover:bg-muted">
                    <Avatar name={n.title} />
                    <div className="min-w-0"><p className="text-sm font-medium">{n.title}</p><p className="truncate text-xs text-muted-foreground">{n.body}</p><p className="text-xs text-muted-foreground">{timeAgo(n.created_at)}</p></div>
                  </div>
                )) : <p className="p-4 text-center text-sm text-muted-foreground">No notifications yet</p>}
              </div>
            )}
          </div>
        </header>
        <main className="mx-auto w-full max-w-7xl flex-1 p-4 md:p-8">{children}</main>
      </div>
    </div>
  );
}


