package model

type DirectorPromptRequest struct {
	PromptFile     string `json:"prompt_file"`
	PositivePrompt string `json:"positive_prompt"`
	NegativePrompt string `json:"negative_prompt"`
	NumberOfImages int    `json:"number_of_images"`
	ImageInput     string `json:"image_input"`
	Seed           int    `json:"seed"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	Steps          int    `json:"steps"`
	Denoise        int    `json:"denoise"`
	CFG            int    `json:"cfg"`
	SamplerName    string `json:"sampler_name"`
	TensorFileName string `json:"tensors_file_name"`
}
