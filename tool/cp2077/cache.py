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


def ensure_stock(paths, state, notify):
    """Create or refresh the stock backup. Mutates state; caller saves it.

    1. No backup yet: copy the current cache as stock, unless it is a cache
       this tool built (then there is no stock copy to take).
    2. Backup exists and the cache matches neither the stock hash nor the last
       built hash: the game was updated or repaired. Move the old backup to
       stock.<old_version> and take the current cache as the new stock.
    """
    if not paths.script_cache.is_file():
        if paths.stock_backup.is_file():
            return
        raise StockError(f"script cache is missing and no stock backup exists: {paths.script_cache}")

    current = sha256_file(paths.script_cache)
    version = game_version(paths.info_plist)
    last = state.get("last_build") or {}
    built_hash = last.get("cache_sha256")

    if not paths.stock_backup.is_file():
        if built_hash and current == built_hash:
            raise StockError(
                "no stock backup, and the live cache is a cache this tool built. "
                "Restore the game files with Steam (Verify integrity), then run build again."
            )
        paths.backups_dir.mkdir(parents=True, exist_ok=True)
        shutil.copy2(paths.script_cache, paths.stock_backup)
        state["stock_sha256"] = current
        state["stock_game_version"] = version
        notify(f"Stock cache backed up to {paths.stock_backup} (game version {version or 'unknown'}).")
        return

    stock = stock_hash(paths, state)
    if current in (stock, built_hash):
        return

    old_version = state.get("stock_game_version") or "unknown"
    old_copy = paths.backups_dir / f"final.redscripts.stock.{old_version}"
    if old_copy.exists():
        raise StockError(f"cannot move the old backup: {old_copy} already exists")
    paths.stock_backup.rename(old_copy)
    shutil.copy2(paths.script_cache, paths.stock_backup)
    state["stock_sha256"] = current
    state["stock_game_version"] = version
    notify(
        f"Game cache changed (update or repair detected). Old stock backup kept as {old_copy.name}; "
        f"new stock backup taken from the current cache (game version {version or 'unknown'})."
    )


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
