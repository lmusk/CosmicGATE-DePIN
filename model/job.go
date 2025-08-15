package model

import (
	"database/sql"
	"time"
)

type JobsDB struct {
	Id             int          `json:"id" db:"id"`
	Uuid           string       `json:"uuid" db:"uuid"`
	NumOfImages    int          `json:"num_of_images" db:"num_of_images"`
	NodeId         int          `json:"node_id" db:"node_id"`
	Done           bool         `json:"done" db:"done"`
	Prompt         string       `json:"prompt" db:"prompt"`
	PromptFile     *string      `json:"prompt_file" db:"prompt_file"`
	TimeStart      time.Time    `json:"time_start" db:"time_start"`
	TimeFinish     sql.NullTime `json:"time_finish" db:"time_finish"`
	UserID         int64        `json:"user_id" db:"user_id"`
	NegativePrompt *string      `json:"negative_prompt" db:"negative_prompt"`
	EventType      int64        `json:"event_type" db:"event_type"`
	EventName      string       `json:"event_name" db:"event_name"`
	AspectRatio    string       `json:"aspect_ratio" db:"aspect_ratio"`
	Likes          int64        `json:"likes" db:"like_count"`
}
