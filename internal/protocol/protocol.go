package protocol

// Protocol определяет последовательность запросов одного задания.
type Protocol interface {
	// Next возвращает nil, nil, когда сценарий завершён.
	Next(history []Response) (*Request, error)
}

type Request struct {
	Model  string
	Prompt string
}

type Response struct {
	Model   string
	Content string
}
