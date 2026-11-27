"""Interactive numbered menu. Every item calls the same function as its subcommand."""

from . import cache, cli, mods, state as statefile

TOP_ITEMS = [
    ("1", "Status"),
    ("2", "Mods"),
    ("3", "Build"),
    ("4", "Launch"),
    ("5", "Doctor"),
    ("6", "Reset to stock"),
    ("q", "Quit"),
]

MODS_ITEMS = [
    ("1", "List mods"),
    ("2", "Enable a mod"),
    ("3", "Disable a mod"),
    ("4", "New mod"),
    ("5", "Show mod files"),
    ("b", "Back"),
]

DOCTOR_ITEMS = [
    ("1", "Check"),
    ("2", "Last build log"),
    ("3", "Crash report"),
    ("4", "Safe mode"),
    ("5", "Bisect"),
    ("b", "Back"),
]


def header_line(paths):
    st = statefile.load_state(paths)
    version = cache.game_version(paths.info_plist) or "unknown"
    valid, _ = mods.discover(paths.mods_dir)
    enabled = sum(1 for m in valid if m.enabled)
    last = (st.get("last_build") or {}).get("result") or "none"
    cache_kind, _ = cache.cache_state(paths, st)
    return f"Game {version} | enabled mods: {enabled} | last build: {last} | cache: {cache_kind}"


def _print_items(items):
    for key, label in items:
        print(f"{key}  {label}")


def _run_action(fn, *args, **kwargs):
    """Run an action; Ctrl-C cancels the action and returns to the menu."""
    try:
        cli.guarded(fn, *args, **kwargs)
    except KeyboardInterrupt:
        print("\nCancelled.")


def _ask_name(input_fn, prompt="Mod name: "):
    return input_fn(prompt).strip()


def mods_menu(paths, input_fn=input):
    while True:
        print()
        _print_items(MODS_ITEMS)
        try:
            choice = input_fn("mods> ").strip().lower()
        except KeyboardInterrupt:
            print()
            return
        if choice == "b":
            return
        if choice == "1":
            _run_action(cli.do_mods_list, paths)
        elif choice == "2":
            _run_action(cli.do_mod_enable, paths, _ask_name(input_fn), True)
        elif choice == "3":
            _run_action(cli.do_mod_enable, paths, _ask_name(input_fn), False)
        elif choice == "4":
            _run_action(cli.do_mod_new, paths, input_fn=input_fn)
        elif choice == "5":
            _run_action(cli.do_mod_show, paths, _ask_name(input_fn))
        else:
            print("Unknown choice.")


def doctor_menu(paths, input_fn=input):
    names = {"1": "check", "2": "logs", "3": "crash", "4": "safe", "5": "bisect"}
    while True:
        print()
        _print_items(DOCTOR_ITEMS)
        try:
            choice = input_fn("doctor> ").strip().lower()
        except KeyboardInterrupt:
            print()
            return
        if choice == "b":
            return
        if choice in names:
            _run_action(cli.do_doctor, paths, names[choice], input_fn=input_fn)
        else:
            print("Unknown choice.")


def run_menu(paths, input_fn=input):
    """Top-level loop. Ctrl-C during an action returns here; Ctrl-C at this prompt exits."""
    while True:
        print()
        print(header_line(paths))
        _print_items(TOP_ITEMS)
        choice = input_fn("> ").strip().lower()
        if choice == "q":
            return
        if choice == "1":
            _run_action(cli.do_status, paths)
        elif choice == "2":
            mods_menu(paths, input_fn)
        elif choice == "3":
            _run_action(cli.do_build, paths)
        elif choice == "4":
            _run_action(cli.do_launch, paths)
        elif choice == "5":
            doctor_menu(paths, input_fn)
        elif choice == "6":
            _run_action(cli.do_reset, paths)
        else:
            print("Unknown choice.")
