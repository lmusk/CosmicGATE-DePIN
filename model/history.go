package model

import "github.com/goccy/go-json"

type HistoryResponse map[string]HistoryEntry

type HistoryEntry struct {
	Prompt  json.RawMessage    `json:"prompt"`
	Outputs map[string]Outputs `json:"outputs"`
	Status  Status             `json:"status"`
}

type Outputs struct {
	Images []struct {
		Filename  string `json:"filename"`
		Subfolder string `json:"subfolder"`
		Type      string `json:"type"`
	} `json:"images"`
}

type Status struct {
	StatusStr string  `json:"status_str"`
	Completed bool    `json:"completed"`
	Messages  [][]any `json:"messages"`
}
