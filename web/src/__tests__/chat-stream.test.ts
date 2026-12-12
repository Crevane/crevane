import { describe, expect, it } from "vitest";

import { parseSSE } from "@/lib/chat-stream";

describe("parseSSE", () => {
  it("parses complete frames and keeps the partial remainder", () => {
    const { events, rest } = parseSSE('event: status\ndata: {"text":"Thinking..."}\n\nevent: token\ndata: {"text":"Hel"}\n\nevent: tok');
    expect(events).toEqual([{ type: "status", text: "Thinking..." }, { type: "token", text: "Hel" }]);
    expect(rest).toBe("event: tok");
  });

  it("is chunk-boundary safe: a frame split across reads is delivered once complete", () => {
    const a = parseSSE('event: token\ndata: {"te');
    expect(a.events).toEqual([]);
    const b = parseSSE(a.rest + 'xt":"hi"}\n\n');
    expect(b.events).toEqual([{ type: "token", text: "hi" }]);
  });

  it("ignores keep-alive comments and malformed frames without throwing", () => {
    const { events } = parseSSE(': keepalive\n\nevent: token\ndata: {not json}\n\nevent: done\ndata: {"session_id":"s","steps":2,"tokens":9,"outcome":"ok","trace_id":"abc"}\n\n');
    expect(events).toHaveLength(1);
    expect(events[0]).toMatchObject({ type: "done", steps: 2, outcome: "ok" });
  });
});
