"""Command line entry point. With no subcommand, opens the interactive menu."""

import argparse
import sys

from . import actionlog, build as buildmod, cache, config, doctor, game, mods


def do_status(paths, notify=print):
    for line in game.status_lines(paths):
        notify(line)
    actionlog.record(paths, "status", "ok", [paths.state_file])


def do_mods_list(paths, notify=print):
    valid, invalid = mods.discover(paths.mods_dir)
    if not valid and not invalid:
        notify(f"No mods in {paths.mods_dir}.")
    for m in valid:
        flag = "enabled " if m.enabled else "disabled"
        notify(f"{m.name:<24} {flag}  {m.description}")
    for item in invalid:
        notify(f"{item.name:<24} INVALID   {item.reason} (skipped)")
    actionlog.record(paths, "mods list", "ok", [paths.mods_dir])


def do_mod_enable(paths, name, enabled, notify=print):
    path = mods.set_enabled(paths.mods_dir, name, enabled)
    word = "enabled" if enabled else "disabled"
    notify(f"Mod '{name}' {word}. Changed {path}.")
    actionlog.record(paths, f"mods {'enable' if enabled else 'disable'} {name}", "ok", [path])


def do_mod_new(paths, name=None, description=None, input_fn=input, notify=print):
    if name is None:
        name = input_fn("Mod name (lowercase letters, digits, _ or -): ").strip()
    if description is None:
        description = input_fn("Description: ").strip()
    path = mods.new_mod(paths.mods_dir, name, description)
    notify(f"Created {path}/ with mod.json and {name}.reds.")
    actionlog.record(paths, f"mods new {name}", "ok", [path])


def do_mod_show(paths, name, notify=print):
    for rel in mods.show_files(paths.mods_dir, name):
        notify(rel)
    actionlog.record(paths, f"mods show {name}", "ok", [paths.mods_dir / name])


def do_build(paths, force=False, adopt_stock=False, input_fn=input, notify=print):
    result = buildmod.build(paths, force=force, notify=notify, adopt_stock=adopt_stock, input_fn=input_fn)
    return 0 if result.status in ("ok", "skipped", "cancelled") else 1


def do_launch(paths, notify=print):
    return game.launch(paths, notify=notify)


def do_reset(paths, input_fn=input, notify=print):
    return game.reset(paths, input_fn=input_fn, notify=notify)


def do_doctor(paths, name, abort=False, input_fn=input, notify=print):
    return doctor.run(paths, name, abort=abort, notify=notify, input_fn=input_fn)


def guarded(fn, *args, **kwargs):
    """Run an action, turning expected errors into a message and a non-zero code."""
    try:
        code = fn(*args, **kwargs)
        return 0 if code is None else code
    except buildmod.PreflightError as exc:
        for problem in exc.problems:
            print(f"Missing: {problem}", file=sys.stderr)
        return 2
    except (cache.StockError, RuntimeError) as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1
    except (ValueError, FileExistsError, FileNotFoundError) as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1


def build_parser():
    parser = argparse.ArgumentParser(
        prog="cp2077",
        description="Build private redscript mods into Cyberpunk 2077 (macOS). With no command, opens the menu.",
    )
    sub = parser.add_subparsers(dest="command", metavar="COMMAND")

    sub.add_parser("status", help="show game version, cache state, mods and last build")

    p_mods = sub.add_parser("mods", help="list, enable, disable, create or show mods")
    mods_sub = p_mods.add_subparsers(dest="mods_command", metavar="ACTION")
    mods_sub.add_parser("list", help="list mods")
    for verb, text in (("enable", "enable a mod"), ("disable", "disable a mod"), ("show", "list a mod's files")):
        p = mods_sub.add_parser(verb, help=text)
        p.add_argument("name")
    p_new = mods_sub.add_parser("new", help="create a mod from the template")
    p_new.add_argument("name", nargs="?")
    p_new.add_argument("--description", default=None)

    p_build = sub.add_parser("build", help="build enabled mods into the game cache")
    p_build.add_argument("--force", action="store_true", help="rebuild even if nothing changed")
    p_build.add_argument(
        "--adopt-stock",
        action="store_true",
        help="back up the current live cache as the new stock after confirmation (hotfix without a version change)",
    )

    sub.add_parser("launch", help="build, then start the game through Steam")
    sub.add_parser("reset", help="restore the stock cache and remove cp2077 files from the game")

    p_doc = sub.add_parser("doctor", help="diagnostics: check, logs, crash, safe mode, bisect")
    doc_sub = p_doc.add_subparsers(dest="doctor_command", metavar="ACTION")
    for name in doctor.SUBCOMMANDS:
        p = doc_sub.add_parser(name, help=f"doctor {name}")
        if name == "bisect":
            p.add_argument("--abort", action="store_true", help="abort a bisect session")
    return parser


def dispatch(paths, args):
    if args.command == "status":
        return guarded(do_status, paths)
    if args.command == "mods":
        if args.mods_command in (None, "list"):
            return guarded(do_mods_list, paths)
        if args.mods_command == "enable":
            return guarded(do_mod_enable, paths, args.name, True)
        if args.mods_command == "disable":
            return guarded(do_mod_enable, paths, args.name, False)
        if args.mods_command == "show":
            return guarded(do_mod_show, paths, args.name)
        if args.mods_command == "new":
            return guarded(do_mod_new, paths, args.name, args.description)
    if args.command == "build":
        return guarded(do_build, paths, force=args.force, adopt_stock=args.adopt_stock)
    if args.command == "launch":
        return guarded(do_launch, paths)
    if args.command == "reset":
        return guarded(do_reset, paths)
    if args.command == "doctor":
        if args.doctor_command is None:
            print("usage: cp2077 doctor {" + ",".join(doctor.SUBCOMMANDS) + "}")
            return 2
        return guarded(do_doctor, paths, args.doctor_command, abort=getattr(args, "abort", False))
    return None


def main(argv=None):
    args = build_parser().parse_args(argv)
    paths = config.load_paths()
    if args.command is None:
        from .menu import run_menu

        try:
            run_menu(paths)
        except (KeyboardInterrupt, EOFError):
            print()
        return 0
    try:
        code = dispatch(paths, args)
    except KeyboardInterrupt:
        print()
        return 130
    return 0 if code is None else code
