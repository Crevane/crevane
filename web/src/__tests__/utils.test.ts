import { describe, expect, it } from "vitest";

import { initials, money, timeAgo } from "@/lib/utils";

describe("utils", () => {
  it("formats cents as currency, compact when asked", () => {
    expect(money(123456)).toBe("$1,234.56");
    expect(money(250_000_000, "USD", true)).toBe("$2.5M");
  });
  it("timeAgo buckets", () => {
    const now = Date.now();
    const ago = (s: number) => new Date(now - s * 1000).toISOString();
    expect(timeAgo(ago(5), now)).toBe("just now");
    expect(timeAgo(ago(300), now)).toBe("5m ago");
    expect(timeAgo(ago(7200), now)).toBe("2h ago");
    expect(timeAgo(ago(172800), now)).toBe("2d ago");
  });
  it("initials handles odd input", () => {
    expect(initials("Ada Lovelace")).toBe("AL");
    expect(initials("  ")).toBe("?");
  });
});
