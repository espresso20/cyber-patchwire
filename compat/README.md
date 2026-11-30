# The works-on-Mac list

`mods.json` lists Nexus mods and what players found when they ran them on the
Mac version of Cyberpunk 2077 through PatchWire. PatchWire embeds the file when
it is built and shows the result on a mod's card and row. A result is what one
or two people reported. It is not a guarantee, and PatchWire's own check of a
download still decides whether the mod installs.

## The file

    {"schema": 1, "updated": "2026-11-29", "mods": [ ... ]}

Each entry has these fields:

- `nexus_id`: the number in the mod's Nexus URL. It is unique in the file.
- `name`: the mod's name on Nexus.
- `status`: `works`, `partly` or `broken`.
- `game_version`: the game version the mod was tried on, such as `2.5.0`.
- `patchwire_version`: the PatchWire version used. It can be empty.
- `notes`: one or two plain sentences, up to 500 characters.
- `tested`: the day of the test, as `YYYY-MM-DD`. It is not later than `updated`.

`updated` is the day the file last changed. PatchWire uses the copy with the
newest `updated`, so change it with every entry you add or edit.

## How a report becomes an entry

1. A player opens a mod in PatchWire, clicks It works, Partly works or Doesn't
   work, and the browser opens a new GitHub issue with the mod's name, Nexus id,
   version, game version, PatchWire version and kind filled in. Nothing is sent
   until the player submits the issue on GitHub. The player adds notes there.
2. The issue uses the `compat-report` form in `.github/ISSUE_TEMPLATE`.
3. Adam reads the report, then adds or edits one entry in `mods.json` and
   commits it. The issue is closed with a link to the commit.

## The review rule

Adam merges only results he can reproduce, or that come from two separate
reporters. A single report that Adam cannot reproduce stays in its issue until
a second person reports the same result.

## Checking the file

    go run ./tools/compat-check

The command checks the schema number, the date fields, that each Nexus id
appears once, that each status is one of the three above, and that the text
fields are plain text of a sensible length. `make check` runs the same test.
