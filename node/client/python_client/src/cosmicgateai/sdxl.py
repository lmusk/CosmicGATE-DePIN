from diffusers import DiffusionPipeline
import torch

torch.mps.set_per_process_memory_fraction(0.0)

prompt = "a big edm event with a lot of people dancing, colorful lights, and a DJ on stage"


pipeline = DiffusionPipeline.from_pretrained("stabilityai/sdxl-turbo").to("mps")

height, width = 1024, 1024

images = pipeline(
    prompt=prompt,
    num_inference_steps=4,
    guidance_scale=1.0,
    height=height,
    width=width,
    generator=torch.Generator("mps").manual_seed(42)
).images[0]

images.save("gguf_image.png")
