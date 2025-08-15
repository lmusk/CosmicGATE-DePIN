from __future__ import annotations
import json, os, platform, shutil, subprocess, sys, re
from typing import Dict, Optional, Tuple

# ────────────────────────── helpers ──────────────────────────
def _to_gb(bytes_: int) -> int:
    """Round byte value to full GiB."""
    return round(bytes_ / 2**30)


def _ram_linux() -> int:
    try:
        with open("/proc/meminfo", "r", encoding="utf8") as fh:
            for line in fh:
                if line.startswith("MemTotal:"):
                    kb = int(line.split()[1])
                    return _to_gb(kb * 1024)
    except Exception:
        pass
    return 0


def _ram_macos() -> int:
    try:
        out = subprocess.check_output(["sysctl", "-n", "hw.memsize"], text=True)
        return _to_gb(int(out.strip()))
    except Exception:
        return 0


def _ram_windows() -> int:
    try:
        import ctypes, ctypes.wintypes as wt

        class MEMORYSTATUS(ctypes.Structure):
            _fields_ = [
                ("dwLength", wt.DWORD),
                ("dwMemoryLoad", wt.DWORD),
                ("ullTotalPhys", ctypes.c_uint64),
                ("ullAvailPhys", ctypes.c_uint64),
                ("ullTotalPageFile", ctypes.c_uint64),
                ("ullAvailPageFile", ctypes.c_uint64),
                ("ullTotalVirtual", ctypes.c_uint64),
                ("ullAvailVirtual", ctypes.c_uint64),
                ("sullAvailExtendedVirtual", ctypes.c_uint64),
            ]

        stat = MEMORYSTATUS()
        stat.dwLength = ctypes.sizeof(MEMORYSTATUS)
        ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(stat))
        return _to_gb(stat.ullTotalPhys)
    except Exception:
        return 0


def _ram_fallback() -> int:
    return (
        _ram_linux()
        if sys.platform.startswith("linux")
        else _ram_macos()
        if sys.platform == "darwin"
        else _ram_windows()
    )


def _arch_id() -> int:
    machine = platform.machine().lower()
    if machine in ("x86_64", "amd64"):
        return 1
    if machine in ("aarch64", "arm64"):
        return 2
    return 3


def _os_id() -> int:
    # 1-Windows,2-mac,3-linux
    if sys.platform.startswith("win"):
        return 1
    if sys.platform == "darwin":
        return 2
    if sys.platform.startswith("linux"):
        return 3
    return 4  # other

# ─────────────────────────── GPU / VRAM ──────────────────────────


def _cuda_available() -> bool:
    try:
        import torch
        return torch.cuda.is_available()
    except Exception:
        return False


def _mps_available() -> bool:
    try:
        import torch
        return hasattr(torch.backends, "mps") and torch.backends.mps.is_available()
    except Exception:
        return False


def _rocm_available() -> bool:
    # simple probe: presence of /opt/rocm
    return os.path.isdir("/opt/rocm")


def _vram_nvidia() -> int:
    try:
        out = subprocess.check_output([
            "nvidia-smi",
            "--query-gpu=memory.total",
            "--format=csv,noheader,nounits",
        ], text=True, stderr=subprocess.DEVNULL)
        mb = int(out.strip().split()[0])
        return _to_gb(mb * 1024 * 1024)
    except Exception:
        return 0

# ───────────────────── public API ───────────────────────────────

def node_spec_dict() -> dict[str, int | None]:
    cpu_cores = os.cpu_count() or 1
    ram_gb = _ram_fallback() or 16
    disk_gb = _to_gb(shutil.disk_usage(os.path.expanduser("~")).total) or 128

    # GPU detection
    if _cuda_available():
        gpu = 1
    elif _mps_available():
        gpu = 2
    elif _rocm_available():
        gpu = 3
    else:
        # default to Intel integrated
        gpu = 4

    # VRAM determination
    if gpu == 1:
        vram = _vram_nvidia()
    elif gpu == 2:
        # 75% of system RAM
        vram = round(ram_gb * 0.75)
    else:
        # ROCm and Intel share system RAM: assume half
        vram = round(ram_gb * 0.5)

    return {
        "gpu": gpu,
        "cpu": cpu_cores,
        "memory": ram_gb,
        "vram": vram,
        "storage": disk_gb,
        "os": _os_id(),
        "arch": _arch_id(),
    }


def node_spec_json() -> str:
    spec = node_spec_dict()
    print("[Hardware] node spec:", spec)
    return json.dumps(spec)