"""Paths and configuration for cp2077.

Precedence, highest first: environment variables (CP2077_GAME_DIR, CP2077_SCC),
then config.local.json at the repo root, then the defaults below.
"""

import json
import os
from dataclasses import dataclass
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent.parent
DEFAULT_GAME_DIR = Path.home() / "Library/Application Support/Steam/steamapps/common/Cyberpunk 2077"
DEFAULT_USER_DATA = Path.home() / "Library/Application Support/CD Projekt Red/Cyberpunk 2077"
DEFAULT_CRASH_REPORTS = Path.home() / "Library/Logs/DiagnosticReports"
STEAM_LAUNCH_URL = "steam://rungameid/1091500"  # launch options (-skipStartScreen) are set in Steam, not passed here
BUILD_TIMEOUT_S = 180
MIN_FREE_BYTES = 2 * 1024 ** 3


@dataclass(frozen=True)
class Paths:
    repo: Path
    game_dir: Path
    scc: Path
    scripts_root: Path
    owned_scripts: Path
    script_cache: Path
    script_cache_bk: Path
    dylib: Path
    info_plist: Path
    user_data: Path
    crash_reports: Path
    mods_dir: Path
    backups_dir: Path
    stock_backup: Path
    stock_sha_file: Path
    state_file: Path
    state_dir: Path
    reports_dir: Path
    logs_dir: Path
    tool_log: Path
    steam_launch_url: str = STEAM_LAUNCH_URL


def build_paths(repo, game_dir, scc=None, user_data=None, crash_reports=None):
    """Derive every path from the repo and game folders. Pure; used by tests."""
    repo = Path(repo)
    game_dir = Path(game_dir)
    scripts_root = game_dir / "r6" / "scripts"
    cache_dir = game_dir / "r6" / "cache"
    backups_dir = repo / "backups"
    return Paths(
        repo=repo,
        game_dir=game_dir,
        scc=Path(scc) if scc else game_dir / "engine" / "tools" / "scc",
        scripts_root=scripts_root,
        owned_scripts=scripts_root / "cp2077",
        script_cache=cache_dir / "final.redscripts",
        script_cache_bk=cache_dir / "final.redscripts.bk",
        dylib=game_dir / "engine" / "tools" / "libscc_lib.dylib",
        info_plist=game_dir / "Cyberpunk2077.app" / "Contents" / "Info.plist",
        user_data=Path(user_data) if user_data else DEFAULT_USER_DATA,
        crash_reports=Path(crash_reports) if crash_reports else DEFAULT_CRASH_REPORTS,
        mods_dir=repo / "mods",
        backups_dir=backups_dir,
        stock_backup=backups_dir / "final.redscripts.stock",
        stock_sha_file=backups_dir / "final.redscripts.stock.sha256",
        state_file=repo / "state" / "state.json",
        state_dir=repo / "state",
        reports_dir=repo / "reports",
        logs_dir=repo / "logs",
        tool_log=repo / "logs" / "cp2077.log",
    )


def load_paths(repo=REPO, environ=None):
    """Resolve paths from defaults, config.local.json and environment."""
    env = os.environ if environ is None else environ
    repo = Path(repo)
    cfg = {}
    cfg_file = repo / "config.local.json"
    if cfg_file.exists():
        cfg = json.loads(cfg_file.read_text(encoding="utf-8"))

    game_dir = Path(cfg.get("game_dir", DEFAULT_GAME_DIR)).expanduser()
    scc = cfg.get("scc")
    if "CP2077_GAME_DIR" in env:
        game_dir = Path(env["CP2077_GAME_DIR"]).expanduser()
    if "CP2077_SCC" in env:
        scc = env["CP2077_SCC"]
    if scc:
        scc = str(Path(scc).expanduser())
    return build_paths(repo, game_dir, scc=scc)
