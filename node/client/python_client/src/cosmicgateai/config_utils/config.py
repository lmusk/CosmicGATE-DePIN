import json
import os
import sys
import zipfile
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, Any

APP_NAME = "CosmicGateCommunityNet"
CFG_VERSION = 6  # ← bump → old file will be purged
LEGACY_MODEL_KEY = "__legacy__"
_was_updated = False


# ─────────────────── paths ────────────────────────────────────────────
def _config_root() -> Path:
    if sys.platform == "darwin":
        return Path.home() / "Library" / "Application Support" / APP_NAME
    elif sys.platform == "win32":
        return Path(os.getenv("APPDATA")) / APP_NAME
    else:
        return Path(os.getenv("XDG_CONFIG_HOME", Path.home() / ".config")) / APP_NAME


CONFIG_ZIP = _config_root() / "cgcn_cfg.datz"  # opaque name
_ZIP_ENTRY = "cfg.json"  # file inside archive


# ─────────────────── dataclass ────────────────────────────────────────
@dataclass
class Config:
    node_name: str = ""
    wallet: str = ""
    pub_key: str = ""

    def as_json(self) -> Dict[str, str]:
        return {"node_name": self.node_name, "wallet": self.wallet, "pub_key": self.pub_key}


# ─────────────────── low-level I/O helpers ────────────────────────────
def _read_zip() -> Dict[str, Any]:
    if not CONFIG_ZIP.is_file():
        return {}
    try:
        with zipfile.ZipFile(CONFIG_ZIP, "r") as z:
            with z.open(_ZIP_ENTRY) as f:
                return json.load(f)
    except Exception:
        # corrupted zip ⇒ wipe
        CONFIG_ZIP.unlink(missing_ok=True)
        return {}


def _write_zip(payload: Dict[str, Any]) -> None:
    CONFIG_ZIP.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(CONFIG_ZIP, "w", compression=zipfile.ZIP_DEFLATED) as z:
        z.writestr(_ZIP_ENTRY, json.dumps(payload, indent=2))


# ─────────────────── migration / version purge ───────────────────────
def _load_all() -> Dict[str, Any]:
    global _was_updated  # we modify the flag

    raw = _read_zip()
    if raw.get("version") == CFG_VERSION:
        return raw  # up-to-date

    # ---- migration logic ---------------------------------------------------
    if raw.get("version") == 3:
        wallet = ""
        for entry in raw.get("models", {}).values():
            if not wallet and entry.get("wallet"):
                wallet = entry.pop("wallet")
        raw["wallet"] = wallet
    else:
        raw = {"models": {}}

    raw["version"] = CFG_VERSION
    _write_zip(raw)
    _was_updated = True
    return raw


# === public helpers ==========================================================
def get_wallet() -> str:
    return _load_all().get("wallet", "")


def save_wallet(wallet: str) -> None:
    raw = _load_all()
    raw["wallet"] = wallet
    _write_zip(raw)


def get_pub_key() -> str:
    return _load_all().get("pub_key", "")


def save_pub_key(pub_key: str) -> None:
    print(f"Saving node pubkey: {pub_key}")
    raw = _load_all()
    raw["pub_key"] = pub_key
    _write_zip(raw)


def needs_enrollment(model_id: str) -> bool:
    raw = _load_all()
    node = raw.get("models", {}).get(model_id, {}).get("node_name", "")
    return not node or not raw.get("wallet")


def load_config(model_id: str) -> Config:
    raw = _load_all()
    node = raw.get("models", {}).get(model_id, {}).get("node_name", "")
    wallet = raw.get("wallet", "")
    return Config(node_name=node, wallet=wallet)


def save_config(model_id: str, cfg: Config) -> None:
    raw = _load_all()
    raw.setdefault("models", {})[model_id] = {"node_name": cfg.node_name}
    if cfg.wallet:  # optional convenience
        raw["wallet"] = cfg.wallet
    if cfg.pub_key:  # optional convenience
        raw["pub_key"] = cfg.pub_key
    raw["version"] = CFG_VERSION
    _write_zip(raw)


def delete_all() -> None:
    """
    Irrevocably remove the on-disk configuration archive.

    After calling this, all saved wallets and node names are lost.
    The next read will recreate a fresh, empty config (version tag preserved).
    """
    if CONFIG_ZIP.is_file():
        CONFIG_ZIP.unlink()


def was_updated() -> bool:
    """
    Return True exactly once after the config archive has been rewritten
    (i.e. when CFG_VERSION changed or migration ran).
    """
    global _was_updated
    _load_all()  # may set the flag
    updated, _was_updated = _was_updated, False
    return updated
