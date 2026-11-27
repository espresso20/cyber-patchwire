"""Every styled output goes through this module. Standard library only.

Plain mode (stdout not a TTY, NO_COLOR set, or --no-color) turns every escape
into an empty string and every box or glyph into ASCII, so the text can be
asserted in tests and piped without junk.
"""

import os
import re
import select as selectmod
import shutil
import sys
import termios
import threading
import tty
from contextlib import contextmanager
from datetime import datetime

MAX_WIDTH = 100
MIN_WIDTH = 40
ANSI_RE = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]")
SPINNER_FRAMES = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

# None means automatic (NO_COLOR or a non-TTY stdout). True or False forces it.
_override = {"plain": None}


def set_plain(value):
    """Force plain mode on or off. None returns to automatic detection."""
    _override["plain"] = value


def is_plain():
    if _override["plain"] is not None:
        return _override["plain"]
    if "NO_COLOR" in os.environ:
        return True
    return not sys.stdout.isatty()


class Palette:
    """Escape codes by name. Every attribute is "" in plain mode."""

    _CODES = {
        "primary": "\x1b[38;5;226m",  # yellow
        "accent": "\x1b[38;5;51m",  # cyan
        "error": "\x1b[38;5;197m",  # red
        "ok": "\x1b[38;5;48m",  # green
        "warn": "\x1b[38;5;214m",  # amber
        "dim": "\x1b[38;5;244m",
        "bold": "\x1b[1m",
        "reverse": "\x1b[7m",
        "reset": "\x1b[0m",
    }

    def __getattr__(self, name):
        if name.startswith("_") or name not in self._CODES:
            raise AttributeError(name)
        return "" if is_plain() else self._CODES[name]


PALETTE = Palette()

# Border colour per panel style.
_STYLE_COLOUR = {"primary": "primary", "accent": "accent", "ok": "ok", "warn": "warn", "fail": "error", "dim": "dim"}
_BADGES = {
    "ok": ("[ OK ]", "ok"),
    "warn": ("[WARN]", "warn"),
    "fail": ("[FAIL]", "error"),
    "info": ("[INFO]", "accent"),
}


def visible_len(text):
    return len(ANSI_RE.sub("", text))


def _ellipsis():
    return "..." if is_plain() else "…"


def term_width():
    """Usable width: the terminal width, clamped to 40..100 columns."""
    cols = shutil.get_terminal_size((80, 24)).columns
    return max(MIN_WIDTH, min(cols, MAX_WIDTH))


def _paint(text, colour):
    if not colour or is_plain():
        return text
    return getattr(PALETTE, colour) + text + PALETTE.reset


def badge(level):
    """[ OK ] green, [WARN] amber, [FAIL] red, [INFO] cyan."""
    if level not in _BADGES:
        raise ValueError(f"unknown badge level: {level}")
    text, colour = _BADGES[level]
    return _paint(text, colour)


def _fit(text, width):
    """Return text unchanged if it fits in width columns, else cut it and end with an ellipsis."""
    if visible_len(text) <= width:
        return text
    plain_text = ANSI_RE.sub("", text)
    ell = _ellipsis()
    if width <= len(ell):
        return plain_text[:width]
    return plain_text[: width - len(ell)] + ell


def _column_widths(headers, rows, available):
    natural = [max([len(h)] + [visible_len(r[i]) for r in rows if i < len(r)]) for i, h in enumerate(headers)]
    gaps = 2 * (len(headers) - 1)
    widths = list(natural)
    while sum(widths) + gaps > available and max(widths) > 4:
        widest = widths.index(max(widths))
        widths[widest] -= 1
    return widths


def table(headers, rows, width=None):
    """Aligned columns. Columns shrink, widest first, and cut with an ellipsis to fit."""
    width = term_width() if width is None else width
    rows = [[str(c) for c in r] for r in rows]
    widths = _column_widths(headers, rows, width)

    def line(cells):
        parts = []
        for i, cell in enumerate(cells):
            text = _fit(cell, widths[i])
            parts.append(text + " " * max(0, widths[i] - visible_len(text)))
        return "  ".join(parts).rstrip()

    out = [_paint(line(headers), "primary")]
    out.append(_paint("  ".join("-" * w for w in widths), "dim"))
    out += [line(r) for r in rows]
    return "\n".join(out)


def _wrap(text, inner):
    if not text:
        return [""]
    out = []
    while len(text) > inner:
        cut = text.rfind(" ", 0, inner + 1)
        if cut <= 0:
            cut = inner
        out.append(text[:cut].rstrip())
        text = text[cut:].lstrip()
    out.append(text)
    return out


def panel(title, lines, style="primary"):
    """Box-drawn panel with the title in the top border. Plain mode uses + - |."""
    plain = is_plain()
    if plain:
        tl, tr, bl, br, h, v = "+", "+", "+", "+", "-", "|"
    else:
        tl, tr, bl, br, h, v = "╭", "╮", "╰", "╯", "─", "│"
    colour = _STYLE_COLOUR.get(style, "primary")
    max_inner = term_width() - 4
    content = []
    for line in lines:
        content += _wrap(str(line), max_inner)
    inner = max([len(c) for c in content] + [len(title) + 2 if title else 0, 20])
    inner = min(inner, max_inner)
    if title:
        top_fill = h * (inner - len(title) - 1)
        top = f"{tl}{h} {title} {top_fill}{tr}"
    else:
        top = f"{tl}{h * (inner + 2)}{tr}"
    out = [_paint(top, colour)]
    for c in content:
        body = _fit(c, inner)
        body = body + " " * (inner - visible_len(body))
        out.append(_paint(v, colour) + " " + body + " " + _paint(v, colour))
    out.append(_paint(f"{bl}{h * (inner + 2)}{br}", colour))
    return "\n".join(out)


def status_bar(info):
    """One row in a box: GAME, REDSCRIPT, MODS, BUILD, CACHE. Each value coloured by state.

    info keys: game_version, redscript_version, mods_enabled, mods_total,
    build_result, build_time (ISO string or None), cache_kind (as cache.cache_state).
    """
    sep = " | " if is_plain() else " │ "
    fields = []

    game = info.get("game_version")
    fields.append(("GAME", game or "unknown", "ok" if game else "warn"))

    rs = info.get("redscript_version")
    fields.append(("REDSCRIPT", rs or "unknown", "ok" if rs else "warn"))

    total = info.get("mods_total", 0)
    enabled = info.get("mods_enabled", 0)
    fields.append(("MODS", f"{enabled}/{total}", "ok"))

    result = info.get("build_result")
    if not result:
        fields.append(("BUILD", "none", "warn"))
    else:
        when = _short_time(info.get("build_time"))
        text = result.upper() + (f" {when}" if when else "")
        state = {"ok": "ok", "failed": "fail"}.get(result, "warn")
        fields.append(("BUILD", text, state))

    cache_kind = info.get("cache_kind") or "unknown"
    cache_label, cache_state = {
        "stock": ("stock", "ok"),
        "last build": ("built", "ok"),
        "missing": ("missing", "fail"),
    }.get(cache_kind, (cache_kind, "warn"))
    fields.append(("CACHE", cache_label, cache_state))

    cells = []
    for label, value, state in fields:
        cells.append(_paint(label, "dim") + " " + _paint(value, _STYLE_COLOUR[state]))
    row = sep.join(cells)
    plain_row = sep.join(f"{label} {value}" for label, value, _ in fields)
    inner = len(plain_row)
    if is_plain():
        return panel("", [plain_row], "dim")
    edge = "│"
    top = "╭" + "─" * (inner + 2) + "╮"
    bottom = "╰" + "─" * (inner + 2) + "╯"
    return "\n".join([
        _paint(top, "dim"),
        _paint(edge, "dim") + " " + row + " " + _paint(edge, "dim"),
        _paint(bottom, "dim"),
    ])


def _short_time(stamp):
    if not stamp:
        return ""
    try:
        return datetime.fromisoformat(stamp).strftime("%H:%M")
    except ValueError:
        return stamp


def parse_redscript_version(text):
    """Version from the last 'Running REDscript X.Y.Z' line in a build log, or None."""
    found = None
    for match in re.finditer(r"Running REDscript (\d+\.\d+\.\d+)", text):
        found = match.group(1)
    return found


def redscript_version(logs_dir):
    """Newest build log that names a REDscript version. None if there is none."""
    if not logs_dir.is_dir():
        return None
    for log in sorted(logs_dir.glob("build-*.log"), reverse=True):
        try:
            version = parse_redscript_version(log.read_text(encoding="utf-8", errors="replace"))
        except OSError:
            continue
        if version:
            return version
    return None


def banner():
    """Hand-drawn CP2077 logotype in yellow, then the dim subtitle. One line in plain mode."""
    if is_plain():
        return "CP2077 MOD SYSTEM"
    glyphs = {
        "C": [" ███", "█   ", "█   ", "█   ", " ███"],
        "P": ["███ ", "█  █", "███ ", "█   ", "█   "],
        "2": ["███ ", "   █", " ██ ", "█   ", "████"],
        "0": [" ██ ", "█  █", "█  █", "█  █", " ██ "],
        "7": ["████", "   █", "  █ ", " █  ", " █  "],
    }
    rows = ["", "", "", "", ""]
    for ch in "CP2077":
        for i in range(5):
            rows[i] += glyphs[ch][i] + " "
    lines = [PALETTE.primary + r.rstrip() + PALETTE.reset for r in rows]
    lines.append(PALETTE.dim + "MOD SYSTEM // macOS" + PALETTE.reset)
    return "\n".join(lines)


@contextmanager
def spinner(label, stream=None):
    """Braille spinner on a background thread while the block runs. Nothing in plain mode."""
    if is_plain():
        yield
        return
    out = stream or sys.stdout
    stop = threading.Event()

    def run():
        i = 0
        while not stop.is_set():
            frame = SPINNER_FRAMES[i % len(SPINNER_FRAMES)]
            out.write(f"\r{PALETTE.accent}{frame}{PALETTE.reset} {label}")
            out.flush()
            i += 1
            stop.wait(0.08)

    thread = threading.Thread(target=run, daemon=True)
    thread.start()
    try:
        yield
    finally:
        stop.set()
        thread.join()
        out.write("\r\x1b[K")
        out.flush()


def confirm(prompt, input_fn=input):
    """Ask a yes/no question. Only y or yes counts as yes."""
    answer = input_fn(f"{prompt} {_paint('[y/N]', 'primary')} ")
    return answer.strip().lower() in ("y", "yes")


def _read_key(fd):
    ch = os.read(fd, 1)
    if ch == b"\x1b":
        ready, _, _ = selectmod.select([fd], [], [], 0.05)
        if not ready:
            return "esc"
        seq = os.read(fd, 2)
        return {b"[A": "up", b"[B": "down", b"OA": "up", b"OB": "down"}.get(seq, "other")
    if ch in (b"\r", b"\n"):
        return "enter"
    if ch == b" ":
        return "space"
    if ch == b"\x7f":
        return "other"
    return ch.decode("utf-8", "replace").lower()


def _select_fallback(title, items, hotkeys, input_fn, out):
    """Numbered prompt used when stdin is not a TTY. Same keys as the arrow menu."""
    valid = {key for key, _ in items} | set(hotkeys)
    while True:
        out.write("\n" + _paint(title, "primary") + "\n")
        for key, label in items:
            out.write(f"{key}  {label}\n")
        choice = input_fn("> ").strip().lower()
        if choice in ("q", "b"):
            return None
        if choice in valid:
            return choice
        out.write("Unknown choice.\n")


def select(title, items, hotkeys=(), input_fn=input, stdin=None, out=None):
    """Arrow-key menu. Returns the chosen key, or None for q, Esc or b.

    items: (key, label) pairs. Up/down and k/j move, Enter returns the highlighted key,
    and a key in items or hotkeys returns that key at once. hotkeys is for extra
    keys the caller handles, such as "space" or "n". Without a TTY on stdin, falls
    back to the numbered prompt.
    """
    out = out or sys.stdout
    stdin = stdin or sys.stdin
    if not stdin.isatty():
        return _select_fallback(title, items, hotkeys, input_fn, out)

    fd = stdin.fileno()
    saved = termios.tcgetattr(fd)
    position = 0
    drawn = 0
    direct = {key for key, _ in items} | set(hotkeys)
    plain = is_plain()
    try:
        tty.setcbreak(fd)
        out.write("\x1b[?25l")
        while True:
            frame = _menu_frame(title, items, position, plain)
            if drawn:
                out.write(f"\x1b[{drawn}A")
            out.write("\x1b[J" + frame)
            out.flush()
            drawn = frame.count("\n")
            key = _read_key(fd)
            if key == "esc" or key == "b":
                return None
            if key == "q":
                return None
            if key == "up" or key == "k":
                position = (position - 1) % len(items)
            elif key == "down" or key == "j":
                position = (position + 1) % len(items)
            elif key == "enter":
                return items[position][0]
            elif key in direct:
                return key
    finally:
        out.write("\x1b[?25h\n")
        out.flush()
        termios.tcsetattr(fd, termios.TCSADRAIN, saved)


def _menu_frame(title, items, position, plain):
    lines = [_paint(title, "primary"), ""]
    for i, (key, label) in enumerate(items):
        marker = ">" if plain else "▶"
        if i == position:
            row = f"{marker} {key}  {label}"
            lines.append(_paint(row, None) if plain else PALETTE.reverse + row + PALETTE.reset)
        else:
            lines.append(f"  {key}  {label}")
    lines += ["", _paint("up/down move  enter select  q back", "dim")]
    return "\n".join(lines) + "\n"
