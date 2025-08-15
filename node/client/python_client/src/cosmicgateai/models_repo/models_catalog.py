from typing import Any, Dict, List

from helpers.cache_dir import _user_cache_dir
from helpers.inference import with_memory_opts, make_lightning_post, make_flux_lora_post, make_proteus_post

ModelSpec = Dict[str, Any]

MODEL_CATALOG: List[ModelSpec] = [
    dict(
        id="FluxSchnell",
        min_vram=16,
        pipeline_cls="diffusers.FluxPipeline",
        repo="black-forest-labs/FLUX.1-schnell",
        kwargs=dict(token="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",
                    torch_dtype="bfloat16"),
        post=with_memory_opts(make_flux_lora_post(
            lora_repo="alimama-creative/FLUX.1-Turbo-Alpha",
            weight_name="diffusion_pytorch_model.safetensors",
            lora_scale=1.0,
        )),
        default_steps=4,
    ),

    dict(
        id="FluxDreamscape",
        min_vram=16,
        pipeline_cls="diffusers.FluxPipeline",
        repo="black-forest-labs/FLUX.1-schnell",
        kwargs=dict(token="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",
                    torch_dtype="bfloat16"),
        post=with_memory_opts(make_flux_lora_post(
            lora_repo="bingbangboom/flux_dreamscape",
            weight_name="flux_dreamscape.safetensors",
            lora_scale=1.2,
        )),
        default_steps=4,
    ),

    dict(
        id="Proteus0.4",
        min_vram=8,
        pipeline_cls="diffusers.StableDiffusionXLPipeline",
        repo="dataautogpt3/ProteusV0.4",
        local_dir=_user_cache_dir() / "proteus_04",
        kwargs=dict(torch_dtype="bfloat16"),
        post=with_memory_opts(make_proteus_post()),
        default_steps=20,
        default_guidance=4.0,
    ),

    dict(
        id="SDXL1.0",
        min_vram=4,
        pipeline_cls="diffusers.StableDiffusionXLPipeline",
        repo="stabilityai/stable-diffusion-xl-base-1.0",
        kwargs=dict(torch_dtype="float16", variant="fp16"),
        local_dir=_user_cache_dir(),
        post=with_memory_opts(make_lightning_post(
            lora_repo="ByteDance/SDXL-Lightning",
            ckpt="sdxl_lightning_4step_lora.safetensors",
        )),
        default_steps=8,
    ),
]


def candidates(vram_gb: float) -> List[ModelSpec]:
    """Return the list of models that fit *vram_gb*."""
    return [spec for spec in MODEL_CATALOG if vram_gb >= spec["min_vram"]]


def get_by_id(model_id: str) -> ModelSpec | None:
    for spec in MODEL_CATALOG:
        if spec["id"] == model_id:
            return spec
    return None
