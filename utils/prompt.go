package utils

import (
	"bytes"
	"fmt"
	"github.com/goccy/go-json"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"os"
	"p2pGenerate/model"
	"path/filepath"
	"strconv"
	"strings"
)

func GeneratePrompt(
	req model.DirectorPromptRequest,
) ([]byte, error) {

	if req.ImageInput != "" {
		split, ok := strings.CutSuffix(req.PromptFile, ".json")
		if ok {
			fileName := split + "_img2img.json"
			req.PromptFile = fileName
			fmt.Println("Inpainting request")
		}
	}

	if req.NumberOfImages > 1 {
		split, ok := strings.CutSuffix(req.PromptFile, ".json")
		if ok {
			fileName := split + "_batch.json"
			req.PromptFile = fileName
			fmt.Println("Collection request")
		}
	}

	filePath := filepath.Join("./workflows", req.PromptFile)
	fmt.Println("PromptFile path:", filePath)
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read prompt file %s: %w", filePath, err)
	}

	var promptDict map[string]interface{}
	if err := json.Unmarshal(content, &promptDict); err != nil {
		return nil, fmt.Errorf("failed to parse prompt file JSON: %w", err)
	}

	promptDict = updateSeed(promptDict, uint32(req.Seed))
	promptDict = updatePromptText(promptDict, req.PositivePrompt, req.NegativePrompt, req.PromptFile)
	promptDict = updateImageDimensions(promptDict, req.Width, req.Height)
	promptDict = updateUpscaleNodeDimensions(promptDict, req.Width, req.Height)
	promptDict = updateSamplerDetails(promptDict, req.Steps, req.Denoise, req.CFG, req.SamplerName)
	promptDict = updateTensorsFileName(promptDict, "")
	promptDict = updateSampleSize(promptDict, req.NumberOfImages)
	if req.ImageInput != "" {
		promptDict["input_image"] = req.ImageInput
		promptDict = updateInputImageName(promptDict, "input1.png")
	}

	updatedPayload, err := json.MarshalIndent(promptDict, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pretty prompt JSON: %w", err)
	}

	pr, err := prettyJson(promptDict)
	if err == nil {
		fmt.Println(pr)
	}
	return updatedPayload, nil
}

func updateSamplerDetails(promptDict map[string]interface{}, steps, denoise, cfg int, samplerName string) map[string]interface{} {
	for _, val := range promptDict {
		if _, ok := val.(string); ok {
			continue
		}

		m, ok := val.(map[string]interface{})
		if !ok {
			continue
		}

		inputsRaw, exists := m["inputs"]
		if !exists {
			continue
		}

		if classType, ok := m["class_type"].(string); !ok || classType != "KSampler" {
			continue
		}

		inputs, ok := inputsRaw.(map[string]interface{})
		if !ok {
			continue
		}

		if _, exists := inputs["steps"]; !exists {
			continue
		}

		//inputs["steps"] = steps
		//inputs["denoise"] = denoise
		//inputs["cfg"] = cfg
		inputs["sampler_name"] = samplerName
	}
	return promptDict
}

func updateUpscaleNodeDimensions(promptDict map[string]interface{}, width, height int) map[string]interface{} {
	for nodeID, nodeValue := range promptDict {
		if _, ok := nodeValue.(string); ok {
			continue
		}
		node, ok := nodeValue.(map[string]interface{})
		if !ok {
			continue
		}
		if classType, ok := node["class_type"].(string); !ok || classType != "ImageScale" {
			continue
		}
		inputsRaw, exists := node["inputs"]
		if !exists {
			continue
		}
		inputs, ok := inputsRaw.(map[string]interface{})
		if !ok {
			continue
		}
		inputs["width"] = width
		inputs["height"] = height

		node["inputs"] = inputs

		fmt.Printf("Updated node '%s' to width=%d, height=%d\n", nodeID, width, height)
	}
	return promptDict
}

func updateTensorsFileName(promptDict map[string]interface{}, tensorsFileName string) map[string]interface{} {
	if tensorsFileName == "" {
		return promptDict
	}

	for _, val := range promptDict {
		if _, ok := val.(string); ok {
			continue
		}

		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}

		inputsRaw, exists := node["inputs"]
		if !exists {
			continue
		}

		inputs, ok := inputsRaw.(map[string]interface{})
		if !ok {
			continue
		}

		if classType, ok := node["class_type"].(string); ok && classType == "CheckpointLoaderSimple" {
			if _, exists := inputs["ckpt_name"]; exists {
				inputs["ckpt_name"] = tensorsFileName
			}
		}
	}
	return promptDict
}

func updateSampleSize(promptDict map[string]interface{}, nSamples int) map[string]interface{} {
	if nSamples == 0 {
		return promptDict
	}

	for _, val := range promptDict {
		if _, ok := val.(string); ok {
			continue
		}

		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}

		inputsRaw, exists := node["inputs"]
		if !exists {
			continue
		}

		inputs, ok := inputsRaw.(map[string]interface{})
		if !ok {
			continue
		}

		if classType, ok := node["class_type"].(string); ok && classType == "RepeatLatentBatch" {
			if _, exists := inputs["amount"]; exists {
				inputs["amount"] = nSamples
			}
		}
	}
	return promptDict
}

func updateInputImageName(promptDict map[string]interface{}, inputImageName string) map[string]interface{} {
	if inputImageName == "" {
		return promptDict
	}

	for _, val := range promptDict {
		if _, ok := val.(string); ok {
			continue
		}

		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}

		inputsRaw, exists := node["inputs"]
		if !exists {
			continue
		}

		inputs, ok := inputsRaw.(map[string]interface{})
		if !ok {
			continue
		}

		if classType, ok := node["class_type"].(string); ok && classType == "LoadImage" {
			if _, exists := inputs["image"]; exists {
				inputs["image"] = inputImageName
			}
		}
	}

	return promptDict
}

func updateSeed(promptDict map[string]interface{}, seed uint32) map[string]interface{} {
	for _, val := range promptDict {
		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}
		classType, _ := node["class_type"].(string)
		inputs, _ := node["inputs"].(map[string]interface{})
		if classType == "KSampler" && inputs != nil {
			if _, hasSeed := inputs["seed"]; hasSeed {
				if seed == 0 {
					// random seed
					inputs["seed"] = rand.Intn(1e10)
				} else {
					inputs["seed"] = seed
				}
			}
		}
	}
	return promptDict
}

// updatePromptText replaces placeholder text in "CLIPTextEncode" nodes.
func updatePromptText(promptDict map[string]interface{}, positive, negative, promptFileName string) map[string]interface{} {
	positivePrompt := ""
	negativePrompt := ""
	if promptFileName != "" {
		if strings.Contains(strings.ToLower(promptFileName), "lora") {
			positivePrompt = "pinkfluxproultrafantasia"
		}
	}
	positivePrompt += positive
	negativePrompt = negative
	for _, val := range promptDict {
		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}
		classType, _ := node["class_type"].(string)
		inputs, _ := node["inputs"].(map[string]interface{})
		if classType == "CLIPTextEncode" && inputs != nil {
			textVal, _ := inputs["text"].(string)
			switch textVal {
			case "POSITIVE_PROMT_PLACEHOLDER":
				inputs["text"] = positivePrompt
			case "NEGATIVE_PROMPT_PLACEHOLDER":
				inputs["text"] = negativePrompt
			}
		}
	}
	return promptDict
}

// updateImageDimensions sets width/height in certain nodes.
func updateImageDimensions(promptDict map[string]interface{}, width, height int) map[string]interface{} {
	for _, val := range promptDict {
		node, ok := val.(map[string]interface{})
		if !ok {
			continue
		}
		classType, _ := node["class_type"].(string)
		inputs, _ := node["inputs"].(map[string]interface{})
		if inputs == nil {
			continue
		}

		if classType == "EmptySD3LatentImage" || classType == "EmptyLatentImage" {
			inputs["width"] = width
			inputs["height"] = height
		}
	}
	return promptDict
}

func ModifyAspectRatio(baseHeight int, aspectRatio string) (int, int, error) {
	if aspectRatio != "" {
		aspectRatioSplit := strings.Split(aspectRatio, ":")
		if len(aspectRatioSplit) != 2 {
			return baseHeight, baseHeight, fmt.Errorf("invalid aspect ratio")
		}
		numerator, err := strconv.Atoi(aspectRatioSplit[0])
		if err != nil {
			return baseHeight, baseHeight, fmt.Errorf("error converting aspect ratio numerator: %w", err)
		}
		denominator, err := strconv.Atoi(aspectRatioSplit[1])
		if err != nil {
			return baseHeight, baseHeight, fmt.Errorf("error converting aspect ratio denominator: %w", err)
		}
		aspectR := float64(numerator) / float64(denominator)
		height := int(float64(baseHeight) / math.Sqrt(aspectR))
		width := int(float64(baseHeight) * math.Sqrt(aspectR))
		fmt.Println("aspect ratio:", aspectRatio, "height: ", height, "width: ", width)
		return height, width, nil
	}
	return baseHeight, baseHeight, nil
}

// ConvertPngToJpg takes PNG file bytes, converts to JPG, and returns JPG bytes.
func ConvertPngToJpg(pngBytes []byte, quality int) ([]byte, error) {
	// Decode PNG
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}

	// Encode to JPG
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func prettyJson(data interface{}) (string, error) {
	empty := ""
	tab := "\t"
	buffer := new(bytes.Buffer)
	encoder := json.NewEncoder(buffer)
	encoder.SetIndent(empty, tab)

	err := encoder.Encode(data)
	if err != nil {
		return empty, err
	}
	return buffer.String(), nil
}
