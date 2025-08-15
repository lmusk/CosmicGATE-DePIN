import importlib
from pathlib import Path

from helpers.cache_dir import _user_cache_dir


def make_lightning_post(lora_repo: str, ckpt: str):
    """
    Post-hook that:
      • downloads & fuses SDXL-Lightning LoRA
      • swaps to trailing-timestep Euler scheduler
      • moves pipeline to the best device with a safe dtype
    All heavy imports happen *inside* the hook so they run only
    after ensure_torch() has loaded the proper CUDA build.
    """
    def _post(pipe, torch):
        # ── (now safe to import diffusers etc.) ───────────────────────────
        from diffusers import EulerDiscreteScheduler
        from huggingface_hub import hf_hub_download

        weight_path = hf_hub_download(lora_repo, ckpt)
        pipe.load_lora_weights(weight_path)
        pipe.fuse_lora()

        pipe.scheduler = EulerDiscreteScheduler.from_config(
            pipe.scheduler.config, timestep_spacing="trailing"
        )

        # choose device / dtype
        if torch.cuda.is_available():
            pipe.to("cuda", torch_dtype=torch.float16)
        elif getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
            pipe.to("mps", torch_dtype=torch.float32)
        else:
            pipe.to("cpu", torch_dtype=torch.float32)

    return _post

def make_flux_lora_post(
    *,
    lora_repo: str,
    weight_name: str,
    lora_scale: float = 1.0,
) -> "callable":          # returns the real post-hook

    def _post(pipe, torch):
        # 1️⃣ heavy imports *after* ensure_torch() finished
        from huggingface_hub import hf_hub_download

        # 2️⃣ pull LoRA file to local cache
        ckpt_path: Path = Path(
            hf_hub_download(repo_id=lora_repo, filename=weight_name)
        )

        # 3️⃣ load → fuse
        pipe.load_lora_weights(str(ckpt_path))
        pipe.fuse_lora(lora_scale=lora_scale)

        # 4️⃣ pick device + dtype
        if torch.cuda.is_available():
            pipe.to("cuda", torch_dtype=torch.float16)
        elif getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
            pipe.to("mps", torch_dtype=torch.float32)
        else:
            pipe.to("cpu", torch_dtype=torch.float32)

    return _post


def make_scheduler_post(sched_cls_path: str, dtype="float16"):
    """
    Returns a callable  post(pipe, torch)  that:
      • replaces pipe.scheduler with the given scheduler class
      • moves the pipeline to the preferred device
    """
    def _post(pipe, torch):
        # lazy import so ensure_torch() is already done
        mod_name, _, cls_name = sched_cls_path.rpartition(".")
        sched_cls = getattr(importlib.import_module(mod_name), cls_name)

        pipe.scheduler = sched_cls.from_config(pipe.scheduler.config)

        if torch.cuda.is_available():
            pipe.to("cuda", torch_dtype=torch.float16)
        elif getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
            pipe.to("mps", torch_dtype=torch.float32)
        else:
            pipe.to("cpu", torch_dtype=torch.float32)

    return _post

def with_memory_opts(extra_post=None):
    """
    post(pipe, torch) that enables:
      • attention slicing (CUDA only – not yet on MPS)
      • VAE tiling          (CUDA & MPS)
      • plus an optional extra_post afterwards
    """
    def _post(pipe, torch):
        is_mps = getattr(torch.backends, "mps", None) and torch.backends.mps.is_available()

        if hasattr(pipe, "enable_vae_tiling"):
            pipe.enable_vae_tiling()
        if not is_mps and hasattr(pipe, "enable_attention_slicing"):
            pipe.enable_attention_slicing()

        if extra_post:
            extra_post(pipe, torch)
    return _post

def make_proteus_post():
    def _post(pipe, torch):
        from diffusers import KDPM2AncestralDiscreteScheduler, AutoencoderKL
        from huggingface_hub import snapshot_download

        # repo snapshot (once, into your local cache)
        vae_dir = snapshot_download(
            repo_id="madebyollin/sdxl-vae-fp16-fix",
            local_dir=_user_cache_dir() / "vae_fp16_fix",
            local_dir_use_symlinks=False,
            resume_download=True,
        )

        target_dtype = pipe.unet.dtype
        pipe.vae = AutoencoderKL.from_pretrained(vae_dir, torch_dtype=target_dtype)

        pipe.scheduler = KDPM2AncestralDiscreteScheduler.from_config(pipe.scheduler.config)

        device  = "cuda" if torch.cuda.is_available() else (
            "mps" if getattr(torch.backends, "mps", None) and torch.backends.mps.is_available() else "cpu"
        )
        pipe.to(device, torch_dtype=target_dtype)

    return _post