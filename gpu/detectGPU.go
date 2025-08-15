package gpu

import (
	"os/exec"
	"strings"
)

func DetectGPUs() (int, error) {
	cmd := exec.Command("nvidia-smi", "-L")
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	// Each line typically describes one GPU, e.g.:
	// GPU 0: GeForce RTX 3090 (UUID: GPU-...)
	// GPU 1: GeForce RTX 2080 (UUID: GPU-...)
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	gpuCount := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "GPU ") {
			gpuCount++
		}
	}
	return gpuCount, nil
}
