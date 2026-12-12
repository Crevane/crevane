import { z } from "zod";

/** Typed API client. All calls go to the same-origin BFF (/api/v1/*); the JWT is attached server-side from the httpOnly cookie. */

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

async function request<T>(path: string, init: RequestInit & { json?: unknown } = {}): Promise<T> {
  const { json, headers, ...rest } = init;
  const res = await fetch(path, {
    ...rest,
    headers: { ...(json !== undefined ? { "content-type": "application/json" } : {}), ...headers },
    body: json !== undefined ? JSON.stringify(json) : rest.body,
    credentials: "same-origin",
  });
  if (res.status === 401 && typeof window !== "undefined" && !path.startsWith("/api/auth/")) {
    // Hard navigation on purpose: drops all client state (query cache, in-flight streams) for the signed-out user.
    // eslint-disable-next-line @next/next/no-location-assign-relative-destination
    window.location.assign("/login");
  }
  if (!res.ok) {
    const b = await res.json().catch(() => ({}));
    throw new ApiError(res.status, b.code ?? "error", b.message ?? `Request failed (${res.status})`);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

export const Stage = z.enum(["prospecting", "qualification", "proposal", "negotiation", "won", "lost"]);
export type StageT = z.infer<typeof Stage>;
export const STAGES = Stage.options;
export const OPEN_STAGES: StageT[] = ["prospecting", "qualification", "proposal", "negotiation"];

export interface Page<T> { items: T[]; limit: number; offset: number }
export interface Account { id: string; name: string; industry: string; website: string; size: number; created_at: string }
export interface Contact { id: string; account_id: string; name: string; email: string; phone: string; title: string }
export interface Deal { id: string; account_id: string; name: string; amount_cents: number; currency: string; stage: StageT; close_date: string | null; updated_at: string; created_at: string }
export interface Lead { id: string; name: string; email: string; company: string; source: string; status: string; score: number | null; created_at: string }
export interface Activity { type: string; subject: string; summary: string; occurred_at: string }
export interface Notification { id: number; title: string; body: string; read: boolean; created_at: string }
export interface StageSummary { stage: StageT; count: number; amount_cents: number }
export interface Product { id: string; sku: string; name: string; description: string; price_cents: number; currency: string }
export interface Quote { id: string; account_id: string; status: string; total_cents: number; currency: string; items: { product_id: string; quantity: number; unit_price_cents: number; line_total_cents: number }[] }
export interface Profile { user_id: string; tenant_id: string; role: string; name?: string }

const qs = (p: Record<string, string | number | undefined>) => {
  const s = new URLSearchParams(Object.entries(p).filter(([, v]) => v !== undefined && v !== "").map(([k, v]) => [k, String(v)]));
  return s.size ? `?${s}` : "";
};

export const api = {
  login: (email: string, password: string) => request<Profile>("/api/auth/login", { method: "POST", json: { email, password } }),
  signup: (b: { company: string; name: string; email: string; password: string }) => request<Profile>("/api/auth/signup", { method: "POST", json: b }),
  logout: () => request<void>("/api/auth/logout", { method: "POST" }),
  me: () => request<Profile>("/api/auth/me"),

  accounts: (p: { q?: string; limit?: number; offset?: number } = {}) => request<Page<Account>>(`/api/v1/accounts${qs(p)}`),
  accountCount: () => request<{ count: number }>("/api/v1/accounts/count"),
  createAccount: (b: Partial<Account>) => request<Account>("/api/v1/accounts", { method: "POST", json: b }),
  contacts: (id: string) => request<Page<Contact>>(`/api/v1/accounts/${id}/contacts`),
  createContact: (id: string, b: Partial<Contact>) => request<Contact>(`/api/v1/accounts/${id}/contacts`, { method: "POST", json: b }),

  deals: (p: { stage?: string; limit?: number; offset?: number } = {}) => request<Page<Deal>>(`/api/v1/deals${qs(p)}`),
  createDeal: (b: { account_id: string; name: string; amount_cents: number }) => request<Deal>("/api/v1/deals", { method: "POST", json: b }),
  moveDeal: (id: string, stage: StageT) => request<Deal>(`/api/v1/deals/${id}/stage`, { method: "PUT", json: { stage } }),
  pipelineSummary: () => request<{ stages: StageSummary[] }>("/api/v1/pipeline/summary"),

  leads: (p: { status?: string; limit?: number } = {}) => request<Page<Lead>>(`/api/v1/leads${qs(p)}`),
  createLead: (b: { name: string; email: string; company?: string; source?: string }) => request<Lead>("/api/v1/leads", { method: "POST", json: b }),

  activities: (limit = 15) => request<Page<Activity>>(`/api/v1/activities${qs({ limit })}`),
  notifications: (limit = 10) => request<Page<Notification>>(`/api/v1/notifications${qs({ limit })}`),

  products: () => request<Page<Product>>("/api/v1/products?limit=50"),
  createProduct: (b: { sku: string; name: string; price_cents: number }) => request<Product>("/api/v1/products", { method: "POST", json: b }),
  createQuote: (b: { account_id: string; items: { product_id: string; quantity: number }[] }) => request<Quote>("/api/v1/quotes", { method: "POST", json: b }),
  feedback: (rating: "up" | "down", session_id: string) => request<void>("/api/v1/ai/feedback", { method: "POST", json: { rating, session_id } }),
};
