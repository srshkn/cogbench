package protocol

import (
	"fmt"
	"strings"

	"cogbench/internal/config"
)

// Multistage выполняет цепочку одной моделью. Только первый запрос содержит инструкцию режима.
type Multistage struct {
	Model       string
	FirstPrompt string
	Stages      []config.Stage
}

func (m Multistage) Next(history []Response) (*Request, error) {
	step := len(history)
	if step >= len(m.Stages) {
		return nil, nil
	}
	if step == 0 {
		return &Request{Model: m.Model, Prompt: m.FirstPrompt}, nil
	}

	// Берём исходные вопросы, чтобы не вкладывать стенограмму саму в себя.
	var prompt strings.Builder
	for i, response := range history {
		fmt.Fprintf(&prompt, "Вопрос: %s\nОтвет: %s\n\n", m.Stages[i].Prompt, response.Content)
	}
	prompt.WriteString(m.Stages[step].Prompt)
	return &Request{Model: m.Model, Prompt: prompt.String()}, nil
}
