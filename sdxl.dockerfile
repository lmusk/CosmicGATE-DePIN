# Stage 1: Build the Go API
FROM golang:latest AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY ./node ./node
COPY ./grpcModels ./grpcModels
COPY ./enum ./enum
COPY ./model ./model
COPY ./utils ./utils

RUN CGO_ENABLED=1 GOOS=linux go build -o gpu-api /app/node/client/client.go

# Stage 2: Download the safetensors file
FROM alpine:latest AS downloader
RUN apk add --no-cache wget
WORKDIR /tmp
RUN wget -O StableDiffusionXL.safetensors https://comfyuicodefiles.s3.us-east-1.amazonaws.com/checkpoints/StableDiffusionXL.safetensors

# Stage 3: Runtime environment
FROM nvidia/cuda:12.1.1-runtime-ubuntu22.04

# Install dependencies
RUN apt-get update && apt-get install -y python3 python3-pip bash git curl && \
    rm -rf /var/lib/apt/lists/*

# Install ComfyUI
WORKDIR /app/comfyui
RUN git clone https://github.com/comfyanonymous/ComfyUI.git . && \
    pip3 install torch torchvision torchaudio --index-url https://download.pytorch.org/whl/cu121 && \
    pip3 install -r requirements.txt

# Copy the downloaded safetensors file from the downloader stage
RUN mkdir -p /app/comfyui/models/checkpoints
COPY --from=downloader /tmp/StableDiffusionXL.safetensors /app/comfyui/models/checkpoints/StableDiffusionXL.safetensors

# Pre-cache
# RUN python3 main.py --cpu --dont-listen --exit-after-start --ckpt StableDiffusionXL.safetensors || true

# Copy built Go binary from builder stage and additional configuration
WORKDIR /app
COPY --from=builder /app/gpu-api ./
COPY .env ./

# Add GPU entrypoint script
COPY gpu_entrypoint.sh /app/gpu_entrypoint.sh
RUN chmod +x /app/gpu_entrypoint.sh

# Expose ports
EXPOSE 8188

# Run ComfyUI and Go API concurrently
ENTRYPOINT ["/app/gpu_entrypoint.sh"]
CMD ["sh", "-c", "./gpu-api & python3 ./comfyui/main.py --listen 0.0.0.0 --port 8188"]