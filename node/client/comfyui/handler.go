package comfyui

import (
	"bytes"
	"fmt"
	"github.com/goccy/go-json"
	"io"
	"log"
	"net/http"
	"time"
)

// CallComfyUI sends an HTTP POST to http://127.0.0.1:8188/prompt with a high timeout
// and expects a JSON response with base64-encoded images. We decode them into raw bytes.
func CallComfyUI(postData []byte) (string, error) {
	// Parse incoming JSON string into map
	var prompt map[string]interface{}
	if err := json.Unmarshal(postData, &prompt); err != nil {
		return "", fmt.Errorf("invalid prompt JSON: %w", err)
	}

	// Embed the parsed JSON as "prompt" key
	command := map[string]interface{}{
		"prompt": prompt,
	}

	// Marshal the wrapped command back to JSON
	data, err := json.Marshal(command)
	if err != nil {
		return "", err
	}

	// Create the HTTP request properly
	req, err := http.NewRequest("POST", "http://127.0.0.1:8188/prompt", bytes.NewBuffer(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: 5 * time.Minute,
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to POST to ComfyUI: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read body error: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ComfyUI error (%d): %s", resp.StatusCode, string(bodyBytes))
	}

	// Decode ComfyUI's response (usually returns a prompt_id)
	var comfyResp struct {
		PromptID string `json:"prompt_id"`
		Error    string `json:"error,omitempty"`
	}

	if err := json.Unmarshal(bodyBytes, &comfyResp); err != nil {
		log.Printf("[Node] failed to unmarshal response: %x", err)
		return "", fmt.Errorf("invalid JSON from ComfyUI: %w", err)
	}

	if comfyResp.Error != "" {
		log.Printf("[Node] ComfyUI error: %s\n", comfyResp.Error)
		return "", fmt.Errorf("ComfyUI reported error: %s", comfyResp.Error)
	}

	log.Println(comfyResp.PromptID)

	// Return the prompt ID for later retrieval
	return comfyResp.PromptID, nil
}
