"""Sequence-diagram panels (swimlanes) built on the same toolkit. Several scenarios are stacked into one image so a workflow
document is a single picture. Each panel: participants across the top, lifelines, numbered messages, optional notes and alt blocks."""
from __future__ import annotations

from diagram import C, INK, LINE, MUTED, Diagram


class Panel:
    ROW = 38

    def __init__(self, d: Diagram, x: int, y: int, w: int, title: str, parts: list[tuple[str, str, str, str]], blurb: str = ""):
        """parts: (key, label, icon, accent). Lanes are spread evenly across the width."""
        self.d, self.x, self.y, self.w = d, x, y, w
        self.cx: dict[str, float] = {}
        self.n = 0
        self.cur = y + 118
        d.text(x + 16, y + 28, title, 15, 700)
        if blurb:
            d.text(x + 16, y + 47, blurb, 11, 400, MUTED)
        step = (w - 40) / len(parts)
        for i, (k, label, icon, accent) in enumerate(parts):
            cx = x + 20 + step * (i + 0.5)
            self.cx[k] = cx
            bw = min(step - 14, 150)
            d.rect(cx - bw / 2, y + 58, bw, 28, fill="#fff", stroke=LINE, r=5, shadow=True)
            d.add(f'<rect x="{cx - bw / 2}" y="{y + 63}" width="3" height="18" rx="1.5" fill="{accent}"/>')
            d.icon(icon, cx - bw / 2 + 10, y + 62, 18, color=accent)
            d.text(cx - bw / 2 + 33, y + 76, label, 10.5, 600)
        self._life_start = y + 88
        self._body_at = len(d.body)  # lifelines are inserted here in finish(), so they sit behind every message

    def gap(self, h: int = 8) -> None:
        self.cur += h

    def msg(self, a: str, b: str, text: str, color=C["sync"], dash=None, note: str = "", ret: bool = False, num: bool = True) -> None:
        d, y = self.d, self.cur
        xa, xb = self.cx[a], self.cx[b]
        if num:
            self.n += 1
        label = (f"{self.n}  " if num else "") + text
        if a == b:  # self call: loop on the side with more room, label beside it
            right = xa < self.x + self.w * 0.7
            sx = 38 if right else -38
            d.arrow([(xa, y), (xa + sx, y), (xa + sx, y + 16), (xa, y + 16)], color, dash=dash)
            if right:
                d.text(xa + sx + 8, y + 11, label, 10.5, 500, color)
            else:
                d.text(xa + sx - 8, y + 11, label, 10.5, 500, color, "end")
            self.cur += self.ROW - 4
            return
        d.arrow([(xa, y), (xb, y)], color, dash="4 3" if ret else dash)
        mid = (xa + xb) / 2
        d.pill(mid, y - 9, label, color if not ret else MUTED, 10.5, 500)
        if note:
            d.text(mid, y + 13, note, 9.5, 400, MUTED, "middle", italic=True)
        self.cur += self.ROW + (6 if note else 0)

    def note(self, key: str, text: str, color="#fef9c3", stroke="#fde047", width=190, side="right") -> None:
        d, y = self.d, self.cur
        x0 = self.cx[key] + 8 if side == "right" else self.cx[key] - width - 8
        lines = text.count("\n") + 1
        h = 14 * lines + 10
        d.rect(x0, y - 8, width, h, fill=color, stroke=stroke, r=4)
        d.text(x0 + 8, y + 5, text, 10, 400, "#422006")
        self.cur += h + 2

    def mark(self) -> tuple[float, int]:
        """Start of a region: remember the y and the position in the draw list, so the tint is inserted BEHIND the messages."""
        return (self.cur - 14, len(self.d.body))

    def region(self, mk, label: str, color="#f8fafc", stroke="#94a3b8") -> None:
        d = self.d
        y0, at = mk
        h = self.cur - y0 - 4
        back = f'<rect x="{self.x + 8}" y="{y0}" width="{self.w - 16}" height="{h}" rx="5" fill="{color}" stroke="{stroke}" stroke-width="1" stroke-dasharray="4 3"/>'
        d.body.insert(at, back)
        # the tab goes on top, outside the message area
        d.rect(self.x + 8, y0 - 1, len(label) * 6.1 + 18, 16, fill=stroke, stroke=stroke, r=3)
        d.text(self.x + 17, y0 + 10.5, label, 9.5, 700, "#fff")
        self.cur += 6

    def finish(self) -> float:
        end = self.cur + 6
        life = [f'<line x1="{cx}" y1="{self._life_start}" x2="{cx}" y2="{end}" stroke="#cbd5e1" stroke-width="1" stroke-dasharray="3 4"/>' for cx in self.cx.values()]
        frame = f'<rect x="{self.x}" y="{self.y}" width="{self.w}" height="{end - self.y + 8}" rx="8" fill="none" stroke="#94a3b8" stroke-width="1.2"/>'
        self.d.body[self._body_at:self._body_at] = life
        self.d.add(frame)
        return end + 8
