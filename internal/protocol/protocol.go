package protocol

// Protocol определяет последовательность запросов одного задания.
type Protocol interface {
	// Next возвращает nil, nil, когда сценарий завершён.
	Next(history []Response) (*Request, error)
}

type Request struct {
	Model   string `json:"model"`
	Role    string `json:"role"`
	Variant string `json:"variant"`
	Prompt  string `json:"prompt"`
}

type Response struct {
	Model   string   `json:"model"`
	Role    string   `json:"role"`
	Variant string   `json:"variant"`
	Prompt  string   `json:"prompt"`
	Content string   `json:"answer"`
	Verdict *Verdict `json:"verdict,omitempty"`
}
