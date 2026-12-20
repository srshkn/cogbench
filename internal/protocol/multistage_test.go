package protocol

import (
	"fmt"
	"strings"
	"testing"

	"cogbench/internal/config"
)

func TestMultistage(t *testing.T) {
	for _, count := range []int{1, 2, 5} {
		m := Multistage{Model: "test", FirstPrompt: "Ответь кратко: q0"}
		for i := range count {
			m.Stages = append(m.Stages, config.Stage{Prompt: fmt.Sprintf("q%d", i)})
		}

		var history []Response
		for i, stage := range m.Stages {
			req, err := m.Next(history)
			if err != nil || req == nil || req.Model != m.Model {
				t.Fatalf("step %d: request %v, error %v", i, req, err)
			}
			if i == 0 && req.Prompt != m.FirstPrompt {
				t.Fatalf("first prompt: %q", req.Prompt)
			}
			if i > 0 && strings.Contains(req.Prompt, "Ответь кратко") {
				t.Fatalf("repeated mode: %q", req.Prompt)
			}
			if !strings.HasSuffix(req.Prompt, stage.Prompt) {
				t.Fatalf("step %d: %q", i, req.Prompt)
			}
			for j, prev := range history {
				for _, text := range []string{m.Stages[j].Prompt, prev.Content} {
					if strings.Count(req.Prompt, text) != 1 {
						t.Fatalf("expected %q once in %q", text, req.Prompt)
					}
				}
			}
			history = append(history, Response{Prompt: req.Prompt, Content: fmt.Sprintf("a%d", i)})
		}
		if req, err := m.Next(history); req != nil || err != nil {
			t.Fatalf("after %d stages: %v, %v", count, req, err)
		}
	}
}
