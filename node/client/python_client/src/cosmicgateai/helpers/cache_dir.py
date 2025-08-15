import os
import os
import platform
from pathlib import Path

from helpers.hf_progress import tqdm_factory

APP_NAME = "CosmicGateCommunityNet"
def _user_cache_dir() -> Path:
    """
    Return a per-user writable cache root:

        Windows :  %LOCALAPPDATA%\\CosmicGateAI
        macOS   :  ~/Library/Application Support/CosmicGateAI
        Linux   :  $XDG_CACHE_HOME/CosmicGateAI  (or ~/.cache/CosmicGateAI)
    """
    system = platform.system()

    if system == "Windows":
        root = os.getenv("LOCALAPPDATA") or Path.home() / "AppData" / "Local"
        return Path(root) / APP_NAME

    elif system == "Darwin":  # macOS
        return Path.home() / "Library" / "Application Support" / APP_NAME

    else:  # Linux, BSD, etc.
        root = os.getenv("XDG_CACHE_HOME") or Path.home() / ".cache"
        return Path(root) / APP_NAME
