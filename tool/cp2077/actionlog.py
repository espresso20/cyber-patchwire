"""Append-only action log at logs/cp2077.log."""

from datetime import datetime


def now_iso():
    return datetime.now().astimezone().isoformat(timespec="seconds")


def record(paths, action, result, touched=()):
    """One line per action: timestamp, action, result, paths touched."""
    paths.tool_log.parent.mkdir(parents=True, exist_ok=True)
    touched_text = ", ".join(str(p) for p in touched) if touched else "-"
    line = f"{now_iso()} | {action} | {result} | {touched_text}\n"
    with open(paths.tool_log, "a", encoding="utf-8") as fh:
        fh.write(line)
