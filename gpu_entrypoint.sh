#!/bin/sh

LOCK_DIR="/gpu-locks"

# Get current container ID
CONTAINER_ID=$(cat /proc/self/cgroup | grep "docker" | sed 's|^.*/||' | head -n1)

# Fetch container name via Docker API (host must mount docker.sock)
if [ -S /var/run/docker.sock ]; then
  CONTAINER_NAME=$(curl -s --unix-socket /var/run/docker.sock \
    http://localhost/containers/$CONTAINER_ID/json | \
    grep -oP '(?<="Name":"/)[^"]+')
else
  echo "Docker socket not available. Exiting."
  exit 1
fi

if [ -z "$CONTAINER_NAME" ]; then
  echo "Could not determine container name. Exiting."
  exit 1
fi

echo "Detected container name: $CONTAINER_NAME"

mkdir -p "$LOCK_DIR"

GPUS=$(nvidia-smi --query-gpu=index --format=csv,noheader,nounits)

SELECTED_GPU=""
for gpu in $GPUS; do
  LOCK_FILE="$LOCK_DIR/gpu_${gpu}.lock"

  if [ -f "$LOCK_FILE" ]; then
    OWNER=$(cat "$LOCK_FILE")

    if [ "$OWNER" = "$CONTAINER_NAME" ]; then
      echo "Found stale lock from same container. Cleaning it up."
      rm -f "$LOCK_FILE"
    else
      echo "GPU ${gpu} locked by another container (${OWNER})."
      continue
    fi
  fi

  SELECTED_GPU=$gpu
  break
done

if [ -z "$SELECTED_GPU" ]; then
  echo "No available GPUs found! Exiting."
  exit 1
fi

LOCK_FILE="$LOCK_DIR/gpu_${SELECTED_GPU}.lock"
echo "$CONTAINER_NAME" > "$LOCK_FILE"
echo "Assigned GPU: ${SELECTED_GPU} to container: ${CONTAINER_NAME}"

export NVIDIA_VISIBLE_DEVICES=$SELECTED_GPU

"$@" &
pid=$!

cleanup() {
  echo "Cleaning GPU lock and terminating process..."
  kill "$pid"
  wait "$pid"
  rm -f "$LOCK_FILE"
}

trap 'cleanup; exit 0' INT TERM
trap cleanup EXIT

wait "$pid"