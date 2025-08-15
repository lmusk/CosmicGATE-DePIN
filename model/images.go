package model

type ImagesDB struct {
	Id         int    `json:"id" db:"id"`
	JobUuid    string `json:"job_uuid" db:"job_uuid"`
	IndexImage int    `json:"index_image" db:"index_image"`
	Location   string `json:"location" db:"location"`
}

type ImagesRes struct {
	Success bool          `json:"success"`
	Done    bool          `json:"done"`
	Error   string        `json:"error,omitempty"`
	Payload ImageResponse `json:"payload"`
}

type ImageResponse struct {
	URL  string `json:"url,omitempty"`
	URLs []URLs `json:"urls,omitempty"`
}

type URLs struct {
	URL   string  `json:"url,omitempty"`
	Error *string `json:"error,omitempty"`
}
