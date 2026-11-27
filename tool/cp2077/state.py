"""state/state.json: stock and build records. Written atomically."""

import json
import os
import tempfile
from pathlib import Path


def empty_state():
    return {
        "stock_sha256": None,
        "stock_game_version": None,
        "last_build": None,
        "last_launch": None,
    }


def load_state(paths):
    if not paths.state_file.exists():
        return empty_state()
    data = json.loads(paths.state_file.read_text(encoding="utf-8"))
    base = empty_state()
    base.update(data)
    return base


def save_state(paths, state):
    """Write to a temp file in the same folder, then os.replace it into place."""
    paths.state_dir.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=paths.state_dir, prefix=".state-", suffix=".tmp")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(state, fh, indent=2, sort_keys=True)
            fh.write("\n")
        os.replace(tmp, paths.state_file)
    except BaseException:
        Path(tmp).unlink(missing_ok=True)
        raise
