package protocol

// Single отправляет готовый промпт один раз.
type Single struct {
	Model  string
	Prompt string
}

func (s Single) Next(history []Response) (*Request, error) {
	if len(history) > 0 {
		return nil, nil
	}

	return &Request{
		Model:  s.Model,
		Prompt: s.Prompt,
	}, nil
}
