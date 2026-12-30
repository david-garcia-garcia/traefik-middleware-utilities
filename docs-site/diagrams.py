"""Draw the animated diagrams of the documentation as SVG files.

GitHub shows an SVG as an image, and its CSS animation plays there. The site
puts the same SVG in the page and adds a button per scene (javascripts/diagram.js).

Usage (from the repository root), after changing this file:

    python docs-site/diagrams.py

The site build fails when an SVG does not match this file.
"""

from __future__ import annotations

import json
import re
import textwrap
from collections.abc import Callable
from dataclasses import dataclass, field
from html import escape
from math import dist
from pathlib import Path

FOLDER = Path(__file__).resolve().parent.parent / "assets" / "diagrams"
SPEED = 430  # pixels per second
TRAIL = 60
FADE = 0.2

LIGHT = {
    "bg": "#f8fafc", "frame": "#ffffff", "border": "#cbd5e1", "node": "#ffffff", "text": "#0f172a", "muted": "#56637a",
    "edge": "#94a3b8", "on": "#ffffff", "main": "#0f766e", "plugin": "#ecfdf5", "log-bg": "#fff7e6",
    "ok": "#15803d", "bad": "#c62828", "log": "#b45309", "info": "#2563eb",
}
DARK = {
    "bg": "#111a22", "frame": "#17232d", "border": "#334656", "node": "#1f2e3a", "text": "#e6f1f5", "muted": "#a3b4c2",
    "edge": "#678093", "on": "#0c141a", "main": "#5eead4", "plugin": "#12302f", "log-bg": "#33291a",
    "ok": "#4ade80", "bad": "#f87171", "log": "#fbbf24", "info": "#93c5fd",
}


@dataclass
class Drawing:
    """What one SVG shows. """

    name: str
    key: str  # prefix of the ids and classes, so that two drawings can share a page
    size: tuple[int, int]
    title: str
    still: str  # caption when the reader asked for no motion
    frames: dict  # boxes around other boxes: x, y, width, height, title
    nodes: dict  # x, y, width, height, name, second line, kind
    edges: dict  # points, kind (request, call, log, decision), arrow at both ends
    labels: list  # x, y, anchor, kind, text
    steps: list  # the badge of these nodes goes below them
    scenes: Callable[[Film], None]
    wrap: int = 100  # characters in a line of the caption
    static: list[str] = field(default_factory=list)  # more elements, over the frames
    css: list[str] = field(default_factory=list)  # the rules those elements need

    @property
    def target(self) -> Path:
        return FOLDER / f"{self.name}.svg"

    def center(self, node: str) -> tuple[float, float]:
        x, y, w, h = self.nodes[node][:4]
        return x + w / 2, y + h / 2


def rounded(points: list, radius: float = 12) -> str:
    """The path of a polyline with rounded corners."""
    out = f"M{points[0][0]:g} {points[0][1]:g}"
    for a, corner, b in zip(points, points[1:], points[2:]):
        enter, leave = (tuple(c + (p - c) * radius / dist(q, corner) for p, c in zip(q, corner)) for q in (a, b))
        out += f"L{enter[0]:g} {enter[1]:g}Q{corner[0]:g} {corner[1]:g} {leave[0]:g} {leave[1]:g}"
    return out + f"L{points[-1][0]:g} {points[-1][1]:g}"

class Film:
    """Collects keyframes and the elements they move, on one time line."""

    def __init__(self, drawing: Drawing) -> None:
        self.drawing = drawing
        self.keyframes: list[tuple[str, list]] = []
        self.scenes: list[dict] = []
        self.under: list[str] = []
        self.over: list[str] = []
        self.top: list[str] = []
        self.now = 0.0

    def animate(self, frames: list) -> str:
        name = f"arch-{len(self.keyframes)}"
        self.keyframes.append((name, frames))
        return f"arch-anim {name}"

    def show(self, start: float, stop: float) -> str:
        return self.animate([
            (start, {"opacity": 0}), (start + FADE, {"opacity": 1}), (stop - FADE, {"opacity": 1}), (stop, {"opacity": 0}),
        ])

    def travel(self, points: list, color: str, start: float) -> float:
        """Send a dot with a trail along the points; return when it arrives."""
        marks = [0.0]
        for a, b in zip(points, points[1:]):
            marks.append(marks[-1] + dist(a, b))
        total = marks[-1]
        duration = max(total / SPEED, 0.35)
        stop = start + duration
        trail = min(TRAIL, total / 2)
        gone = stop + duration * trail / total
        dot = self.animate(
            [(start - 0.01, {"opacity": 0}), (start, {"opacity": 1}), (stop, {"opacity": 1}), (stop + 0.01, {"opacity": 0})]
            + [(start + duration * m / total, {"transform": f"translate({p[0]:g}px,{p[1]:g}px)"}) for p, m in zip(points, marks)]
        )
        tail = self.animate([
            (start - 0.01, {"opacity": 0}), (start, {"opacity": 0.5, "stroke-dashoffset": f"{trail:.0f}"}),
            (gone, {"opacity": 0.5, "stroke-dashoffset": f"{-total:.0f}"}), (gone + 0.01, {"opacity": 0}),
        ])
        self.under.append(
            f'<path class="arch-trail arch-{color} {tail}" d="{rounded(points)}" pathLength="{total:.0f}" '
            f'stroke-dasharray="{trail:.0f} {2 * total:.0f}"/>'
        )
        self.over.append(f'<circle class="arch-dot arch-{color} {dot}" r="6.5"/>')
        return stop

    def glow(self, node: str, color: str, start: float, stop: float) -> None:
        x, y, w, h = self.drawing.nodes[node][:4]
        self.over.append(
            f'<rect class="arch-glow arch-{color} {self.show(start, stop)}" x="{x}" y="{y}" width="{w}" height="{h}" rx="10"/>'
        )

    def badge(self, node: str, color: str, text: str, start: float, stop: float) -> None:
        """A label on the top edge of a node, such as the status the visitor gets."""
        w = 18 + 8 * len(text)
        x, y = self.drawing.center(node)[0], self.drawing.nodes[node][1]
        if node in self.drawing.steps:  # Below the node: above it is the title of the frame.
            y += self.drawing.nodes[node][3] + 29
        self.top.append(
            f'<g class="{self.show(start, stop)}"><rect class="arch-dot arch-{color}" x="{x - w / 2:g}" y="{y - 20}" width="{w}" height="24" rx="12"/>'
            f'<text class="arch-badge" x="{x:g}" y="{y - 3}">{escape(text)}</text></g>'
        )

class Scene:
    """One scene: every mark it leaves stays until the scene ends."""

    def __init__(self, film: Film, label: str, caption: str) -> None:
        self.film, self.label, self.caption = film, label, caption
        self.start, self.at = film.now, film.now + 0.5
        self.marks: list = []

    def __enter__(self) -> "Scene":
        return self

    def __exit__(self, *_: object) -> None:
        # Long enough to read the caption.
        stop = max(self.at + 1.6, self.start + 1.5 + len(self.caption) / 21)
        for n, (call, args, start) in enumerate(self.marks):
            # A new mark on a node replaces the one it had.
            following = [m[2] for m in self.marks[n + 1 :] if m[0] == call and m[1][0] == args[0]]
            call(*args, start, following[0] + FADE if following else stop)
        self.film.over.append(caption(self.film.drawing, self.caption, self.film.show(self.start, stop)))
        self.film.scenes.append({"label": self.label, "at": round(self.start, 2), "caption": self.caption})
        self.film.now = stop

    def glow(self, node: str, color: str) -> None:
        if any(m[0] == self.film.glow and m[1] == (node, color) for m in self.marks):
            return
        self.marks.append((self.film.glow, (node, color), self.at - 0.05))

    def badge(self, node: str, color: str, text: str) -> None:
        self.marks.append((self.film.badge, (node, color, text), self.at - 0.05))

    def go(self, edge: str, color: str, back: bool = False) -> None:
        points = self.film.drawing.edges[edge][0]
        self.at = self.film.travel(points[::-1] if back else points, color, self.at)

    def ask(self, edge: str, node: str, color: str, answer: str) -> None:
        """A call to a backend and its answer."""
        self.go(edge, color)
        self.glow(node, answer)
        self.at += 0.1
        self.go(edge, answer, back=True)

    def enter(self, until: str, color: str = "info", passed: str = "ok") -> None:
        """The request reaches the plugin and passes every check before `until`."""
        drawing = self.film.drawing
        self.at = self.film.travel([drawing.edges["enter"][0][0], drawing.center(drawing.steps[0])], color, self.at)
        for step in drawing.steps[: drawing.steps.index(until)]:
            self.glow(step, passed)
            self.walk(step, color)

    def walk(self, step: str, color: str) -> None:
        drawing = self.film.drawing
        following = drawing.steps[drawing.steps.index(step) + 1]
        self.at = self.film.travel([drawing.center(step), drawing.center(following)], color, self.at)

    def refuse(self, step: str, color: str, status: str) -> None:
        """The check at `step` answers the visitor itself."""
        self.glow(step, color)
        drawing = self.film.drawing
        self.at = self.film.travel([drawing.center(step), drawing.edges["enter"][0][0]], color, self.at + 0.15)
        self.badge("client", color, status)


def caption(drawing: Drawing, text: str, cls: str) -> str:
    width, height = drawing.size
    limit = drawing.wrap
    rows = textwrap.wrap(text, limit)
    while len(textwrap.wrap(text, limit - 1)) == len(rows):  # Lines of a similar length.
        limit -= 1
    rows = textwrap.wrap(text, limit)
    spans = "".join(f'<tspan x="{width / 2:g}" y="{height - 45 + 22 * n}">{escape(row)}</tspan>' for n, row in enumerate(rows))
    return f'<text class="arch-caption {cls}">{spans}</text>'

def style(film: Film) -> str:
    def palette(colors: dict) -> str:
        return ";".join(f"--a-{name}:{value}" for name, value in colors.items())

    rules = [
        f".arch{{{palette(LIGHT)};font-family:Inter,system-ui,-apple-system,'Segoe UI',sans-serif}}",
        f"@media (prefers-color-scheme:dark){{.arch{{{palette(DARK)}}}}}",
        # On the site the reader picks the scheme.
        f"[data-md-color-scheme=default] .arch{{{palette(LIGHT)}}}",
        f"[data-md-color-scheme=slate] .arch{{{palette(DARK)}}}",
        ".arch-bg{fill:var(--a-bg);stroke:var(--a-border)}",
        ".arch-frame{fill:var(--a-frame);stroke:var(--a-border);stroke-width:1.5}",
        ".arch-frame.arch-plugin{fill:var(--a-plugin);stroke:var(--a-main);stroke-width:2}",
        ".arch-title{fill:var(--a-muted);font-size:13px;font-weight:600}.arch-title.arch-plugin{fill:var(--a-main)}",
        ".arch-node{fill:var(--a-node);stroke:var(--a-edge);stroke-width:1.5}",
        ".arch-node.arch-log{fill:var(--a-log-bg);stroke:var(--a-log);stroke-width:2}",
        ".arch-name{fill:var(--a-text);font-size:14.5px;font-weight:600;text-anchor:middle}",
        ".arch-sub{fill:var(--a-muted);font-size:12px;text-anchor:middle}",
        ".arch-edge{fill:none;stroke:var(--a-edge);stroke-width:1.8}",
        ".arch-edge.arch-call{stroke-dasharray:5 4}",
        ".arch-edge.arch-log{stroke:var(--a-log);stroke-width:2.4;stroke-dasharray:1 6;stroke-linecap:round}",
        ".arch-edge.arch-decision{stroke:var(--a-bad);stroke-width:2}",
        ".arch-label{fill:var(--a-muted);font-size:12.5px}",
        ".arch-label.arch-log{fill:var(--a-log);font-weight:600}.arch-label.arch-decision{fill:var(--a-bad);font-weight:600}",
        ".arch-head-edge{fill:var(--a-edge)}.arch-head-log{fill:var(--a-log)}.arch-head-decision{fill:var(--a-bad)}",
        ".arch-slot{fill:var(--a-node);stroke:var(--a-bad);stroke-width:1.2}",
        ".arch-badge{fill:var(--a-on);font-size:13px;font-weight:700;text-anchor:middle}",
        ".arch-caption{fill:var(--a-text);font-size:17px;font-weight:600;text-anchor:middle}",
        ".arch-glow{fill-opacity:.13;stroke-width:3}.arch-trail{fill:none;stroke-width:6;stroke-linecap:round}",
    ]
    for color in ("ok", "bad", "log", "info"):
        rules.append(
            f".arch-glow.arch-{color},.arch-dot.arch-{color}{{fill:var(--a-{color})}}"
            f".arch-glow.arch-{color},.arch-trail.arch-{color}{{stroke:var(--a-{color})}}"
        )
    rules += [
        f".arch-anim{{opacity:0;animation:{film.now:.2f}s linear infinite}}.arch-still{{opacity:0}}",
        "@media (prefers-reduced-motion:reduce){.arch .arch-anim{animation:none}.arch-still{opacity:1}}",
    ]
    rules += film.drawing.css
    for name, frames in film.keyframes:
        merged: dict[float, dict] = {0: {"opacity": 0}}
        for time, properties in frames:
            merged.setdefault(round(100 * max(time, 0) / film.now, 3), {}).update(properties)
        body = "".join(f"{at:g}%{{{';'.join(f'{k}:{v}' for k, v in merged[at].items())}}}" for at in sorted(merged))
        rules.append(f".arch .{name}{{animation-name:{name}}}@keyframes {name}{{{body}100%{{opacity:0}}}}")
    return "\n".join(rules)

def draw(drawing: Drawing) -> str:
    film = Film(drawing)
    drawing.scenes(film)
    width, height = drawing.size
    frames, edges, nodes = [], [], []
    for name, (x, y, w, h, title) in drawing.frames.items():
        extra = " arch-plugin" if name.startswith("plugin") else ""
        frames.append(f'<rect class="arch-frame{extra}" x="{x}" y="{y}" width="{w}" height="{h}" rx="14"/>')
        frames.append(f'<text class="arch-title{extra}" x="{x + 16}" y="{y + 22}">{title}</text>')
    for points, kind, both in drawing.edges.values():
        head = kind if kind in ("log", "decision") else "edge"
        start = f' marker-start="url(#arch-{head})"' if both else ""
        edges.append(f'<path class="arch-edge arch-{kind}" d="{rounded(points)}"{start} marker-end="url(#arch-{head})"/>')
    for x, y, anchor, kind, text in drawing.labels:
        extra = f" arch-{kind}" if kind else ""
        edges.append(f'<text class="arch-label{extra}" x="{x}" y="{y}" text-anchor="{anchor}">{text}</text>')
    for x, y, w, h, name, sub, kind in drawing.nodes.values():
        extra = " arch-log" if kind == "log" else ""
        nodes.append(f'<rect class="arch-node{extra}" x="{x}" y="{y}" width="{w}" height="{h}" rx="10"/>')
        nodes.append(f'<text class="arch-name" x="{x + w / 2:g}" y="{y + h / 2 - 3:g}">{name}</text>')
        nodes.append(f'<text class="arch-sub" x="{x + w / 2:g}" y="{y + h / 2 + 14:g}">{sub}</text>')
    markers = "".join(
        f'<marker id="arch-{head}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" markerUnits="userSpaceOnUse" '
        f'orient="auto-start-reverse"><path class="arch-head-{head}" d="M0 0L10 5L0 10z"/></marker>'
        for head in ("edge", "log", "decision")
    )
    data = escape(json.dumps(film.scenes, ensure_ascii=False, separators=(",", ":")))
    svg = "\n".join([
        f'<svg class="arch" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" width="{width}" height="{height}" role="img" aria-labelledby="arch-t arch-d" data-scenes="{data}">',
        f'<title id="arch-t">{drawing.title}</title>',
        f'<desc id="arch-d">{escape(" ".join(scene["caption"] for scene in film.scenes))}</desc>',
        f"<style>\n{style(film)}\n</style>",
        f"<defs>{markers}</defs>",
        f'<rect class="arch-bg" x="0.5" y="0.5" width="{width - 1}" height="{height - 1}" rx="14"/>',
        *frames, *edges, *drawing.static, *film.under, *nodes, *film.over, *film.top, caption(drawing, drawing.still, "arch-still"),
        "</svg>",
    ]) + "\n"
    return re.sub(r"\barch\b", drawing.key, svg)

def request_scenes(film: Film) -> None:
    exit_ = film.drawing.edges["leave"][0][-1]

    def cached(s: Scene) -> None:
        """Everything up to the rate limit, with Redis working."""
        s.enter("cache")
        s.ask("cache-redis", "redis", "info", "ok")
        s.glow("cache", "ok")
        s.walk("cache", "info")
        s.ask("limit-redis", "redis", "info", "ok")

    def leave(s: Scene, step: str) -> None:
        s.at = film.travel([film.drawing.center(step), exit_], "ok", s.at)
        s.glow("app", "ok")
        s.badge("app", "ok", "200")

    with Scene(film, "Admitted", "The middleware checks the address, reads what it already knows about it, counts the request and asks whether the backend is healthy.") as s:
        cached(s)
        s.glow("limit", "ok")
        s.walk("limit", "info")
        s.glow("backoff", "ok")
        leave(s, "backoff")

    with Scene(film, "Known address", "iplookup finds the address in a range you labelled, such as your monitoring. Your middleware can skip everything else.") as s:
        s.enter("trusted")
        s.glow("trusted", "ok")
        s.badge("trusted", "ok", "monitoring")
        s.at += 0.4
        leave(s, "trusted")

    with Scene(film, "Over the limit", "The counter lives in Redis, so every Traefik instance sees the same one. Over the limit, your middleware answers 429 itself.") as s:
        cached(s)
        s.refuse("limit", "bad", "429")

    with Scene(film, "Backend down", "After several failures the gate stops forwarding for a while, and the backend gets time to recover.") as s:
        cached(s)
        s.glow("limit", "ok")
        s.walk("limit", "info")
        s.refuse("backoff", "bad", "503")

    with Scene(film, "Redis down", "The layered cache answers from local memory and the buffered counter keeps a limit per instance. The request still goes through.") as s:
        s.enter("cache")
        s.ask("cache-redis", "redis", "info", "bad")
        s.badge("redis", "bad", "down")
        s.glow("cache", "log")
        s.badge("cache", "log", "local copy")
        s.at += 0.3
        s.walk("cache", "info")
        s.glow("limit", "log")
        s.badge("limit", "log", "own count")
        s.at += 0.3
        s.walk("limit", "info")
        s.glow("backoff", "ok")
        leave(s, "backoff")


REQUEST = Drawing(
    name="request",
    key="req",
    size=(1120, 500),
    title="A request through a middleware built with these packages",
    still="Your middleware decides what to check and in which order. The packages do the work, and simpleredis talks to Redis for them.",
    frames={
        "traefik": (205, 60, 715, 196, "Traefik"),
        "plugin": (221, 94, 683, 146, "Your middleware, with the packages you choose"),
    },
    nodes={
        "client": (20, 138, 140, 56, "Client", "browser, API or bot", ""),
        "trusted": (238, 140, 150, 52, "Known address?", "iplookup", ""),
        "cache": (405, 140, 150, 52, "Cached answer", "layeredcache", ""),
        "limit": (572, 140, 150, 52, "Rate limit", "windowcounter", ""),
        "backoff": (739, 140, 150, 52, "Backend healthy?", "backendbackoff", ""),
        "app": (965, 138, 135, 56, "Backend", "your service", ""),
        "redis": (405, 326, 317, 56, "Redis, Dragonfly or Valkey", "through simpleredis", ""),
    },
    edges={
        "enter": ([(160, 166), (238, 166)], "request", False),
        "s1": ([(388, 166), (405, 166)], "request", False),
        "s2": ([(555, 166), (572, 166)], "request", False),
        "s3": ([(722, 166), (739, 166)], "request", False),
        "leave": ([(889, 166), (965, 166)], "request", False),
        "cache-redis": ([(480, 192), (480, 326)], "call", True),
        "limit-redis": ([(647, 192), (647, 326)], "call", True),
    },
    labels=[
        (472, 292, "end", "", "shared answers"),
        (655, 292, "start", "", "shared counters"),
    ],
    steps=["trusted", "cache", "limit", "backoff"],
    scenes=request_scenes,
)


def reload_scenes(film: Film) -> None:
    def first(s: Scene) -> None:
        s.go("load-old", "info")
        s.glow("old", "ok")
        s.go("open-old", "info")

    with Scene(film, "First start", "Traefik calls New, and your middleware opens a key. Nothing is stored for it yet, so the value is created once.") as s:
        first(s)
        s.glow("value", "ok")
        s.badge("value", "ok", "created")
        s.at += 0.3
        s.ask("connect", "redis", "info", "ok")

    with Scene(film, "Reload", "Traefik cancels the old configuration and calls New again. The value goes to sleep, the new middleware opens the same key, and it wakes up.") as s:
        s.glow("old", "log")
        s.badge("old", "log", "canceled")
        s.at += 0.4
        s.glow("value", "log")
        s.badge("value", "log", "asleep")
        s.at += 0.5
        s.go("load-new", "info")
        s.glow("new", "ok")
        s.go("open-new", "info")
        s.glow("value", "ok")
        s.badge("value", "ok", "awake, same value")

    with Scene(film, "Two routes", "Two middlewares that open the same key share one value: one connection pool and one set of counters.") as s:
        first(s)
        s.glow("value", "ok")
        s.badge("value", "ok", "created")
        s.go("load-new", "info")
        s.glow("new", "ok")
        s.go("open-new", "info")
        s.badge("value", "ok", "shared")

    with Scene(film, "Removed", "The middleware is gone and nobody opens the key again. When the grace period ends, 10 seconds by default, the value is closed.") as s:
        s.glow("old", "log")
        s.badge("old", "log", "canceled")
        s.at += 0.4
        s.glow("value", "log")
        s.badge("value", "log", "asleep")
        s.at += 1.6
        s.glow("value", "bad")
        s.badge("value", "bad", "closed")


RELOAD = Drawing(
    name="reload",
    key="rel",
    size=(1120, 440),
    title="How a value survives a Traefik reload",
    still="Every New opens the same key and gets the same value. The value is closed only when nobody has used it for the grace period.",
    frames={"plugin": (290, 60, 520, 296, "Your plugin, inside Traefik")},
    nodes={
        "traefik": (20, 180, 190, 56, "Traefik", "calls New on every reload", ""),
        "old": (315, 119, 190, 56, "Middleware", "first configuration", ""),
        "new": (315, 263, 190, 56, "Middleware", "next one, or another route", ""),
        "value": (585, 180, 200, 56, "Value stored for the key", "client, counter, cache", ""),
        "redis": (900, 180, 190, 56, "Redis", "if the value uses it", ""),
    },
    edges={
        "load-old": ([(210, 200), (250, 200), (250, 147), (315, 147)], "request", False),
        "load-new": ([(210, 216), (250, 216), (250, 291), (315, 291)], "request", False),
        "open-old": ([(505, 147), (545, 147), (545, 198), (585, 198)], "call", True),
        "open-new": ([(505, 291), (545, 291), (545, 218), (585, 218)], "call", True),
        "connect": ([(785, 208), (900, 208)], "call", True),
    },
    labels=[(585, 262, "start", "", "OpenTyped(ctx, table, key, …)")],
    steps=[],
    scenes=reload_scenes,
)


def limiter_scenes(film: Film) -> None:
    def denied(s: Scene, instance: str) -> None:
        s.go(f"enter-{instance}", "info")
        s.go(f"enter-{instance}", "bad", back=True)

    with Scene(film, "Exact", "windowcounter with sync_rate 0 counts every request in Redis before deciding. Exact across instances, one round trip per request.") as s:
        for n, instance in enumerate(("a", "b", "a"), 1):
            s.go(f"enter-{instance}", "info")
            s.go(f"sync-{instance}", "info")
            s.glow("redis", "ok")
            s.badge("redis", "ok", str(n))
            s.go(f"sync-{instance}", "ok", back=True)
            s.glow(instance, "ok")

    with Scene(film, "Buffered", "With a positive sync_rate each instance counts in memory and sends the total at every interval. Almost no waiting, slightly approximate.") as s:
        for n in range(1, 4):
            s.go("enter-a", "info")
            s.badge("a", "info", f"+{n}")
        for n in range(1, 3):
            s.go("enter-b", "info")
            s.badge("b", "info", f"+{n}")
        s.at += 0.3
        start = s.at
        s.go("sync-a", "ok")
        s.at = start
        s.go("sync-b", "ok")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "5")

    with Scene(film, "Redis down, buffered", "While Redis is down the buffered counter keeps this instance's own limit, without an error. The hits not sent yet are kept for later.") as s:
        s.glow("redis", "bad")
        s.badge("redis", "bad", "down")
        s.go("enter-a", "info")
        s.go("sync-a", "bad")
        s.at += 0.2
        s.glow("a", "log")
        s.badge("a", "log", "own limit")
        s.go("enter-b", "info")
        s.glow("b", "log")
        s.badge("b", "log", "own limit")

    with Scene(film, "In memory", "tokenbucket.NewMemory never calls Redis. Every instance has its own bucket, so two instances admit up to twice the rate.") as s:
        s.badge("redis", "info", "not used")
        for instance in ("a", "b"):
            s.go(f"enter-{instance}", "info")
            s.glow(instance, "ok")
            s.badge(instance, "ok", "1 token left")
            s.at += 0.2
            s.go(f"enter-{instance}", "info")
            s.badge(instance, "ok", "0 tokens left")
            s.at += 0.2
            denied(s, instance)
            s.glow(instance, "bad")
            s.badge(instance, "bad", "429")


LIMITERS = Drawing(
    name="limiters",
    key="lim",
    size=(1120, 450),
    title="Where each rate limiter keeps its count",
    still="A count in Redis is shared by every Traefik instance. A count in memory is faster, and each instance has its own.",
    frames={},
    nodes={
        "a": (300, 80, 220, 56, "Traefik A", "with your middleware", ""),
        "b": (300, 260, 220, 56, "Traefik B", "with your middleware", ""),
        "redis": (850, 170, 210, 56, "Redis", "the shared count", ""),
    },
    edges={
        "enter-a": ([(60, 108), (300, 108)], "request", False),
        "enter-b": ([(60, 288), (300, 288)], "request", False),
        "sync-a": ([(520, 108), (680, 108), (680, 188), (850, 188)], "call", True),
        "sync-b": ([(520, 288), (680, 288), (680, 208), (850, 208)], "call", True),
    },
    labels=[(60, 98, "start", "", "requests"), (60, 278, "start", "", "requests")],
    steps=[],
    scenes=limiter_scenes,
)


def cache_scenes(film: Film) -> None:
    def miss(s: Scene, instance: str) -> None:
        s.go(f"enter-{instance}", "info")
        s.go(f"local-{instance}", "info")
        s.glow(f"local-{instance}", "log")
        s.badge(f"local-{instance}", "log", "miss")
        s.at += 0.2

    with Scene(film, "First request", "Neither layer has the key: Get says it was not found, your middleware computes the value, and Set stores it in both layers.") as s:
        miss(s, "a")
        s.go("redis-a", "info")
        s.glow("redis", "log")
        s.badge("redis", "log", "miss")
        s.at += 0.2
        s.go("redis-a", "log", back=True)
        s.go("local-a", "log", back=True)
        s.glow("mw-a", "ok")
        s.badge("mw-a", "ok", "computes it")
        s.at += 0.5
        s.go("local-a", "ok")
        s.glow("local-a", "ok")
        s.badge("local-a", "ok", "stored")
        s.go("redis-a", "ok")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "stored")

    with Scene(film, "Next requests", "For the next LocalTTL the value comes from memory, with no network call.") as s:
        for _ in range(3):
            s.go("enter-a", "info")
            s.go("local-a", "info")
            s.go("local-a", "ok", back=True)
        s.glow("local-a", "ok")
        s.badge("local-a", "ok", "hit")
        s.glow("mw-a", "ok")

    with Scene(film, "Another instance", "A second Traefik finds the value in Redis and keeps its own local copy. It does not compute it again.") as s:
        miss(s, "b")
        s.go("redis-b", "info")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "hit")
        s.go("redis-b", "ok", back=True)
        s.glow("local-b", "ok")
        s.badge("local-b", "ok", "stored")
        s.glow("mw-b", "ok")

    with Scene(film, "A change elsewhere", "B stores a new value. Nobody tells A, which can serve its old copy for up to LocalTTL. Choose LocalTTL with that in mind.") as s:
        s.badge("local-a", "log", "old value")
        s.badge("mw-b", "ok", "new value")
        s.glow("mw-b", "ok")
        s.at += 0.4
        s.go("local-b", "ok")
        s.glow("local-b", "ok")
        s.go("redis-b", "ok")
        s.glow("redis", "ok")
        s.badge("redis", "ok", "new value")
        s.go("enter-a", "info")
        s.go("local-a", "info")
        s.glow("local-a", "log")
        s.go("local-a", "log", back=True)
        s.glow("mw-a", "log")

    with Scene(film, "Redis down", "Local keys are still served. After repeated failures the cache stops calling Redis, and tries one call at a time until it answers.") as s:
        s.glow("redis", "bad")
        s.badge("redis", "bad", "down")
        s.go("enter-a", "info")
        s.go("local-a", "info")
        s.glow("local-a", "ok")
        s.badge("local-a", "ok", "hit")
        s.go("local-a", "ok", back=True)
        s.glow("mw-a", "ok")
        miss(s, "b")
        s.badge("local-b", "bad", "ErrBackoff")
        s.go("local-b", "bad", back=True)
        s.glow("mw-b", "log")
        s.badge("mw-b", "log", "computes it")


CACHE = Drawing(
    name="layered-cache",
    key="lca",
    size=(1120, 460),
    title="How the layered cache reads local memory, then Redis",
    still="Local memory first, then Redis. A value is kept locally for LocalTTL and in Redis for RedisTTL.",
    frames={
        "plugin-a": (190, 50, 430, 124, "Traefik A"),
        "plugin-b": (190, 230, 430, 124, "Traefik B"),
    },
    nodes={
        "mw-a": (210, 98, 160, 56, "Your middleware", "calls Get and Set", ""),
        "local-a": (440, 98, 160, 56, "Local layer", "LRU, for LocalTTL", ""),
        "mw-b": (210, 278, 160, 56, "Your middleware", "calls Get and Set", ""),
        "local-b": (440, 278, 160, 56, "Local layer", "LRU, for LocalTTL", ""),
        "redis": (850, 174, 200, 56, "Redis", "shared, for RedisTTL", ""),
    },
    edges={
        "enter-a": ([(40, 126), (210, 126)], "request", False),
        "enter-b": ([(40, 306), (210, 306)], "request", False),
        "local-a": ([(370, 126), (440, 126)], "call", True),
        "local-b": ([(370, 306), (440, 306)], "call", True),
        "redis-a": ([(600, 126), (950, 126), (950, 174)], "call", True),
        "redis-b": ([(600, 306), (950, 306), (950, 230)], "call", True),
    },
    labels=[
        (40, 116, "start", "", "requests"),
        (40, 296, "start", "", "requests"),
        (780, 116, "middle", "", "only when it is not in memory"),
        (780, 326, "middle", "", "only when it is not in memory"),
    ],
    steps=[],
    scenes=cache_scenes,
)


def backoff_scenes(film: Film) -> None:
    with Scene(film, "Healthy", "The gate is closed: every request goes to the backend, and your middleware reports whether it worked.") as s:
        s.glow("closed", "ok")
        for _ in range(2):
            s.go("ask", "info")
            s.ask("healthy", "backend", "info", "ok")
            s.go("ask", "ok", back=True)
        s.badge("middleware", "ok", "200")

    with Scene(film, "Trips", "A backend that only fails trips the gate after 5 failures by default. Occasional failures between successes do not.") as s:
        s.glow("closed", "ok")
        for n in range(4, 6):
            s.go("ask", "info")
            s.ask("healthy", "backend", "info", "bad")
            s.badge("closed", "bad", f"{n} failures")
        s.go("trip", "bad")
        s.glow("open", "bad")
        s.badge("open", "bad", "wait 1 s")

    with Scene(film, "Waiting", "While it is open, Allow refuses and says how long to wait. Your middleware answers at once, and the backend gets no traffic.") as s:
        s.glow("open", "bad")
        s.badge("open", "bad", "wait 1 s")
        for _ in range(2):
            s.go("ask", "info")
            s.go("ask", "bad", back=True)
        s.badge("middleware", "bad", "503")
        s.badge("backend", "info", "no traffic")

    with Scene(film, "Probe fails", "After the wait, one request is let through as a probe. If it fails, the gate opens again for twice as long, up to 10 seconds.") as s:
        s.badge("open", "log", "wait is over")
        s.at += 0.5
        s.go("cool", "info")
        s.glow("half", "log")
        s.ask("probe", "backend", "info", "bad")
        s.go("fail", "bad")
        s.glow("open", "bad")
        s.badge("open", "bad", "wait 2 s")

    with Scene(film, "Recovers", "If the probe works, the gate closes and all the traffic comes back.") as s:
        s.badge("open", "log", "wait is over")
        s.at += 0.5
        s.go("cool", "info")
        s.glow("half", "log")
        s.ask("probe", "backend", "info", "ok")
        s.go("recover", "ok")
        s.glow("closed", "ok")
        s.go("ask", "info")
        s.ask("healthy", "backend", "info", "ok")


BACKOFF = Drawing(
    name="backoff",
    key="bko",
    size=(1120, 420),
    title="How the backoff gate protects a failing backend",
    still="Closed: requests go through. Open: they are refused for a while. Half-open: one probe decides what comes next.",
    frames={"gate": (240, 90, 620, 240, "Gate")},
    nodes={
        "middleware": (20, 142, 160, 56, "Your middleware", "Allow, then Report", ""),
        "closed": (265, 142, 160, 56, "Closed", "requests go through", ""),
        "open": (470, 142, 160, 56, "Open", "requests are refused", ""),
        "half": (675, 142, 160, 56, "Half-open", "one probe", ""),
        "backend": (935, 142, 165, 56, "Backend", "your service", ""),
    },
    edges={
        "ask": ([(180, 170), (265, 170)], "call", True),
        "healthy": ([(345, 142), (345, 48), (1017, 48), (1017, 142)], "call", True),
        "probe": ([(835, 170), (935, 170)], "call", True),
        "trip": ([(425, 170), (470, 170)], "decision", False),
        "cool": ([(630, 170), (675, 170)], "request", False),
        "fail": ([(735, 198), (735, 242), (550, 242), (550, 198)], "decision", False),
        "recover": ([(775, 198), (775, 290), (345, 290), (345, 198)], "request", False),
    },
    labels=[
        (642, 236, "middle", "decision", "the probe fails"),
        (560, 310, "middle", "", "the probe works"),
        (680, 38, "middle", "", "while the backend is healthy"),
    ],
    steps=[],
    scenes=backoff_scenes,
)

DRAWINGS = [REQUEST, RELOAD, LIMITERS, CACHE, BACKOFF]


def outdated() -> list[str]:
    """The SVG files that are missing or do not match this script."""
    return [d.target.name for d in DRAWINGS if not d.target.exists() or d.target.read_text(encoding="utf-8") != draw(d)]


if __name__ == "__main__":
    FOLDER.mkdir(parents=True, exist_ok=True)
    for drawing in DRAWINGS:
        drawing.target.write_text(draw(drawing), encoding="utf-8", newline="\n")
        print(drawing.target.name)
