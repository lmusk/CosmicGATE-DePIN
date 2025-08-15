package model

type WrapperCollection struct {
	Uuid           string      `json:"uuid"`
	Prompt         string      `json:"prompt"`
	NegativePrompt *string     `json:"negative_prompt,omitempty"`
	Likes          int64       `json:"likes"`
	IsCollection   bool        `json:"is_collection"`
	EventType      string      `json:"event_type"`
	Images         []Locations `json:"images"`
}
type ResponseCollection struct {
	Success bool                `json:"success"`
	Data    []WrapperCollection `json:"data"`
}

type Locations struct {
	ID        int    `db:"id" json:"id"`
	Location  string `db:"location" json:"location"`
	Likes     int    `db:"like_count" json:"likes"`
	UserLiked bool   `db:"user_liked" json:"user_liked"`
}
