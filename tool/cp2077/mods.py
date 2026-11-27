"""Mod discovery, hashing, deploy, and the mod management actions."""

import hashlib
import json
import re
import shutil
from dataclasses import dataclass, field
from pathlib import Path

NAME_RE = re.compile(r"^[a-z0-9][a-z0-9_-]*$")


@dataclass
class Mod:
    name: str
    path: Path
    description: str = ""
    enabled: bool = True
    reds_files: list = field(default_factory=list)  # relative POSIX paths
    sha256: str = ""


@dataclass
class Invalid:
    name: str
    reason: str


def hash_mod(mod_path, reds_files):
    """Hash of every .reds file: relative path plus content, in sorted order."""
    h = hashlib.sha256()
    for rel in sorted(reds_files):
        h.update(rel.encode("utf-8"))
        h.update(b"\0")
        h.update((mod_path / rel).read_bytes())
        h.update(b"\0")
    return h.hexdigest()


def read_mod_json(mod_path):
    """Return (description, enabled). Missing file means enabled, empty description."""
    meta = mod_path / "mod.json"
    if not meta.exists():
        return "", True
    data = json.loads(meta.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("mod.json must contain a JSON object")
    return str(data.get("description", "")), bool(data.get("enabled", True))


def write_mod_json(mod_path, description, enabled):
    """Set description and enabled. Other keys (such as settings) are kept."""
    meta = mod_path / "mod.json"
    data = json.loads(meta.read_text(encoding="utf-8")) if meta.exists() else {}
    data.update({"description": description, "enabled": enabled})
    meta.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


GENERATED = "zz_settings.reds"
SETTING_TYPES = {"float": "Float", "int": "Int32", "bool": "Bool"}


def read_settings(mod_path):
    """The "settings" object from mod.json, or {} when the mod declares none."""
    meta = mod_path / "mod.json"
    if not meta.exists():
        return {}
    data = json.loads(meta.read_text(encoding="utf-8"))
    settings = data.get("settings") if isinstance(data, dict) else None
    return settings if isinstance(settings, dict) else {}


def _setting_literal(spec):
    value = spec["default"]
    if spec["type"] == "bool":
        return "true" if value else "false"
    if spec["type"] == "int":
        return str(int(value))
    text = repr(float(value))
    return text if "." in text else text + ".0"


def settings_reds(name, settings):
    """Text of zz_settings.reds. Only the declared defaults are written, not the values in config/settings.json."""
    text = f"module CP2077.{pascal_name(name)}\n"
    for key in sorted(settings):
        spec = settings[key]
        func = "".join(part.capitalize() for part in key.split("_") if part)
        text += (
            f"\npublic func Setting{func}() -> {SETTING_TYPES[spec['type']]} {{\n"
            f"  return {_setting_literal(spec)};\n}}\n"
        )
    return text


def discover(mods_dir):
    """Return (valid mods sorted by name, invalid entries)."""
    valid, invalid = [], []
    if not mods_dir.exists():
        return valid, invalid
    for entry in sorted(mods_dir.iterdir()):
        if not entry.is_dir() or entry.name.startswith("."):
            continue
        if not NAME_RE.match(entry.name):
            invalid.append(Invalid(entry.name, "name does not match ^[a-z0-9][a-z0-9_-]*$"))
            continue
        reds = sorted(
            p.relative_to(entry).as_posix() for p in entry.rglob("*.reds") if p.is_file()
        )
        if not reds:
            invalid.append(Invalid(entry.name, "no .reds files"))
            continue
        try:
            description, enabled = read_mod_json(entry)
        except (ValueError, json.JSONDecodeError) as exc:
            invalid.append(Invalid(entry.name, f"mod.json is unreadable: {exc}"))
            continue
        valid.append(
            Mod(
                name=entry.name,
                path=entry,
                description=description,
                enabled=enabled,
                reds_files=reds,
                sha256=hash_mod(entry, reds),
            )
        )
    return valid, invalid


def enabled_mods(mods_dir):
    valid, _ = discover(mods_dir)
    return [m for m in valid if m.enabled]


def enabled_signature(mods):
    """Map of enabled mod name to its file hash, for state and skip checks."""
    return {m.name: m.sha256 for m in mods}


def deploy(owned_scripts, mods):
    """Make owned_scripts hold exactly the given enabled mods, .reds files only.

    Entries that are not in the enabled set are deleted. Each enabled mod's
    folder is removed and recopied, so stale files inside it are deleted too.
    Returns (copied_files, removed_entries) as lists of strings.
    """
    owned_scripts.mkdir(parents=True, exist_ok=True)
    wanted = {m.name for m in mods}
    removed, copied = [], []
    for entry in sorted(owned_scripts.iterdir()):
        if entry.name not in wanted:
            _remove(entry)
            removed.append(str(entry))
    for mod in mods:
        dst = owned_scripts / mod.name
        if dst.exists() or dst.is_symlink():
            _remove(dst)
        dst.mkdir()
        for rel in mod.reds_files:
            target = dst / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(mod.path / rel, target)
            copied.append(str(target))
    return copied, removed


def _remove(path):
    if path.is_dir() and not path.is_symlink():
        shutil.rmtree(path)
    else:
        path.unlink()


def validate_name(name):
    if not NAME_RE.match(name or ""):
        raise ValueError(f"invalid mod name '{name}': use lowercase letters, digits, '_' or '-', starting with a letter or digit")


def pascal_name(name):
    """PascalCase module name. A leading digit gets an "M" prefix (2fast -> M2fast)."""
    result = "".join(part.capitalize() for part in re.split(r"[-_]", name) if part)
    if result[:1].isdigit():
        result = "M" + result
    return result


TEMPLATE = """// {description}
// Mod: {name}

module CP2077.{pascal}

// Example, uncomment and edit:
// @wrapMethod(PlayerPuppet)
// protected cb func OnGameAttached() -> Bool {{
//   let result = wrappedMethod();
//   return result;
// }}
"""


def new_mod(mods_dir, name, description):
    validate_name(name)
    path = mods_dir / name
    if path.exists():
        raise FileExistsError(f"mods/{name} already exists")
    path.mkdir(parents=True)
    write_mod_json(path, description, True)
    (path / f"{name}.reds").write_text(
        TEMPLATE.format(description=description or name, name=name, pascal=pascal_name(name)),
        encoding="utf-8",
    )
    return path


def set_enabled(mods_dir, name, enabled):
    path = mods_dir / name
    if not path.is_dir():
        raise FileNotFoundError(f"no mod named '{name}' in mods/")
    description, _ = read_mod_json(path)
    write_mod_json(path, description, enabled)
    return path / "mod.json"


def show_files(mods_dir, name):
    path = mods_dir / name
    if not path.is_dir():
        raise FileNotFoundError(f"no mod named '{name}' in mods/")
    return sorted(p.relative_to(path).as_posix() for p in path.rglob("*") if p.is_file())
