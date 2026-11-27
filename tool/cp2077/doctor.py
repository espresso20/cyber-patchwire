"""Doctor subcommands: check, logs, crash, safe, bisect.

External commands (xattr, pgrep, log show) go through a runner, so tests can
replace them. The default runner returns (returncode, stdout, stderr).
"""

import json
import os
import re
import shutil
import subprocess
from dataclasses import dataclass, field
from datetime import datetime, timedelta
from pathlib import Path

from . import actionlog, build as buildmod, cache, mods, state as statefile
from .config import MIN_FREE_BYTES

SUBCOMMANDS = ("check", "logs", "crash", "safe", "bisect")
LOG_TAIL_LINES = 80
LOG_SHOW_TIMEOUT_S = 60
UNIFIED_LOG_LINES = 2000
TOP_FRAMES = 15
CRASH_WINDOW = timedelta(hours=24)
CRASH_PATTERNS = ("Cyberpunk2077*.ips", "Cyberpunk2077*.crash")
QUARANTINE_ATTR = "com.apple.quarantine"
STEAM_APP_ID = "1091500"
STEAM_USERDATA = Path.home() / "Library/Application Support/Steam/userdata"
LAUNCH_FLAG = "-skipStartScreen"
LAUNCH_OPTIONS_HOWTO = (
    "Add -skipStartScreen in Steam: right-click Cyberpunk 2077, Properties, "
    "General, Launch Options. Keep any other text already there."
)
VDF_TOKEN_RE = re.compile(r'"((?:[^"\\]|\\.)*)"|([{}])')


def default_runner(argv, timeout=None):
    try:
        proc = subprocess.run(argv, capture_output=True, text=True, timeout=timeout)
    except FileNotFoundError as exc:
        return 127, "", str(exc)
    except subprocess.TimeoutExpired:
        return 124, "", f"timed out after {timeout} s"
    return proc.returncode, proc.stdout or "", proc.stderr or ""


# ---------------------------------------------------------------- check

@dataclass
class Check:
    status: str  # PASS, WARN, FAIL
    label: str
    detail: str
    extra: list = field(default_factory=list)


def app_launch_options(vdf_text, appid=STEAM_APP_ID):
    """LaunchOptions of one app block in a Steam localconfig.vdf.

    Returns (block_found, options). options is "" when the block has no LaunchOptions key.
    A plain scan: quoted strings and braces, with a stack of open block names.
    """
    tokens = []
    for m in VDF_TOKEN_RE.finditer(vdf_text):
        tokens.append(("s", m.group(1)) if m.group(1) is not None else ("b", m.group(2)))
    stack, found, options = [], False, ""
    i = 0
    while i < len(tokens):
        kind, value = tokens[i]
        if kind == "b" and value == "}":
            if stack:
                stack.pop()
            i += 1
            continue
        if kind == "b":  # stray "{" without a key
            stack.append(None)
            i += 1
            continue
        nxt = tokens[i + 1] if i + 1 < len(tokens) else None
        if nxt == ("b", "{"):
            stack.append(value)
            if value == appid and "apps" in stack[:-1]:
                found = True
            i += 2
            continue
        if nxt is not None and nxt[0] == "s" and stack and stack[-1] == appid and value == "LaunchOptions":
            options = nxt[1]
        i += 2 if nxt is not None and nxt[0] == "s" else 1
    return found, options


def steam_launch_options_check(userdata_dir):
    """Read-only check of the -skipStartScreen launch option. Returns (status, detail)."""
    files = sorted(Path(userdata_dir).glob("*/config/localconfig.vdf")) if Path(userdata_dir).is_dir() else []
    if not files:
        return "INFO", f"localconfig.vdf not found under {userdata_dir}. Set the option by hand: {LAUNCH_OPTIONS_HOWTO}"
    seen_block = False
    for path in files:
        try:
            text = path.read_text(encoding="utf-8", errors="replace")
        except OSError as exc:
            return "INFO", f"could not read {path}: {exc}"
        found, options = app_launch_options(text)
        seen_block = seen_block or found
        if LAUNCH_FLAG in options.split():
            return "PASS", f"{LAUNCH_FLAG} is in the launch options"
    if seen_block:
        return "WARN", f"{LAUNCH_FLAG} is not in the launch options. {LAUNCH_OPTIONS_HOWTO}"
    return "WARN", f"no launch options for app {STEAM_APP_ID} in localconfig.vdf. {LAUNCH_OPTIONS_HOWTO}"


def run_checks(paths, runner=default_runner, steam_userdata=STEAM_USERDATA):
    st = statefile.load_state(paths)
    out = []

    def add(status, label, detail, extra=()):
        out.append(Check(status, label, detail, list(extra)))

    if paths.game_dir.is_dir():
        add("PASS", "game folder", str(paths.game_dir))
    else:
        add("FAIL", "game folder", f"not found: {paths.game_dir}")

    version = cache.game_version(paths.info_plist)
    _, stock_version, _ = cache.effective_stock(paths, st)
    if version is None:
        add("WARN", "game version", "could not read CFBundleShortVersionString from Info.plist")
    elif stock_version is None:
        add("WARN", "game version", f"{version}, no stock version recorded")
    elif version != stock_version:
        add("WARN", "game version", f"{version} differs from stock recorded {stock_version}")
    else:
        add("PASS", "game version", f"{version} (matches stock)")

    if not paths.scc.is_file():
        add("FAIL", "scc", f"missing: {paths.scc}")
    elif not os.access(paths.scc, os.X_OK):
        add("FAIL", "scc", f"not executable: {paths.scc}")
    else:
        add("PASS", "scc", f"present and executable: {paths.scc}")

    if paths.dylib.is_file():
        add("PASS", "dylib", str(paths.dylib))
    else:
        add("FAIL", "dylib", f"missing: {paths.dylib}")

    if paths.scc.is_file():
        rc, _, _ = runner(["xattr", "-p", QUARANTINE_ATTR, str(paths.scc)])
        if rc == 0:
            add(
                "FAIL",
                "quarantine",
                f"{QUARANTINE_ATTR} is set on scc. To clear it, run (cp2077 does not run it): "
                f"xattr -d {QUARANTINE_ATTR} \"{paths.scc}\"",
            )
        else:
            add("PASS", "quarantine", "not set on scc")
    else:
        add("WARN", "quarantine", "not checked, scc is missing")

    if not paths.stock_backup.is_file():
        add("FAIL", "stock backup", f"missing: {paths.stock_backup}")
    else:
        digest = cache.sha256_file(paths.stock_backup)
        recorded = st.get("stock_sha256")
        sha_file = cache.read_sha_file(paths.stock_sha_file)
        if recorded and digest != recorded:
            add("FAIL", "stock backup", f"sha256 {digest[:12]} does not match stock_sha256 in state")
        elif sha_file and digest != sha_file:
            add("FAIL", "stock backup", f"sha256 {digest[:12]} does not match {paths.stock_sha_file.name}")
        elif not recorded:
            add("WARN", "stock backup", "present, not yet recorded in state (the next build records it)")
        else:
            add("PASS", "stock backup", f"present, sha256 matches stock_sha256 ({digest[:12]})")

    kind, _ = cache.cache_state(paths, st)
    if kind == "missing":
        add("FAIL", "script cache", f"missing: {paths.script_cache}")
    elif kind in ("stock", "last build"):
        add("PASS", "script cache", f"matches {kind}")
    else:
        add(
            "WARN",
            "script cache",
            "unknown: matches neither the stock backup nor the last build (foreign or manual build)",
        )

    foreign = []
    if paths.scripts_root.is_dir():
        for path in sorted(paths.scripts_root.rglob("*")):
            if not path.is_file() or path.name.startswith("."):
                continue
            if path.is_relative_to(paths.owned_scripts):
                continue
            foreign.append(path.relative_to(paths.scripts_root).as_posix())
    if foreign:
        add("WARN", "foreign scripts", f"{len(foreign)} file(s) in r6/scripts outside cp2077/", foreign)
    else:
        add("PASS", "foreign scripts", "none in r6/scripts outside cp2077/")

    valid, invalid = mods.discover(paths.mods_dir)
    enabled = [m for m in valid if m.enabled]
    problems = _sync_problems(paths.owned_scripts, enabled)
    if problems:
        add("WARN", "owned scripts", f"{len(problems)} difference(s) from enabled mods (run build)", problems)
    else:
        add("PASS", "owned scripts", f"in sync with {len(enabled)} enabled mod(s)")

    if invalid:
        add(
            "WARN",
            "mod folders",
            f"{len(invalid)} invalid, skipped",
            [f"{item.name}: {item.reason}" for item in invalid],
        )
    else:
        add("PASS", "mod folders", f"{len(valid)} valid, none invalid")

    probe = paths.game_dir if paths.game_dir.is_dir() else Path.home()
    free = shutil.disk_usage(probe).free
    free_gb = free / 1024 ** 3
    if free < MIN_FREE_BYTES:
        add("WARN", "free disk space", f"{free_gb:.1f} GB free on the game volume (under 2 GB)")
    else:
        add("PASS", "free disk space", f"{free_gb:.1f} GB free")

    rc, _, _ = runner(["pgrep", "-x", "steam_osx"])
    if rc == 0:
        add("PASS", "Steam", "running")
    else:
        add("WARN", "Steam", "not running (steam_osx). Start Steam before launching the game")

    status, detail = steam_launch_options_check(steam_userdata)
    add(status, "steam launch options", detail)
    return out


def _sync_problems(owned, enabled):
    problems = []
    wanted = {m.name for m in enabled}
    if owned.is_dir():
        for entry in sorted(owned.iterdir()):
            if entry.name not in wanted:
                problems.append(f"extra entry: cp2077/{entry.name}")
    for mod in enabled:
        dst = owned / mod.name
        if not dst.is_dir():
            problems.append(f"missing folder: cp2077/{mod.name}/")
            continue
        expected = {rel: cache.sha256_file(mod.path / rel) for rel in mod.reds_files}
        actual = {
            p.relative_to(dst).as_posix(): cache.sha256_file(p) for p in dst.rglob("*") if p.is_file()
        }
        for rel in sorted(set(expected) | set(actual)):
            if rel not in actual:
                problems.append(f"missing: cp2077/{mod.name}/{rel}")
            elif rel not in expected:
                problems.append(f"extra: cp2077/{mod.name}/{rel}")
            elif actual[rel] != expected[rel]:
                problems.append(f"changed: cp2077/{mod.name}/{rel}")
    return problems


def format_check(check):
    lines = [f"{check.status:<4}  {check.label}: {check.detail}"]
    lines += [f"        {item}" for item in check.extra]
    return lines


def run_check(paths, notify=print, runner=default_runner):
    checks = run_checks(paths, runner)
    for check in checks:
        for line in format_check(check):
            notify(line)
    actionlog.record(paths, "doctor check", "ok", [])
    return 1 if any(c.status == "FAIL" for c in checks) else 0


# ---------------------------------------------------------------- logs

def last_build_log(paths, st):
    log = (st.get("last_build") or {}).get("log_path")
    if log and Path(log).is_file():
        return Path(log)
    if paths.logs_dir.is_dir():
        logs = sorted(paths.logs_dir.glob("build-*.log"))
        if logs:
            return logs[-1]
    return None


def run_logs(paths, notify=print):
    st = statefile.load_state(paths)
    log = last_build_log(paths, st)
    if log is None:
        notify("No build log found. Run build first.")
        return 1
    notify(f"Last build log: {log}")
    lines = log.read_text(encoding="utf-8", errors="replace").splitlines()
    for line in lines[-LOG_TAIL_LINES:]:
        notify(line)
    actionlog.record(paths, "doctor logs", "ok", [log])
    return 0


# ---------------------------------------------------------------- crash

@dataclass
class Frame:
    image: str
    offset: object
    symbol: str


@dataclass
class CrashInfo:
    file: str
    app_version: str
    timestamp: str
    exception_type: str
    signal: str
    termination: dict
    faulting_thread: int
    frames: list


def parse_ips(path):
    """Parse an .ips file: line 1 is a JSON header, the rest is a JSON body."""
    text = Path(path).read_text(encoding="utf-8", errors="replace")
    header_text, sep, body_text = text.partition("\n")
    if not sep:
        raise ValueError("no body after the header line")
    header = json.loads(header_text)
    body = json.loads(body_text)
    exc = body.get("exception") or {}
    images = body.get("usedImages") or []
    threads = body.get("threads") or []
    index = body.get("faultingThread", 0)
    thread = threads[index] if isinstance(index, int) and 0 <= index < len(threads) else {}
    frames = []
    for raw in (thread.get("frames") or [])[:TOP_FRAMES]:
        idx = raw.get("imageIndex")
        if isinstance(idx, int) and 0 <= idx < len(images):
            image = images[idx].get("name") or f"image {idx}"
        else:
            image = f"unknown image (index {idx})"
        frames.append(Frame(image, raw.get("imageOffset"), raw.get("symbol") or ""))
    return CrashInfo(
        file=Path(path).name,
        app_version=header.get("app_version") or "unknown",
        timestamp=header.get("timestamp") or "unknown",
        exception_type=exc.get("type") or "",
        signal=exc.get("signal") or "",
        termination=body.get("termination") or {},
        faulting_thread=index,
        frames=frames,
    )


def _frame_text(frame):
    offset = f"+0x{frame.offset:x}" if isinstance(frame.offset, int) else "+?"
    return f"{frame.image} {offset} {frame.symbol or '(no symbol)'}"


def _window(st, now):
    launch = (st.get("last_launch") or {}).get("time")
    if launch:
        try:
            return datetime.fromisoformat(launch), f"the last launch ({launch})"
        except ValueError:
            pass
    return now - CRASH_WINDOW, "the last 24 hours (no launch recorded)"


def _find_crash_files(crash_dir, since):
    found = []
    if not crash_dir.is_dir():
        return found
    for pattern in CRASH_PATTERNS:
        for path in crash_dir.glob(pattern):
            if path.is_file() and path.stat().st_mtime >= since.timestamp():
                found.append(path)
    return sorted(found, key=lambda p: p.name)


def _copy_logs_since(roots, since, dest):
    copied = []
    for label, root in roots:
        if not root.is_dir():
            continue
        for path in sorted(root.rglob("*.log")):
            if path.is_file() and path.stat().st_mtime >= since.timestamp():
                target = dest / label / path.relative_to(root)
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(path, target)
                copied.append(str(target))
    return copied


def _unified_log(since, bundle, runner):
    start = since.astimezone().strftime("%Y-%m-%d %H:%M:%S")
    rc, out, err = runner(
        ["log", "show", "--style", "compact", "--predicate", 'process == "Cyberpunk2077"', "--start", start],
        LOG_SHOW_TIMEOUT_S,
    )
    if rc != 0:
        return f"skipped: log show exited {rc} ({err.strip() or 'no output'})"
    lines = out.splitlines()[-UNIFIED_LOG_LINES:]
    (bundle / "unified.log").write_text("\n".join(lines) + "\n", encoding="utf-8")
    return f"saved, last {len(lines)} line(s)"


def _paragraph(infos, unparsed, window, bundle):
    if not infos and not unparsed:
        return f"Crashed: no. No crash report for the game since {window}. Bundle: {bundle}."
    count = len(infos) + len(unparsed)
    parts = [f"Crashed: yes. {count} crash report(s) since {window}."]
    if infos:
        first = infos[0]
        top = _frame_text(first.frames[0]) if first.frames else "no frames"
        parts.append(
            f"{first.file}: {first.exception_type or 'unknown exception'} "
            f"({first.signal or 'no signal'}). Top frame: {top}."
        )
    if unparsed:
        parts.append(f"Not parsed: {', '.join(unparsed)}.")
    parts.append(f"Bundle: {bundle}.")
    return " ".join(parts)


def _summary_md(now, version, stock_version, window, since, crash_count, unified_note,
                infos, errors, mod_lines, paragraph):
    out = [
        "# cp2077 crash report",
        "",
        f"- Created: {now.isoformat(timespec='seconds')}",
        f"- Game version: {version or 'unknown'} (stock recorded: {stock_version or 'none'})",
        f"- Window: {window} (since {since.isoformat(timespec='seconds')})",
        f"- Crash files found: {crash_count}",
        f"- Unified log: {unified_note}",
        "",
        "## Summary",
        "",
        paragraph,
        "",
        "## Crash reports",
        "",
    ]
    if not infos:
        out.append("None.")
        out.append("")
    for info in infos:
        out += [
            f"### {info.file}",
            "",
            f"- App version: {info.app_version}",
            f"- Timestamp: {info.timestamp}",
            f"- Exception: {info.exception_type or 'unknown'} ({info.signal or 'no signal'})",
            f"- Termination: {json.dumps(info.termination, sort_keys=True)}",
            f"- Faulting thread: {info.faulting_thread}",
            "- Top frames:",
        ]
        if not info.frames:
            out.append("  - none")
        for i, frame in enumerate(info.frames, 1):
            out.append(f"  {i}. {_frame_text(frame)}")
        out.append("")
    if errors:
        out += ["## Parse errors", ""] + [f"- {e}" for e in errors] + [""]
    out += ["## Enabled mods", ""] + (mod_lines or ["none"]) + [""]
    return "\n".join(out) + "\n"


def _new_bundle_dir(reports_dir, now):
    base = reports_dir / now.strftime("%Y%m%d-%H%M%S")
    bundle, n = base, 2
    while bundle.exists():
        bundle = reports_dir / f"{base.name}-{n}"
        n += 1
    bundle.mkdir(parents=True)
    return bundle


def run_crash(paths, notify=print, runner=default_runner, now=None):
    st = statefile.load_state(paths)
    now = now or datetime.now().astimezone()
    since, window = _window(st, now)
    bundle = _new_bundle_dir(paths.reports_dir, now)

    crash_files = _find_crash_files(paths.crash_reports, since)
    crash_copy = bundle / "crash-reports"
    crash_copy.mkdir()
    infos, unparsed, errors = [], [], []
    for path in crash_files:
        shutil.copy2(path, crash_copy / path.name)
        if path.suffix == ".ips":
            try:
                infos.append(parse_ips(path))
            except (ValueError, OSError) as exc:
                errors.append(f"{path.name}: {exc}")
        else:
            unparsed.append(path.name)

    unified_note = _unified_log(since, bundle, runner)

    log = last_build_log(paths, st)
    if log:
        shutil.copy2(log, bundle / "last-build.log")
    if paths.state_file.is_file():
        shutil.copy2(paths.state_file, bundle / "state.json")

    checks = run_checks(paths, runner)
    check_lines = [line for check in checks for line in format_check(check)]
    (bundle / "doctor-check.txt").write_text("\n".join(check_lines) + "\n", encoding="utf-8")

    valid, _ = mods.discover(paths.mods_dir)
    mod_lines = [f"{'enabled ' if m.enabled else 'disabled'}  {m.name}  {m.sha256}" for m in valid]
    (bundle / "mods.txt").write_text("\n".join(mod_lines) + "\n", encoding="utf-8")

    copied_logs = _copy_logs_since(
        [("r6-logs", paths.game_dir / "r6" / "logs"), ("user-data", paths.user_data)],
        since,
        bundle / "game-logs",
    )

    version = cache.game_version(paths.info_plist)
    _, stock_version, _ = cache.effective_stock(paths, st)
    paragraph = _paragraph(infos, unparsed, window, bundle)
    (bundle / "summary.md").write_text(
        _summary_md(
            now, version, stock_version, window, since, len(crash_files),
            unified_note, infos, errors, mod_lines, paragraph,
        ),
        encoding="utf-8",
    )
    actionlog.record(paths, "doctor crash", "ok", [bundle])
    notify(f"Crash report bundle: {bundle}")
    notify(f"Copied {len(copied_logs)} game log file(s). Unified log: {unified_note}.")
    notify(paragraph)
    return 0


# ---------------------------------------------------------------- safe

def run_safe(paths, notify=print):
    st = statefile.load_state(paths)
    if st.get("bisect"):
        notify("A bisect session is in progress. Stop it first: cp2077 doctor bisect --abort")
        return 1
    notify("Safe mode: building with zero mods. mod.json files are not changed.")
    result = buildmod.build(paths, force=False, notify=notify, zero_mods=True)
    actionlog.record(paths, "doctor safe", result.status, [])
    notify("Run build to return to your enabled mods.")
    return 0 if result.status in ("ok", "skipped") else 1


# ---------------------------------------------------------------- bisect

def bisect_split(candidates):
    """The mods to enable for the next test: the first half, rounded up."""
    return list(candidates[: (len(candidates) + 1) // 2])


def bisect_narrow(candidates, tested, verdict):
    """Candidates left after a test. 'bad' (the game crashed) keeps the tested mods;
    'good' (no crash) keeps the rest."""
    if verdict == "bad":
        return list(tested)
    if verdict == "good":
        return [name for name in candidates if name not in tested]
    raise ValueError(f"verdict must be good or bad, not {verdict!r}")


def _save_session(paths, session):
    """Reload state before writing, because build() also writes state."""
    st = statefile.load_state(paths)
    st["bisect"] = session
    statefile.save_state(paths, st)


def _set_enabled_flags(paths, wanted):
    """Set enabled flags for the named mods, writing mod.json only where it changes."""
    valid, _ = mods.discover(paths.mods_dir)
    for mod in valid:
        if mod.name in wanted and mod.enabled != wanted[mod.name]:
            mods.set_enabled(paths.mods_dir, mod.name, wanted[mod.name])


def _restore_original(paths, original):
    valid, _ = mods.discover(paths.mods_dir)
    _set_enabled_flags(paths, {m.name: (m.name in original) for m in valid})


def _ask_verdict(input_fn, notify):
    while True:
        answer = input_fn("Result: [g]ood (no crash), [b]ad (crash), [q] pause: ").strip().lower()
        if answer in ("g", "good"):
            return "good"
        if answer in ("b", "bad"):
            return "bad"
        if answer in ("q", "quit"):
            return None
        notify("Enter g, b or q.")


def run_bisect(paths, notify=print, input_fn=input, abort=False):
    st = statefile.load_state(paths)
    session = st.get("bisect")

    if abort:
        if not session:
            notify("No bisect session in progress.")
            return 0
        _restore_original(paths, session["original"])
        _save_session(paths, None)
        actionlog.record(paths, "doctor bisect --abort", "ok", [paths.mods_dir])
        notify("Bisect aborted. The original mod set is restored in mod.json. Run build to rebuild with it.")
        return 0

    if session is None:
        valid, _ = mods.discover(paths.mods_dir)
        enabled = [m.name for m in valid if m.enabled]
        if len(enabled) < 2:
            notify(f"Bisect needs at least 2 enabled mods. Enabled now: {len(enabled)}.")
            return 1
        session = {"original": enabled, "candidates": enabled, "tested": None, "started": actionlog.now_iso()}
        _save_session(paths, session)
        notify(f"Bisect started with {len(enabled)} enabled mods: {', '.join(enabled)}")

    while True:
        candidates = session["candidates"]
        if len(candidates) == 1:
            culprit = candidates[0]
            _restore_original(paths, session["original"])
            _save_session(paths, None)
            actionlog.record(paths, "doctor bisect", f"culprit {culprit}", [paths.mods_dir])
            notify(f"Culprit: {culprit}")
            notify("The original mod set is restored in mod.json. Run build to rebuild with it.")
            return 0

        if session.get("tested") is None:
            tested = bisect_split(candidates)
            session["tested"] = tested
            _save_session(paths, session)
            _set_enabled_flags(paths, {name: (name in tested) for name in session["original"]})
            notify(f"Testing {len(tested)} of {len(candidates)} candidate(s): {', '.join(tested)}")
            result = buildmod.build(paths, notify=notify)
            if result.status == "failed":
                notify("Build failed. Bisect is paused. Fix the mod errors, then run: cp2077 doctor bisect")
                return 1
            notify("Launch the game (cp2077 launch, or start Steam), play until the problem shows, then quit the game.")

        verdict = _ask_verdict(input_fn, notify)
        if verdict is None:
            notify("Paused. Continue with: cp2077 doctor bisect. Stop with: cp2077 doctor bisect --abort")
            return 0
        session["candidates"] = bisect_narrow(candidates, session["tested"], verdict)
        session["tested"] = None
        _save_session(paths, session)


# ---------------------------------------------------------------- dispatch

def run(paths, name, abort=False, notify=print, input_fn=input, runner=default_runner):
    if name not in SUBCOMMANDS:
        raise ValueError(f"unknown doctor subcommand: {name}")
    if name == "check":
        return run_check(paths, notify, runner)
    if name == "logs":
        return run_logs(paths, notify)
    if name == "crash":
        return run_crash(paths, notify, runner)
    if name == "safe":
        return run_safe(paths, notify)
    return run_bisect(paths, notify, input_fn, abort)
