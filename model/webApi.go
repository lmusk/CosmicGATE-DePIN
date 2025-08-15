package model

type WAGenerateImageReq struct {
	Prompt         string `json:"prompt"`
	NegativePrompt string `json:"negativePrompt"`
	NumberOfImages int    `json:"numberOfImages"`
	PromptFile     string `json:"promptFile"`
	ImageInput     string `json:"imageInput"`
	EventType      string `json:"eventType"`
	AspectRatio    string `json:"aspectRatio"`
	UUID           string `json:"uuid"`
}
