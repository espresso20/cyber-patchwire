"""Status, launch and reset actions."""

import os
import shutil
import subprocess
from pathlib import Path

from . import actionlog, build as buildmod, cache, mods, state as statefile


def status_lines(paths):
    """Read-only summary. Used by `status` and menu item 1. Writes nothing."""
    st = statefile.load_state(paths)
    version = cache.game_version(paths.info_plist)
    stock_sha, stock_version, stock_note = cache.effective_stock(paths, st)
    cache_kind, cache_sha = cache.cache_state(paths, st)
    valid, invalid = mods.discover(paths.mods_dir)
    enabled = [m.name for m in valid if m.enabled]
    last = st.get("last_build") or {}
    last_launch = st.get("last_launch") or {}

    if last:
        build_text = f"{last.get('result')} at {last.get('time')}"
        if last.get("errors") is not None:
            build_text += f" (warnings {last.get('warnings')}, errors {last.get('errors')})"
    else:
        build_text = "none recorded"

    scc_text = "present" if paths.scc.is_file() else "missing"
    if paths.scc.is_file() and not os.access(paths.scc, os.X_OK):
        scc_text += " (not executable)"

    lines = [
        f"Game version:     {version or 'unknown'} (stock recorded: {stock_version or 'none'})",
        f"Game folder:      {paths.game_dir} ({'present' if paths.game_dir.is_dir() else 'missing'})",
        f"scc:              {scc_text}",
        f"Stock backup:     {'present' if paths.stock_backup.is_file() else 'missing'} ({paths.stock_backup})",
        f"Stock record:     {stock_note}{' (sha256 ' + stock_sha[:12] + ')' if stock_sha else ''}",
        f"Cache state:      {cache_kind} ({paths.script_cache.name})",
        f"Cache .bk file:   {'present' if paths.script_cache_bk.is_file() else 'absent'} ({paths.script_cache_bk.name})",
        f"Enabled mods:     {len(enabled)}{' (' + ', '.join(enabled) + ')' if enabled else ''}",
    ]
    if invalid:
        lines.append(f"Invalid mod folders: {len(invalid)} ({', '.join(i.name for i in invalid)})")
    lines += [
        f"Last build:       {build_text}",
        f"Last launch:      {last_launch.get('time') or 'none recorded'}",
    ]
    if cache_kind == "unknown":
        lines.append("Note: the live cache matches neither the stock backup nor the last build.")
    return lines


def launch(paths, notify=print):
    """Build (skipped when unchanged), then open the game through Steam."""
    result = buildmod.build(paths, force=False, notify=notify)
    if result.status == "failed":
        notify("Build failed. The game was not launched.")
        return 1
    st = statefile.load_state(paths)
    now = actionlog.now_iso()
    st["last_launch"] = {"time": now, "build_sha256": (st.get("last_build") or {}).get("cache_sha256")}
    statefile.save_state(paths, st)
    subprocess.run(["open", paths.steam_launch_url], check=True)
    actionlog.record(paths, "launch", "ok", [])
    notify(f"Launch requested at {now}.")
    notify("If the game crashes, run: cp2077 doctor crash")
    return 0


def reset(paths, input_fn=input, notify=print):
    """Restore the stock cache and remove tool-owned files. Asks before each step."""
    if not _confirm(input_fn, "Restore the stock cache, delete the cp2077 folder in r6/scripts, and delete final.redscripts.bk? [y/N] "):
        notify("Reset cancelled.")
        return 0

    st = statefile.load_state(paths)
    cache.restore_stock(paths, st)
    notify(f"Stock cache restored to {paths.script_cache}.")
    touched = [paths.script_cache]

    owned = paths.owned_scripts
    if owned.exists():
        if owned.parent != paths.scripts_root:
            raise RuntimeError(f"refusing to delete {owned}: not inside {paths.scripts_root}")
        shutil.rmtree(owned)
        notify(f"Deleted {owned}.")
        touched.append(owned)

    if paths.script_cache_bk.is_file():
        paths.script_cache_bk.unlink()
        notify(f"Deleted {paths.script_cache_bk}.")
        touched.append(paths.script_cache_bk)

    if _any_exists(paths.scc, paths.dylib):
        if _confirm(input_fn, f"Also delete scc and libscc_lib.dylib from {paths.scc.parent}? [y/N] "):
            for path in (paths.scc, paths.dylib):
                if path.is_file():
                    path.unlink()
                    notify(f"Deleted {path}.")
                    touched.append(path)
        else:
            notify("Kept scc and libscc_lib.dylib.")

    actionlog.record(paths, "reset", "ok", touched)
    notify("Reset done. Repo mods were not changed.")
    return 0


def _any_exists(*paths):
    return any(Path(p).is_file() for p in paths)


def _confirm(input_fn, prompt):
    return input_fn(prompt).strip().lower() == "y"
