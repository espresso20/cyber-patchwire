"""The build pipeline: preflight, stock tracking, deploy, scc compile, restore on failure."""

import os
import re
import shutil
import subprocess
import time
from dataclasses import dataclass, field
from datetime import datetime
from pathlib import Path

from . import actionlog, cache, mods, state as statefile
from .config import BUILD_TIMEOUT_S

SUMMARY_RE = re.compile(r"Completed with (\d+) warnings? and (\d+) errors?")
MAX_SHOWN_LINES = 20


class PreflightError(Exception):
    def __init__(self, problems):
        super().__init__("; ".join(problems))
        self.problems = problems


@dataclass
class BuildResult:
    status: str  # ok, failed, skipped
    log_path: Path | None = None
    scc_exit: int | None = None
    warnings: int | None = None
    errors: int | None = None
    attributed: dict = field(default_factory=dict)  # mod name -> matching output lines
    enabled: list = field(default_factory=list)
    cache_sha: str | None = None
    notes: list = field(default_factory=list)
    compiled: bool = False


def preflight(paths):
    problems = []
    if not paths.game_dir.is_dir():
        problems.append(
            f"game folder not found: {paths.game_dir}. "
            "Install the game through Steam, or set game_dir in config.local.json or CP2077_GAME_DIR."
        )
    if not paths.scc.is_file():
        problems.append(
            f"scc not found: {paths.scc}. Install redscript for macOS, "
            "or set scc in config.local.json or CP2077_SCC."
        )
    elif not os.access(paths.scc, os.X_OK):
        problems.append(f"scc is not executable: {paths.scc}. Run: chmod +x \"{paths.scc}\"")
    if problems:
        raise PreflightError(problems)


def _log_path(paths):
    paths.logs_dir.mkdir(parents=True, exist_ok=True)
    base = datetime.now().strftime("build-%Y%m%d-%H%M%S")
    candidate = paths.logs_dir / f"{base}.log"
    n = 2
    while candidate.exists():
        candidate = paths.logs_dir / f"{base}-{n}.log"
        n += 1
    return candidate


def attribute(output, owned_name, enabled_names):
    """Map output lines to the enabled mods whose folder they name."""
    pattern = re.compile(re.escape(owned_name) + r"[/\\]([a-z0-9][a-z0-9_-]*)[/\\]")
    found = {}
    for line in output.splitlines():
        for name in sorted({m.group(1) for m in pattern.finditer(line)} & set(enabled_names)):
            found.setdefault(name, []).append(line)
    return found


def _run_scc(paths, log_path):
    """Run scc, write the combined output to log_path, return (exit, output, timed_out)."""
    timed_out = False
    try:
        proc = subprocess.run(
            [str(paths.scc), "-compile", str(paths.scripts_root)],
            capture_output=True,
            text=True,
            timeout=BUILD_TIMEOUT_S,
        )
        rc, output = proc.returncode, (proc.stdout or "") + (proc.stderr or "")
    except subprocess.TimeoutExpired as exc:
        timed_out = True
        rc = -1
        raw = exc.stdout or b""
        output = raw.decode("utf-8", "replace") if isinstance(raw, bytes) else raw
        output += f"\ncp2077: scc timed out after {BUILD_TIMEOUT_S} s\n"
    log_path.write_text(output, encoding="utf-8")
    return rc, output, timed_out


def _copy_game_logs(paths, log_path, start_time):
    """Copy r6/logs files modified since start_time into a folder next to the build log."""
    src = paths.game_dir / "r6" / "logs"
    if not src.is_dir():
        return None
    copied = []
    dest = log_path.with_suffix("")
    for f in sorted(src.rglob("*")):
        if f.is_file() and f.stat().st_mtime >= start_time:
            dest.mkdir(parents=True, exist_ok=True)
            shutil.copy2(f, dest / f.name)
            copied.append(str(dest / f.name))
    return copied


def build(paths, force=False, notify=print, adopt_stock=False, input_fn=input, zero_mods=False):
    """Run the full build. Returns a BuildResult. Raises PreflightError or cache.StockError.

    adopt_stock=True backs up the live cache as the new stock after a [y/N] prompt,
    for a hotfix that kept the game version. Declining returns status "cancelled".
    zero_mods=True builds as if no mod were enabled (doctor safe). mod.json files are not changed.
    """
    preflight(paths)
    start_time = time.time()
    st = statefile.load_state(paths)
    touched = [paths.script_cache, paths.stock_backup, paths.stock_sha_file]

    if adopt_stock:
        answer = input_fn("Back up the current live cache as the new stock? [y/N] ")
        if answer.strip().lower() != "y":
            notify("Cancelled. The stock backup was not changed.")
            actionlog.record(paths, "build --adopt-stock", "cancelled", [])
            return BuildResult(status="cancelled")
        cache.adopt_live_as_stock(paths, st, notify)
    else:
        cache.ensure_stock(paths, st, notify)
    statefile.save_state(paths, st)

    enabled = [] if zero_mods else mods.enabled_mods(paths.mods_dir)
    signature = mods.enabled_signature(enabled)
    last = st.get("last_build") or {}
    current_cache = cache.sha256_or_none(paths.script_cache)

    if (
        not force
        and last.get("result") == "ok"
        and last.get("mods") == signature
        and last.get("cache_sha256")
        and current_cache == last["cache_sha256"]
    ):
        actionlog.record(paths, "build", "skipped (unchanged)", touched)
        notify("Nothing changed since the last successful build. Skipped. Use --force to rebuild.")
        return BuildResult(status="skipped", cache_sha=current_cache, enabled=[m.name for m in enabled])

    cache.restore_stock(paths, st)
    copied, removed = mods.deploy(paths.owned_scripts, enabled)
    for mod in enabled:
        settings = mods.read_settings(mod.path)
        if settings:
            target = paths.owned_scripts / mod.name / mods.GENERATED
            target.write_text(mods.settings_reds(mod.name, settings), encoding="utf-8")
    touched += [paths.owned_scripts]
    names = [m.name for m in enabled]
    notify(f"Deployed {len(enabled)} mod(s) to {paths.owned_scripts}.")
    for entry in removed:
        notify(f"Removed stale entry: {entry}")

    result = BuildResult(status="ok", enabled=names)

    if not enabled:
        result.notes.append("No enabled mods: stock cache restored, scc not run.")
        notify(result.notes[-1])
        result.cache_sha = cache.sha256_file(paths.script_cache)
        _record(paths, st, result, signature, log_path=None)
        actionlog.record(paths, "build", "ok (no enabled mods)", touched)
        return result

    log_path = _log_path(paths)
    result.log_path = log_path
    notify(f"Running scc. Output log: {log_path}")
    rc, output, timed_out = _run_scc(paths, log_path)
    result.scc_exit = rc
    m = None
    for line in output.splitlines():
        m = SUMMARY_RE.search(line) or m
    if m:
        result.warnings, result.errors = int(m.group(1)), int(m.group(2))
    result.compiled = "Compilation successful" in output
    copied_logs = _copy_game_logs(paths, log_path, start_time)
    if copied_logs:
        touched += copied_logs

    if rc != 0:
        result.status = "failed"
        found = attribute(output, paths.owned_scripts.name, names)
        result.attributed = found
        if timed_out:
            notify(f"scc timed out after {BUILD_TIMEOUT_S} s.")
        else:
            notify(f"scc exited with code {rc}.")
        _print_attribution(found, notify)
        try:
            cache.restore_stock(paths, st)
            notify("Stock cache restored after the failed build.")
        except cache.StockError as exc:
            result.notes.append(f"Stock cache could not be restored: {exc}")
            notify(result.notes[-1])
        _record(paths, st, result, signature, log_path=log_path)
        actionlog.record(paths, "build", f"failed (scc exit {rc})", touched)
        return result

    result.cache_sha = cache.sha256_file(paths.script_cache)
    _record(paths, st, result, signature, log_path=log_path)
    actionlog.record(paths, "build", "ok", touched)
    notify(f"Build ok. {len(enabled)} mod(s), scc exit 0, warnings {result.warnings}, errors {result.errors}.")
    return result


def _print_attribution(found, notify):
    if not found:
        notify("No output lines point to a mod. See the build log.")
        return
    shown = 0
    for name, lines in sorted(found.items()):
        notify(f"Errors in mod '{name}' ({len(lines)} line(s)):")
        for line in lines:
            if shown >= MAX_SHOWN_LINES:
                break
            notify(f"  {line}")
            shown += 1
    if sum(len(v) for v in found.values()) > MAX_SHOWN_LINES:
        notify("  ... more lines in the build log.")


def _record(paths, st, result, signature, log_path):
    st["last_build"] = {
        "time": actionlog.now_iso(),
        "result": result.status if result.status != "skipped" else "ok",
        "mods": signature,
        "cache_sha256": result.cache_sha,
        "scc_exit_code": result.scc_exit,
        "warnings": result.warnings,
        "errors": result.errors,
        "compilation_successful": result.compiled,
        "log_path": str(log_path) if log_path else None,
        "notes": result.notes,
    }
    statefile.save_state(paths, st)
