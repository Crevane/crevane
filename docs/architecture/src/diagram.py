"""Small SVG toolkit for the architecture diagrams (diagrams as code, like the Grafana dashboards).

Why not draw.io / Mermaid: layout here is deliberate (data flows left to right, signals are colour coded) and the output has to
stay reviewable in a pull request. Icons are the unmodified SVGs in ../icons, embedded once as <symbol> and reused with <use>,
so every file is self-contained and renders anywhere (GitHub, browsers, Chrome headless for the PNGs).
"""
from __future__ import annotations

import pathlib
import re
from xml.sax.saxutils import escape

ICON_DIR = pathlib.Path(__file__).resolve().parent.parent / "icons"
FONT = "'Helvetica Neue', Helvetica, Arial, sans-serif"

INK, MUTED, LINE, PANEL = "#1f2937", "#6b7280", "#cbd5e1", "#f8fafc"
# Signal / flow palette, reused in every diagram so colour always means the same thing.
C = {
    "sync": "#334155",     # synchronous request / response
    "async": "#c2410c",    # event on Kafka
    "trace": "#7c3aed",
    "metric": "#d97706",
    "log": "#0e7490",
    "alert": "#dc2626",
    "data": "#0f766e",     # data store access
    "egress": "#be123c",   # leaves the cluster
    "ok": "#15803d",
    "ctl": "#2563eb",      # control / config
}


def _slug(c: str) -> str:
    return re.sub(r"[^0-9a-z]", "", c.lower())


class Diagram:
    def __init__(self, w: int, h: int, title: str, subtitle: str = ""):
        self.w, self.h = w, h
        self.body: list[str] = []
        self.icons: dict[str, str] = {}
        self.markers: set[str] = set()
        self.title, self.subtitle = title, subtitle
        self._header()

    # ---------- primitives ----------
    def add(self, s: str) -> None:
        self.body.append(s)

    def text(self, x, y, s, size=12, weight=400, fill=INK, anchor="start", italic=False, spacing=None) -> None:
        lines = str(s).split("\n")
        lh = size * 1.32
        style = f' font-style="italic"' if italic else ""
        ls = f' letter-spacing="{spacing}"' if spacing else ""
        tspans = "".join(f'<tspan x="{x}" dy="{0 if i == 0 else lh:.1f}">{escape(t)}</tspan>' for i, t in enumerate(lines))
        self.add(f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{weight}" fill="{fill}" text-anchor="{anchor}"{style}{ls}>{tspans}</text>')

    def rect(self, x, y, w, h, fill="#fff", stroke=LINE, sw=1, r=6, dash=None, opacity=1.0, shadow=False) -> None:
        d = f' stroke-dasharray="{dash}"' if dash else ""
        f = ' filter="url(#sh)"' if shadow else ""
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="{fill}" stroke="{stroke}" stroke-width="{sw}"{d} opacity="{opacity}"{f}/>')

    def line(self, x1, y1, x2, y2, stroke=LINE, sw=1, dash=None) -> None:
        d = f' stroke-dasharray="{dash}"' if dash else ""
        self.add(f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{stroke}" stroke-width="{sw}"{d}/>')

    def gap(self, x, y, horizontal=True, size=12) -> None:
        """Break an existing line where another line crosses it (draw this BEFORE the crossing line)."""
        if horizontal:
            self.add(f'<line x1="{x - size / 2}" y1="{y}" x2="{x + size / 2}" y2="{y}" stroke="#fcfdff" stroke-width="5"/>')
        else:
            self.add(f'<line x1="{x}" y1="{y - size / 2}" x2="{x}" y2="{y + size / 2}" stroke="#fcfdff" stroke-width="5"/>')

    def icon(self, name: str, x, y, size=24, color=None) -> None:
        if name not in self.icons:
            raw = (ICON_DIR / f"{name}.svg").read_text()
            vb = re.search(r'viewBox="([^"]+)"', raw).group(1)
            inner = re.sub(r"^<svg[^>]*>|</svg>\s*$", "", raw.strip())
            self.icons[name] = f'<symbol id="i-{name}" viewBox="{vb}">{inner}</symbol>'
        style = f' style="color:{color}"' if color else ""
        self.add(f'<use href="#i-{name}" x="{x}" y="{y}" width="{size}" height="{size}"{style}/>')

    # ---------- composite shapes ----------
    def group(self, x, y, w, h, label, icon=None, stroke="#94a3b8", fill="#fcfdff", dash=None, label_color=MUTED, sw=1.2) -> None:
        self.rect(x, y, w, h, fill=fill, stroke=stroke, sw=sw, r=8, dash=dash)
        tx = x + 14
        if icon:
            self.icon(icon, x + 12, y + 8, 18, color=label_color)
            tx = x + 36
        self.text(tx, y + 22, label, 12, 600, label_color)

    def node(self, x, y, w, h, title, sub="", icon=None, accent="#64748b", tag=None, dash=None, icon_color=None, fill="#fff", top=False) -> dict:
        """A labelled box. With top=True the title sits at the top-left so the body stays free for chips and text (used for container cards)."""
        self.rect(x, y, w, h, fill=fill, stroke=LINE, sw=1, r=6, dash=dash, shadow=True)
        self.add(f'<rect x="{x}" y="{y + 6}" width="3" height="{h - 12}" rx="1.5" fill="{accent}"/>')
        tx = x + 14
        if icon:
            isz = 26 if (h >= 52 or top) else 22
            iy = y + 12 if top else y + (h - isz) / 2
            self.icon(icon, x + 12, iy, isz, color=icon_color or accent)
            tx = x + 12 + isz + 9
        if top:
            ty = y + 29
        else:
            ty = y + h / 2 - (4 if sub else -4)
        self.text(tx, ty, title, 12.5, 600)
        if sub:
            self.text(tx, ty + 15, sub, 10.5, 400, MUTED)
        if tag:
            tw = len(tag) * 5.6 + 10
            self.rect(x + w - tw - 6, y - 8, tw, 15, fill=accent, stroke=accent, r=7.5)
            self.text(x + w - tw / 2 - 6, y + 3, tag, 9, 600, "#fff", "middle")
        return dict(x=x, y=y, w=w, h=h, cx=x + w / 2, cy=y + h / 2, l=x, r=x + w, t=y, b=y + h)

    def chips(self, x, y, labels, fill="#eef2ff", stroke="#c7d2fe", color="#3730a3", size=9.5, h=22, gap=6) -> None:
        for t in labels:
            w = len(t) * size * 0.58 + 16
            self.rect(x, y, w, h, fill=fill, stroke=stroke, r=4)
            self.text(x + w / 2, y + h / 2 + size * 0.36, t, size, 500, color, "middle")
            x += w + gap

    def pill(self, cx, cy, s, color=MUTED, size=10.5, weight=500) -> None:
        w = max(len(l) for l in s.split("\n")) * size * 0.54 + 14
        lines = s.count("\n") + 1
        h = size * 1.35 * lines + 5
        self.rect(cx - w / 2, cy - h / 2, w, h, fill="#fff", stroke="none", r=3, opacity=1)
        y0 = cy - h / 2 + size * 1.05 + 1.5
        self.text(cx, y0, s, size, weight, color, "middle")

    def arrow(self, pts, color=C["sync"], dash=None, label=None, at=None, both=False, sw=1.6, label_color=None, lpos=0.5) -> None:
        """pts: list of (x, y). Orthogonal polylines are drawn as given. `at` = (x, y) to pin the label; else the middle of the longest segment."""
        mid = _slug(color)
        if mid not in self.markers:
            self.markers.add(mid)
        d = " ".join(("M" if i == 0 else "L") + f"{x},{y}" for i, (x, y) in enumerate(pts))
        da = f' stroke-dasharray="{dash}"' if dash else ""
        ms = f' marker-start="url(#m-{mid})"' if both else ""
        self.add(f'<path d="{d}" fill="none" stroke="{color}" stroke-width="{sw}"{da} marker-end="url(#m-{mid})"{ms} stroke-linejoin="round"/>')
        if label:
            if at is None:
                segs = [(abs(pts[i + 1][0] - pts[i][0]) + abs(pts[i + 1][1] - pts[i][1]), i) for i in range(len(pts) - 1)]
                _, i = max(segs)
                (x1, y1), (x2, y2) = pts[i], pts[i + 1]
                at = (x1 + (x2 - x1) * lpos, y1 + (y2 - y1) * lpos)
            self.pill(at[0], at[1], label, label_color or color)

    def link(self, a: dict, b: dict, color=C["sync"], via=None, **kw) -> None:
        """Connect two nodes (as returned by node()) with an orthogonal line. `via` is a list of intermediate waypoints, if any.
        Exits from the side of `a` that faces `b` and enters the facing side of `b`."""
        horizontal = abs(a["cx"] - b["cx"]) >= abs(a["cy"] - b["cy"]) and (a["r"] <= b["l"] or b["r"] <= a["l"])
        if horizontal:
            sx, ex = (a["r"], b["l"]) if a["cx"] < b["cx"] else (a["l"], b["r"])
            pts = [(sx, a["cy"])] + (via or []) + [(ex, b["cy"])]
        else:
            sy, ey = (a["b"], b["t"]) if a["cy"] < b["cy"] else (a["t"], b["b"])
            pts = [(a["cx"], sy)] + (via or []) + [(b["cx"], ey)]
        self.arrow(pts, color, **kw)

    # ---------- chrome ----------
    def _header(self) -> None:
        self.text(40, 46, self.title, 22, 700)
        if self.subtitle:
            self.text(40, 68, self.subtitle, 12.5, 400, MUTED)
        self.line(40, 80, self.w - 40, 80, LINE, 1)

    def legend(self, x, y, items, title="Legend", cols=1, col_w=250) -> None:
        rows = -(-len(items) // cols)
        h = 34 + rows * 22
        self.rect(x, y, col_w * cols + 16, h, fill="#fff", stroke=LINE, r=6)
        self.text(x + 14, y + 22, title, 11, 700, MUTED, spacing="0.6")
        for i, (kind, label, color, dash) in enumerate(items):
            cx = x + 14 + (i // rows) * col_w
            cy = y + 44 + (i % rows) * 22
            if kind == "line":
                self._legend_line(cx, cy, color, dash)
                self.text(cx + 40, cy + 4, label, 11)
            elif kind == "box":
                self.rect(cx, cy - 8, 28, 16, fill="#fff", stroke=color, sw=1.6, r=3, dash=dash)
                self.text(cx + 40, cy + 4, label, 11)

    def _legend_line(self, x, y, color, dash) -> None:
        mid = _slug(color)
        self.markers.add(mid)
        da = f' stroke-dasharray="{dash}"' if dash else ""
        self.add(f'<line x1="{x}" y1="{y}" x2="{x + 28}" y2="{y}" stroke="{color}" stroke-width="1.8"{da} marker-end="url(#m-{mid})"/>')

    # ---------- output ----------
    def svg(self) -> str:
        colors = {_slug(v): v for v in list(C.values()) + ["#64748b"]}
        marks = "".join(
            f'<marker id="m-{m}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7.5" markerHeight="7.5" orient="auto-start-reverse">'
            f'<path d="M0,0.5 L10,5 L0,9.5 z" fill="{colors.get(m, "#334155")}"/></marker>'
            for m in sorted(self.markers)
        )
        defs = (
            '<filter id="sh" x="-5%" y="-5%" width="110%" height="115%"><feDropShadow dx="0" dy="1" stdDeviation="1.2" flood-color="#0f172a" flood-opacity="0.10"/></filter>'
            + marks + "".join(self.icons.values())
        )
        return (
            f'<svg xmlns="http://www.w3.org/2000/svg" width="{self.w}" height="{self.h}" viewBox="0 0 {self.w} {self.h}" font-family="{FONT}">'
            f"<title>{escape(self.title)}</title><defs>{defs}</defs>"
            f'<rect width="{self.w}" height="{self.h}" fill="#ffffff"/>' + "".join(self.body) + "</svg>"
        )

    def save(self, path: pathlib.Path) -> None:
        path.write_text(self.svg())
