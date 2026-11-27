"""Stock cache tracking: hashing, game version, backup, update detection, restore."""

import hashlib
import plistlib
import shutil
from pathlib import Path


class StockError(Exception):
    pass


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def sha256_or_none(path):
    path = Path(path)
    return sha256_file(path) if path.is_file() else None


def game_version(info_plist):
    """CFBundleShortVersionString from the app bundle, or None if unreadable."""
    try:
        with open(info_plist, "rb") as fh:
            data = plistlib.load(fh)
        return str(data.get("CFBundleShortVersionString")) or None
    except (OSError, plistlib.InvalidFileException, ValueError):
        return None


def read_sha_file(path):
    """The hash from a shasum-format file ("<hex>  <path>"), or None if absent or empty."""
    path = Path(path)
    if not path.is_file():
        return None
    for line in path.read_text(encoding="utf-8").splitlines():
        parts = line.split()
        if parts:
            return parts[0]
    return None


def write_sha_file(paths, digest):
    """Write the stock hash in shasum format, naming the stock backup file."""
    paths.stock_sha_file.write_text(f"{digest}  {paths.stock_backup}\n", encoding="utf-8")


def stock_hash(paths, state):
    """The stock hash: the recorded one, else the hash of the backup file."""
    if state.get("stock_sha256"):
        return state["stock_sha256"]
    return sha256_or_none(paths.stock_backup)


def cache_state(paths, state):
    """Classify the live cache as missing, stock, last build, or unknown."""
    current = sha256_or_none(paths.script_cache)
    if current is None:
        return "missing", current
    if current == stock_hash(paths, state):
        return "stock", current
    last = state.get("last_build") or {}
    if last.get("cache_sha256") and current == last["cache_sha256"]:
        return "last build", current
    return "unknown", current


def effective_stock(paths, state):
    """The stock record as it stands, without writing anything. Used by status.

    Returns (sha256, game_version, note). A backup that has no recorded state yet
    is reported with the hash and version that the next build would record.
    """
    if state.get("stock_sha256"):
        return state["stock_sha256"], state.get("stock_game_version"), "recorded in state"
    if not paths.stock_backup.is_file():
        return None, None, "none"
    digest = sha256_file(paths.stock_backup)
    version = game_version(paths.info_plist)
    recorded = read_sha_file(paths.stock_sha_file)
    if recorded and recorded != digest:
        return digest, version, f"backup does not match {paths.stock_sha_file.name}"
    return digest, version, "from backup, not yet in state (next build records it)"


def _redscript_build_suspected(paths, current, last_built):
    """True when the live cache looks like a redscript build, not the game's own file.

    The cache is a redscript build if this tool built it, or if scc has written the
    cache after the .bk copy (the .bk file is newer than final.redscripts).
    """
    if last_built and current == last_built:
        return True
    bk = paths.script_cache_bk
    return bk.is_file() and bk.stat().st_mtime > paths.script_cache.stat().st_mtime


def _write_stock(paths, state, current, version):
    """Copy the live cache to the stock backup, write its .sha256, record state."""
    paths.backups_dir.mkdir(parents=True, exist_ok=True)
    shutil.copy2(paths.script_cache, paths.stock_backup)
    write_sha_file(paths, current)
    state["stock_sha256"] = current
    state["stock_game_version"] = version


def _move_aside(paths, state):
    """Rename the stock backup and its .sha256 to stock.<old_version>[.sha256]."""
    old_version = state.get("stock_game_version") or "unknown"
    old_copy = paths.backups_dir / f"final.redscripts.stock.{old_version}"
    old_sha = old_copy.with_name(old_copy.name + ".sha256")
    for target in (old_copy, old_sha):
        if target.exists():
            raise StockError(f"cannot move the old backup: {target} already exists")
    paths.stock_backup.rename(old_copy)
    if paths.stock_sha_file.is_file():
        paths.stock_sha_file.rename(old_sha)
    return old_copy


def adopt_backup_record(paths, state, notify):
    """Record an existing stock backup that state does not know about yet.

    Hashes the backup. If the .sha256 file disagrees, fail. Otherwise the hash
    becomes stock_sha256 and the current game version becomes stock_game_version.
    """
    digest = sha256_file(paths.stock_backup)
    recorded = read_sha_file(paths.stock_sha_file)
    if recorded and recorded != digest:
        raise StockError(
            f"stock backup does not match {paths.stock_sha_file.name}. "
            f"Backup sha256 {digest}, file says {recorded}. Nothing was recorded. "
            f"Check {paths.stock_backup} before running build again."
        )
    version = game_version(paths.info_plist)
    state["stock_sha256"] = digest
    state["stock_game_version"] = version
    notify(
        f"Recorded existing stock backup {paths.stock_backup} "
        f"(sha256 {digest[:12]}, game version {version or 'unknown'})."
    )


def ensure_stock(paths, state, notify):
    """Create or check the stock backup. Mutates state; caller saves it.

    1. No stock recorded in state but a backup exists: hash it, check it against
       the .sha256 file, and record it with the current game version.
    2. Game version differs from stock_game_version: a game update. Move the old
       backup to stock.<old_version> and back up the live cache as the new stock.
       Refused if the live cache looks like a redscript build.
    3. Same version, and the live cache matches neither the stock hash nor the
       last build: a foreign or manual build. Print a notice, leave the backup alone.
    """
    version = game_version(paths.info_plist)
    last = state.get("last_build") or {}
    built_hash = last.get("cache_sha256")

    if not paths.script_cache.is_file():
        if paths.stock_backup.is_file():
            adopt_backup_record(paths, state, notify)
            return
        raise StockError(f"script cache is missing and no stock backup exists: {paths.script_cache}")

    current = sha256_file(paths.script_cache)

    if not paths.stock_backup.is_file():
        if built_hash and current == built_hash:
            raise StockError(
                "no stock backup, and the live cache is a cache this tool built. "
                "Restore the game files with Steam (Verify integrity), then run build again."
            )
        paths.backups_dir.mkdir(parents=True, exist_ok=True)
        _write_stock(paths, state, current, version)
        notify(f"Stock cache backed up to {paths.stock_backup} (game version {version or 'unknown'}).")
        return

    if not state.get("stock_sha256"):
        adopt_backup_record(paths, state, notify)

    stock_version = state.get("stock_game_version")
    if version != stock_version:
        if _redscript_build_suspected(paths, current, built_hash):
            raise StockError(
                f"the game version changed ({stock_version or 'unknown'} to {version or 'unknown'}), "
                "but the live cache looks like a redscript build, not the game's own file. "
                "Verify game files in Steam, then run build again."
            )
        old_copy = _move_aside(paths, state)
        _write_stock(paths, state, current, version)
        notify(
            f"Game update detected ({stock_version or 'unknown'} to {version or 'unknown'}). "
            f"Old stock backup kept as {old_copy.name}; new stock backup taken from the live cache."
        )
        return

    stock = state["stock_sha256"]
    if current in (stock, built_hash):
        return
    notify(
        "Notice: the live cache matches neither the stock backup nor the last build. "
        "Treating it as a foreign or manual build. The stock backup was not changed."
    )


def adopt_live_as_stock(paths, state, notify):
    """Back up the live cache as the new stock, for a hotfix that kept the version.

    The caller asks the user for confirmation first. The old backup is moved aside
    as in an update. Refused if the live cache looks like a redscript build.
    """
    if not paths.script_cache.is_file():
        raise StockError(f"script cache is missing, nothing to adopt: {paths.script_cache}")
    current = sha256_file(paths.script_cache)
    built_hash = (state.get("last_build") or {}).get("cache_sha256")
    if _redscript_build_suspected(paths, current, built_hash):
        raise StockError(
            "the live cache looks like a redscript build, not the game's own file. "
            "Refusing to adopt it as stock. Verify game files in Steam, then run build again."
        )
    version = game_version(paths.info_plist)
    if paths.stock_backup.is_file():
        old_copy = _move_aside(paths, state)
        notify(f"Old stock backup kept as {old_copy.name}.")
    _write_stock(paths, state, current, version)
    notify(f"Live cache adopted as stock (sha256 {current[:12]}, game version {version or 'unknown'}).")


def restore_stock(paths, state):
    """Copy the stock backup over script_cache, then verify the hash.

    The .bk file is never used as a source.
    """
    if not paths.stock_backup.is_file():
        raise StockError(f"stock backup is missing: {paths.stock_backup}")
    expected = stock_hash(paths, state)
    if expected and sha256_file(paths.stock_backup) != expected:
        raise StockError(f"stock backup does not match its recorded hash: {paths.stock_backup}")
    paths.script_cache.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(paths.stock_backup, paths.script_cache)
    if sha256_file(paths.script_cache) != sha256_file(paths.stock_backup):
        raise StockError(f"restored cache does not match the stock backup: {paths.script_cache}")
    return paths.script_cache
