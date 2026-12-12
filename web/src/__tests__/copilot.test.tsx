import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Copilot } from "@/components/copilot";

vi.mock("@/lib/telemetry", () => ({ withSpan: (_n: string, _a: unknown, fn: () => Promise<unknown>) => fn() }));
vi.mock("@/lib/api", () => ({ api: { feedback: vi.fn().mockResolvedValue(undefined) } }));
vi.mock("@/lib/chat-stream", () => ({
  streamChat: vi.fn(async (_b: unknown, onEvent: (e: unknown) => void) => {
    onEvent({ type: "status", text: "Thinking..." });
    onEvent({ type: "token", text: "<tool_output>Pipeline: 3 deals</tool_output> " });
    onEvent({ type: "done", session_id: "s1", steps: 2, tokens: 123, outcome: "ok", trace_id: "abcdef1234567890" });
  }),
}));

// jsdom lacks scrollIntoView; the component calls it on every message update.
Element.prototype.scrollIntoView = vi.fn();

describe("Copilot", () => {
  it("sends a message, streams the answer, strips untrusted-data markers and shows the trace id", async () => {
    const user = userEvent.setup();
    render(<Copilot open onClose={() => undefined} />);
    await user.type(screen.getByLabelText("Message"), "How is the pipeline?");
    await user.click(screen.getByLabelText("Send"));
    await waitFor(() => expect(screen.getByText(/Pipeline: 3 deals/)).toBeInTheDocument());
    expect(screen.queryByText(/tool_output/)).toBeNull();
    expect(screen.getByText(/2 steps · 123 tokens · trace abcdef12/)).toBeInTheDocument();
  });
  it("renders nothing when closed", () => {
    const { container } = render(<Copilot open={false} onClose={() => undefined} />);
    expect(container).toBeEmptyDOMElement();
  });
});
