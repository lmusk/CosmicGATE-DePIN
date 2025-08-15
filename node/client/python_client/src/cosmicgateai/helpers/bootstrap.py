from __future__ import annotations

import importlib
import logging
import sys, os, io, re, ctypes, subprocess, zipfile, urllib.request, shutil, platform
from pathlib import Path
from typing import Tuple, Optional, Callable

APP_DIR = Path(__file__).resolve().parent
VENDOR  = APP_DIR / "vendored"

def _torch_cache_dir() -> Path:
    """Return a per-user writable directory (LOCALAPPDATA on Windows)."""
    if platform.system() == "Windows":
        root = os.getenv("LOCALAPPDATA") or Path.home() / "AppData" / "Local"
        return Path(root) / "CosmicGateAI" / "torch_cache"
    else:
        return Path.home() / ".myapp_torch"

def _target_dir(flavour: Optional[str]) -> Path:
    """
    • If the wheel was pre-bundled under helpers/vendored/, just return it
      (read-only – no mkdir, no write-test).
    • Otherwise create/return a per-user cache dir that is always writable.
    """
    sub = f"torch_{flavour}" if flavour else "torch_cpu"

    # App-local folder (only if it already exists)
    app_path = (APP_DIR / "vendored" / sub).resolve()
    if app_path.is_dir():
        return app_path         # use bundled wheel, no writing

    # Per-user cache (create if missing)
    user_path = (_torch_cache_dir() / sub).resolve()
    user_path.mkdir(parents=True, exist_ok=True)
    return user_path
# ----------------------------------------------------------------------
# 1. CUDA detection helpers
# ----------------------------------------------------------------------
_NVML_DLL_NAME = "nvml.dll"  # Windows – briefcase bundles x64 only


def _cuda_version_from_nvml() -> Optional[Tuple[int, int]]:
    """
    Return CUDA driver version (major, minor) via NVML, or None.
    """
    try:
        nvml = ctypes.CDLL(_NVML_DLL_NAME)
    except OSError:
        return None

    # nvmlInit() -> nvmlReturn_t
    if nvml.nvmlInit_v2() != 0:
        return None

    # int ver = 0;  nvmlSystemGetCudaDriverVersion(&ver);
    ver = ctypes.c_int()
    if nvml.nvmlSystemGetCudaDriverVersion(ctypes.byref(ver)) != 0:
        nvml.nvmlShutdown()
        return None

    nvml.nvmlShutdown()
    ver_int = ver.value  # e.g. 12020 for 12.2
    major, minor = divmod(ver_int, 1000)
    minor //= 10  # 12020 → (12, 2)
    return major, minor


def _cuda_version_from_nvsmi() -> Optional[Tuple[int, int]]:
    """
    Parse 'nvidia-smi' output for driver/CUDA version.
    Works even if nvml.dll failed to load for permission reasons.
    """
    try:
        out = subprocess.check_output(
            ["nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader"],
            universal_newlines=True, stderr=subprocess.DEVNULL, timeout=2
        )
    except (FileNotFoundError, subprocess.SubprocessError):
        return None

    m = re.match(r"\s*(\d+)\.(\d+)", out.strip())
    if m:
        return int(m.group(1)), int(m.group(2))
    return None


def _cuda_toolkit_version_from_fs() -> Optional[Tuple[int, int]]:
    """
    Probe the installed *Toolkit* (SDK) by looking at
    C:\\Program Files\\NVIDIA GPU Computing Toolkit\\CUDA\\v*\\version.txt
    """
    base = os.environ.get("CUDA_PATH") or r"C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA"
    if not os.path.isdir(base):
        return None
    # collect versions like v12.1, v11.8 …
    versions = []
    for name in os.listdir(base):
        m = re.match(r"v(\d+)\.(\d+)", name)
        if m:
            versions.append((int(m.group(1)), int(m.group(2))))
    return max(versions, default=None)


def detect_cuda() -> Tuple[bool, Optional[Tuple[int, int]]]:
    """
    Return (has_cuda_hw, (major, minor)|None)
    """
    for probe in (_cuda_version_from_nvml,
                  _cuda_version_from_nvsmi,
                  _cuda_toolkit_version_from_fs):
        vers = probe()
        if vers:
            return True, vers
    return False, None  # no CUDA hardware/toolkit found


# ----------------------------------------------------------------------
# 2. Wheel mapping & downloader
# ----------------------------------------------------------------------
def _python_tag() -> str:
    return f"cp{sys.version_info.major}{sys.version_info.minor}-cp{sys.version_info.major}{sys.version_info.minor}-win_amd64"


# pick the *highest* wheel we know that is <= detected CUDA version
CUDA_WHEEL_MAP = [
    ((12, 8), "cu128"),
    ((12, 6), "cu126"),
    ((12, 1), "cu121"),
    ((12, 0), "cu121"),
    ((11, 8), "cu118"),
    ((11, 7), "cu117"),
]


def _pick_cuda_flavour(vers: Tuple[int, int]) -> Optional[str]:
    for (req_major, req_minor), flavour in CUDA_WHEEL_MAP:
        if vers >= (req_major, req_minor):
            return flavour
    return None


def _torch_url(cuda_flavour: Optional[str]) -> str:
    base = "https://download.pytorch.org/whl"
    tag = _python_tag()
    if cuda_flavour:
        return f"{base}/{cuda_flavour}/torch-2.7.0%2B{cuda_flavour}-{tag}.whl"
    else:
        return f"{base}/cpu/torch-2.7.0%2Bcpu-{tag}.whl"


class TorchDownloadError(RuntimeError):
    pass

def _download_and_extract(url: str, dest: Path,
                          progress_cb: Callable[[int, int], None] | None = None):
    logging.info(f"Downloading {url.split('/')[-1]} …")
    try:
        dest.mkdir(parents=True, exist_ok=True)
        with urllib.request.urlopen(url, timeout=30) as r:
            total = int(r.headers.get("Content-Length", 0))
            buf   = io.BytesIO(); done = 0; chunk = 1 << 20   # 1 MiB
            while True:
                data = r.read(chunk)
                if not data:
                    break
                buf.write(data); done += len(data)
                if progress_cb:
                    progress_cb(done, total)
            with zipfile.ZipFile(buf) as z:
                z.extractall(dest)
    except PermissionError as exc:
        raise TorchDownloadError(
            f"No write permission in:\n{dest}\n"
            "Run as Administrator or install outside 'Program Files'.") from exc
    except Exception as exc:
        raise TorchDownloadError(f"Failed to download {url}\n\n{exc}") from exc
    logging.info(f"Extracted wheel to {dest}")


# ----------------------------------------------------------------------
# 3. Public entry point
# ----------------------------------------------------------------------
def _home_cache(tag: str) -> Path:
    """~/.myapp_torch/<tag>  (Linux/macOS)"""
    return Path.home() / ".myapp_torch" / tag

def ensure_torch(status_cb: Callable[[str], None] | None = None, progress_cb=None):
    """
    Make sure 'torch' is importable.

    • Windows  : same logic you already had.
    • macOS    : Briefcase ships torch, so just import & return.
    • Linux    : tries import first; if missing downloads GPU or CPU wheel
                 into ~/.myapp_torch/, then imports.
    """
    # ── macOS / Linux fast-path ───────────────────────────────────────────

    system = platform.system()

    # ── Windows  (unchanged) ──────────────────────────────────────────────
    if system == "Windows":
        has_cuda, cuda_ver = detect_cuda()
        flavour   = _pick_cuda_flavour(cuda_ver) if has_cuda and cuda_ver else None
        target = _target_dir(flavour)
        logging.info(f"Detected CUDA version: {cuda_ver}, flavour: {flavour}")
        if not target.exists() or not any(target.iterdir()):
            _download_and_extract(_torch_url(flavour), target, progress_cb=progress_cb)

        sys.path.insert(0, str(target))

    # ── Linux / macOS fallback (download to home cache) ───────────────────
    else:
        try:
            return importlib.import_module("torch")
        except ModuleNotFoundError:
            pass  # we'll handle it below
        has_cuda, cuda_ver = detect_cuda()
        flavour   = _pick_cuda_flavour(cuda_ver) if has_cuda and cuda_ver else None
        py_tag    = f"{sys.version_info.major}{sys.version_info.minor}"
        cache_tag = f"torch_{('gpu_'+flavour) if flavour else 'cpu'}_{py_tag}"
        target = _target_dir(flavour)
        logging.debug(f"Checking cache dir: {target} for Torch installation")
        if not target.is_dir():                             # first run only
            url = _torch_url(flavour)                       # reuse helper
            print(f"Downloading {url.split('/')[-1]} …")
            _download_and_extract(url, target)

        sys.path.insert(0, str(target))

    # ── import & return ───────────────────────────────────────────────────
    torch = importlib.import_module("torch")
    logging.info(f"Loaded PyTorch {torch.__version__}, CUDA available: {torch.cuda.is_available()}")
    return torch
