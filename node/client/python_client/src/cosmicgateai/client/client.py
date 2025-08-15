# node_client_async.py – GUI-first version with async PyTorch bootstrap
# -----------------------------------------------------------------------------
# This file is a refactor of the original node client so that:
#   1.   The GUI main window can appear immediately.
#   2.   The potentially slow PyTorch download/unpack runs in a worker thread.
#   3.   Progress messages are pushed to `ui_update_queue` so the UI can inform
#        the user (e.g. splash screen, status bar, progress dialog …).
# -----------------------------------------------------------------------------

from __future__ import annotations

import importlib
import json
import logging
import os
import platform
import queue
import threading
import time
from pathlib import Path
from typing import Optional, Dict, Any, List
from helpers.hf_progress import tqdm_factory

import grpc
import psutil
# ──────────────────────────────────────────────────────────────────────────────
# 3rd-party & local imports that **do not require torch**
# ──────────────────────────────────────────────────────────────────────────────
from config_utils.config import needs_enrollment, load_config, save_config, Config
from enroll.enroll_client import EnrollmentClient
from grpc_gen.protoFile_pb2 import DirectorMessage, NodeMessage
from grpc_gen.protoFile_pb2_grpc import DirectorServiceStub
from helpers.inference import make_lightning_post, make_scheduler_post, with_memory_opts
from helpers.queues import ui_update_queue
from models_repo.models_catalog import candidates, get_by_id
from huggingface_hub import snapshot_download

from sol_client.sol_client import init_solana_client

# ---------------------------------------------------------------------------
# Declare a global placeholder so modules/functions can reference `torch`
# after the bootstrap completes. (Will be overwritten with the real module.)
# ---------------------------------------------------------------------------
APP_NAME = "CosmicGateCommunityNet"          # change once here
torch = None  # type: ignore[assignment]

BATCH_SIZE = 20  # tune for your GPU / model
MAX_WAIT_SEC = 0.2  # how long to wait for more jobs before running


# ---------------------------------------------------------------------------
# Helper functions that use torch only *after* it is ready
# ---------------------------------------------------------------------------

def get_preferred_device() -> str:
    """Choose CUDA → MPS → CPU in that order."""
    global torch
    if torch is None:
        return "cpu"  # shouldn’t happen, but keeps mypy happy
    if torch.cuda.is_available():
        return "cuda"
    if hasattr(torch.backends, "mps") and torch.backends.mps.is_available():
        return "mps"
    return "cpu"


def free_device_memory(device: str) -> None:
    global torch
    if torch is None:
        return
    if device == "cuda":
        torch.cuda.empty_cache()
    elif device == "mps":
        torch.mps.empty_cache()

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

    else:                     # Linux, BSD, etc.
        root = os.getenv("XDG_CACHE_HOME") or Path.home() / ".cache"
        return Path(root) / APP_NAME


def total_vram_gb() -> float:
    """
    • CUDA   → real GPU VRAM in GiB (unchanged).
    • macOS  → pretend-VRAM = (system RAM − 25 %)   ≈ memory MPS can use.
    • else   → 0.0
    """
    global torch

    # ——— CUDA path ————————————————————————————————
    if torch is not None and torch.cuda.is_available():
        try:
            total_bytes = torch.cuda.get_device_properties(0).total_memory
            return total_bytes / (1024 ** 3)
        except Exception:
            pass  # fall through to 0.0

    # ——— Apple-Silicon / MPS path ————————————————
    if platform.system() == "Darwin" and getattr(torch.backends, "mps", None):
        if torch.backends.mps.is_available():
            total_ram = psutil.virtual_memory().total
            usable = total_ram * 0.75  # keep 25 % for the OS
            return usable / (1024 ** 3)

    # ——— default ————————————————————————————————
    return 0.0


# ---------------------------------------------------------------------------
# NodeClient – identical to previous implementation except where noted
# ---------------------------------------------------------------------------
class NodeClient:
    def __init__(self, node_id: str, gpu_batch: int = 2):
        self.node_id = node_id
        self.channel: Optional[grpc.Channel] = None
        self._job_q: "queue.Queue[tuple[dict, str]]" = queue.Queue()
        self.stub: Optional[DirectorServiceStub] = None
        self._batch_thread: Optional[threading.Thread] = None
        self.map_history: dict = {}

        self._send_queue: queue.Queue[Optional[NodeMessage]] = queue.Queue()
        self._response_iterator = None
        self._running = True
        self._grpc_error: Optional[grpc.RpcError] = None
        self._lock = threading.Lock()
        self.gpu_batch = gpu_batch
        self.default_steps = 8

        self.pipe = None
        self.is_flux = False

    @property
    def busy(self) -> bool:
        """True when the in-flight queue has at least BATCH_SIZE jobs."""
        return self._job_q.qsize() >= BATCH_SIZE

    def connect(self, server_address: str):
        self.channel = grpc.insecure_channel(
            server_address,
            options=[
                ("grpc.keepalive_time_ms", 20000),
                ("grpc.keepalive_timeout_ms", 10000),
                ("grpc.keepalive_permit_without_calls", 1),
            ],
        )
        self.stub = DirectorServiceStub(self.channel)
        self._running = True
        self._response_iterator = self.stub.NodeStream(self.request_generator())

        self._reader_thread = threading.Thread(
            target=self._read_incoming_messages, daemon=True
        )
        self._reader_thread.start()
        logging.info("[NodeClient] Connected to server. gRPC stream established.")

    def request_generator(self):
        while self._running:
            try:
                msg = self._send_queue.get(timeout=0.5)
            except queue.Empty:
                continue
            if msg is None:
                break
            yield msg

    def _read_incoming_messages(self):
        try:
            for msg in self._response_iterator:
                self.handle_incoming_message(msg)
        except grpc.RpcError as e:
            self._grpc_error = e
        finally:
            self._running = False
            if self.channel is not None:
                self.channel.close()
                self.channel = None

    # ---------------------------------------------------------------------
    # Diffusion logic – references the *global* torch & the pipeline set later
    # ---------------------------------------------------------------------
    def handle_incoming_message(self, msg: DirectorMessage):
        if msg.command == "generate":
            try:
                cfg = json.loads(msg.prompt_json)
            except json.JSONDecodeError:
                self._reply_error(msg.job_id, "Invalid JSON")
                return

            # enqueue instead of spinning a new thread ------------------------ ▶ CHANGED
            self._job_q.put((cfg, msg.job_id))
            logging.info(f"[NodeClient] Received command {msg.command}, job_id: {msg.job_id}")
            ui_update_queue.put(("generating", None))
            # start batch worker on first job -------------------------------- ▶ NEW
            if self._batch_thread is None or not self._batch_thread.is_alive():
                self._batch_thread = threading.Thread(
                    target=self._batch_loop, daemon=True
                )
                self._batch_thread.start()

            # Ack immediately
            self.send(NodeMessage(node_id=self.node_id, status=2, job_id=msg.job_id))
        elif msg.command == "ping":
            print("[NodeClient] Ping received")
        else:
            print(f"[NodeClient] Unknown command: {msg.command}")

    def _reply_error(self, job_id: str, message: str):
        self.send(
            NodeMessage(
                node_id=self.node_id, job_id=job_id, status=3, result=message.encode()
            )
        )

    def _batch_loop(self):
        """
        Pull up to *gpu_batch* jobs, run one forward pass, fan-out results.
        """
        global torch
        while self._running:
            try:
                cfg0, id0 = self._job_q.get(timeout=1.0)
            except queue.Empty:
                continue

            batch_cfgs = [cfg0]
            job_ids = [id0]

            # collect *only* up to gpu_batch (or until timeout)
            start = time.time()
            while len(batch_cfgs) < self.gpu_batch:
                try:
                    timeout = MAX_WAIT_SEC - (time.time() - start)
                    if timeout <= 0:
                        break
                    cfg, jid = self._job_q.get(timeout=timeout)
                    batch_cfgs.append(cfg)
                    job_ids.append(jid)
                except queue.Empty:
                    break

            # ---------- collate ----------
            prompts = [c.get("positive_prompt", "") for c in batch_cfgs]
            negative_prompts = [c.get("negative_prompt", "") for c in batch_cfgs]
            steps = batch_cfgs[0].get("num_inference_steps", self.default_steps)
            guidance = batch_cfgs[0].get(
                "guidance_scale",
                getattr(self, "default_guidance", 0.0)
            )
            height = batch_cfgs[0].get("height", 1024)
            width = batch_cfgs[0].get("width", 1024)

            generators = [
                None if c.get("seed") is None else
                torch.Generator(self.pipe.device.type).manual_seed(c["seed"])
                for c in batch_cfgs
            ]

            # ---------- forward ----------
            try:
                if self.is_flux:
                    imgs = self.pipe(
                        prompt=prompts,
                        guidance_scale=guidance,
                        num_inference_steps=steps,
                        max_sequence_length=256,
                        generator=generators,
                    ).images
                else:
                    imgs = self.pipe(
                        prompt=prompts,
                        negative_prompt=negative_prompts,
                        num_inference_steps=steps,
                        guidance_scale=guidance,
                        height=height,
                        width=width,
                        generator=generators,
                    ).images
            except Exception as e:
                for jid in job_ids:
                    self._reply_error(jid, f"Inference error: {e}")
                logging.exception("[ERROR] Inference failed")
                continue

            # ---------- fan-out ----------
            import io
            for img, jid in zip(imgs, job_ids):
                buf = io.BytesIO();
                img.save(buf, format="PNG")
                self.send(NodeMessage(
                    node_id=self.node_id, job_id=jid,
                    status=4, total_pictures=1, picture_index=0,
                    result=buf.getvalue()))
                logging.info("[SUCCESS] Inference success for jobID: %s", jid)
                ui_update_queue.put(("ready", None))

    def send(self, msg: NodeMessage):
        if self._running:
            self._send_queue.put(msg)

    def close(self):
        if self._running:
            logging.info("[NodeClient] Closing gRPC stream")
            self._running = False
            self._send_queue.put(None)
        if self.channel:
            self.channel.close()
            self.channel = None
        logging.info("[NodeClient] Closed.")


# ---------------------------------------------------------------------------
# run_node_stream – spawns a worker thread so the GUI stays responsive
# ---------------------------------------------------------------------------

def _safe_dtype(requested, torch):
    """
    Return a dtype that the current GPU can handle.
    • bf16  →  fp16 if bf16 unsupported (compute capability < 8.0)
    • fp16  →  fp16 always
    • others unchanged
    """
    if requested is torch.bfloat16 and torch.cuda.is_available():
        major, _ = torch.cuda.get_device_capability()
        if major < 8:  # pre-Hopper
            logging.warning("bf16 not supported on this GPU; falling back to fp16.")
            return torch.float16
    return requested



def run_node_stream(stop_event, wallet_input, forced_model_id: str | None = None):
    ui_update_queue.put(("status", "Initialising…"))

    def progress(downloaded, total):
        ui_update_queue.put(("progress", (downloaded, total, None)))

    def _import_from_string(path: str):
        mod_name, _, cls_name = path.rpartition(".")
        module = importlib.import_module(mod_name)
        return getattr(module, cls_name)

    def worker():
        global torch
        from helpers.bootstrap import ensure_torch

        if torch is None:  # ⇽ *NEW*
            # cold start → show GUI progress
            torch = ensure_torch(
                status_cb=lambda m: ui_update_queue.put(("connected", m)),
                progress_cb=lambda d, t: ui_update_queue.put(("progress", (d, t, None))),
            )
        else:
            # torch already imported earlier → just tell the GUI
            ui_update_queue.put(("connected", "PyTorch ready"))

        cache_root = _user_cache_dir()
        cache_root.mkdir(parents=True, exist_ok=True)

        sol_client = init_solana_client()
        # ── pick model based on VRAM ─────────────────────────────────────────
        vram_gb = total_vram_gb()
        gpu_batch = int(vram_gb / 8)  # 8 GiB per batch
        if gpu_batch < 1:
            gpu_batch = 1
        logging.info(f"Detected GPU memory: {vram_gb:.1f} GiB")

        if forced_model_id:
            chosen = get_by_id(forced_model_id)
            if chosen is None or vram_gb < chosen["min_vram"]:
                ui_update_queue.put(("status",
                                     f"Model {forced_model_id} not usable on this GPU"))
                return
        else:
            cand = candidates(vram_gb)
            chosen = max(cand, key=lambda s: s["min_vram"], default=None)

        if chosen is None:
            ui_update_queue.put(("status", "No suitable model for this GPU"))
            return

        if chosen is None:
            ui_update_queue.put(("status", "No suitable model for this GPU"))
            return

            # if the catalogue entry didn’t provide a path, build one
        chosen.setdefault(
                "local_dir",
                cache_root / chosen["id"]  # e.g. ~/.cache/cosmicgateai/FluxDreamscape
        )

        local_path = Path(chosen["local_dir"])  # <— Path object is fine
        local_path.mkdir(parents=True, exist_ok=True)  # make sure it exists

        ui_update_queue.put(("status", f"Loading {chosen['id']} pipeline…"))

        ui_update_queue.put(("connected", "Loading model..."))
        # ── instantiate pipeline ────────────────────────────────────────────
        pipeline_cls = _import_from_string(chosen["pipeline_cls"])

        # resolve dtype strings to actual torch dtypes
        kwargs = chosen["kwargs"].copy()
        dtype = kwargs.pop("torch_dtype", None)  # remove if present

        if isinstance(dtype, str):
            dtype = getattr(torch, dtype)

        dtype = _safe_dtype(dtype, torch)

        if dtype is not None:  # ← add **only** if valid
            kwargs["torch_dtype"] = dtype

        # ── download model from Hugging Face Hub ───────────────────────────

        model_name = chosen["id"]

        snapshot_download(
            repo_id=chosen["repo"],
            local_dir=str(chosen["local_dir"]),
            local_dir_use_symlinks=False,
            resume_download=True,
            token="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",
            tqdm_class=tqdm_factory(
                lambda done, total, _tag: ui_update_queue.put(
                    ("progress_model", (done, total, model_name))
                )
            ),
        )

        ui_update_queue.put(("connected", "Model downloaded, loading pipeline..."))
        # switch from repo name → local path
        pipeline_source = str(chosen["local_dir"])
        pipe = pipeline_cls.from_pretrained(pipeline_source, **kwargs)

        # optional post-initialisation hook
        chosen["post"](pipe, torch)

        # remember for calls
        is_flux = "fluxpipeline" in chosen["pipeline_cls"].lower()

        # ── everything below this is exactly like your original code ─────────
        enroll_host = os.getenv("HOST", "api.cosmicgate.ai")
        enroll_port = os.getenv("ENROLL_PORT", "8889")
        host_enroll = f"{enroll_host}:{enroll_port}"
        wallet_env = os.getenv("WALLET", "") or wallet_input
        model = os.getenv("MODEL", chosen["id"])

        logging.info(f"Using model: {model} through {get_preferred_device()}")
        if needs_enrollment(model):
            try:
                EnrollmentClient(host_enroll, model, wallet_env).enroll()
            except Exception as e:
                ui_update_queue.put(("status", f"Enrollment failed: {e}"))
                return

        conf = load_config(model)
        client = NodeClient(conf.node_name, gpu_batch)
        client.pipe = pipe
        client.is_flux = is_flux
        client.default_steps = chosen.get("default_steps", 8)
        client.default_guidance = chosen.get("default_guidance", 0.0)

        server_addr = f"{os.getenv('HOST', 'api.cosmicgate.ai')}:{os.getenv('GRPC_PORT', '8888')}"
        ui_update_queue.put(("ready", None))

        # ────────────────── main connection / heartbeat loop ──────────────────
        RECONNECT_DELAY = 5  # seconds between attempts

        while not stop_event.is_set():
            client._grpc_err = None
            try:
                client.connect(server_addr)

                # keep sending heartbeats every 10 s until something goes wrong
                while not stop_event.wait(10):
                    # 1) hard error reported by reader thread
                    if client._grpc_err:
                        raise client._grpc_err  # jump to outer except

                    # 2) reader thread ended gracefully (server closed socket)
                    if not client._running:
                        raise ConnectionError("gRPC stream closed by server")

                    # 3) still good → send heartbeat
                    client.send(NodeMessage(node_id=conf.node_name,
                                            heartbeat=True, status=5 if client.busy else 1))

            except Exception as e:
                ui_update_queue.put(("status", f"Disconnected: {e!s}"))
                free_device_memory(get_preferred_device())
                client.close()

                # honour stop_event, otherwise sleep then retry
                if stop_event.wait(RECONNECT_DELAY):
                    break

        # ----------------------------------------------------------------------
        client.close()
        ui_update_queue.put(("status", "Node stopped."))

        client.close()
        ui_update_queue.put(("status", "Node stopped."))

    threading.Thread(target=worker, daemon=True).start()
