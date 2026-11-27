"""Doctor subcommands. Not implemented yet; part 2 fills these in."""

SUBCOMMANDS = ("check", "logs", "crash", "safe", "bisect")


def run(name, abort=False, notify=print):
    if name not in SUBCOMMANDS:
        raise ValueError(f"unknown doctor subcommand: {name}")
    notify("Not implemented yet.")
    return 0
