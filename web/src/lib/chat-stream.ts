/** Minimal SSE-over-fetch client for the copilot (EventSource cannot POST). Emits typed events as they arrive. */
export type ChatEvent =
  | { type: "status"; text: string }
  | { type: "token"; text: string }
  | { type: "done"; session_id: string; steps: number; tokens: number; outcome: string; trace_id: string }
  | { type: "error"; message: string };

export function parseSSE(buffer: string): { events: ChatEvent[]; rest: string } {
  const events: ChatEvent[] = [];
  const parts = buffer.split("\n\n");
  const rest = parts.pop() ?? "";
  for (const part of parts) {
    let name = "message";
    let data = "";
    for (const line of part.split("\n")) {
      if (line.startsWith(":")) continue; // keep-alive comment
      if (line.startsWith("event:")) name = line.slice(6).trim();
      else if (line.startsWith("data:")) data += line.slice(5).trim();
    }
    if (!data) continue;
    try {
      events.push({ type: name, ...JSON.parse(data) } as ChatEvent);
    } catch {
      /* ignore malformed frame */
    }
  }
  return { events, rest };
}

export async function streamChat(
  body: { message: string; session_id?: string; history?: { role: string; content: string }[] },
  onEvent: (e: ChatEvent) => void,
  signal?: AbortSignal,
): Promise<void> {
  const res = await fetch("/api/v1/ai/chat/stream", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });
  if (res.status === 401) {
    // Hard navigation on purpose: drops all client state (query cache, in-flight streams) for the signed-out user.
    // eslint-disable-next-line @next/next/no-location-assign-relative-destination
    window.location.assign("/login");
    return;
  }
  if (!res.ok || !res.body) {
    onEvent({ type: "error", message: res.status === 429 ? "Too many requests. Please slow down." : "The assistant is unavailable right now." });
    return;
  }
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const { events, rest } = parseSSE(buffer);
    buffer = rest;
    events.forEach(onEvent);
  }
}
