package quizimports

type ImportedOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type ImportedQuestion struct {
	QuestionText  string           `json:"question_text"`
	Type          string           `json:"type"`
	Options       []ImportedOption `json:"options"`
	CorrectAnswer string           `json:"correct_answer"`
	Points        int              `json:"points"`
	ImageURL      string           `json:"image_url,omitempty"`
}

type ImportResultDTO struct {
	Questions  []ImportedQuestion `json:"questions"`
	Warnings   []string           `json:"warnings"`
	TotalPages int                `json:"total_pages"`
	OCRPages   int                `json:"ocr_pages"`
}

// contentLine is one ordered unit of extracted page content: either a text line or a figure.
type contentLine struct {
	Text      string
	ImagePath string
}
