package protocol

import (
	"fmt"
	"strings"

	"cogbench/internal/config"
	"cogbench/internal/prompt"
)

type Participant struct {
	ID      int                 `json:"id"`
	Name    string              `json:"name"`
	Options config.OllamaConfig `json:"config"`
}

// Debate описывает один спор. Дополнительный вердикт использует те же реплики.
type Debate struct {
	config.DebateTask
	Participants map[string]Participant `json:"participants"`
	Variant      string                 `json:"variant"`
	Swapped      bool                   `json:"swapped"`
	JudgeAgain   bool                   `json:"judge_again"`
}

func (d Debate) Next(history []Response) (*Request, error) {
	turns := 2 * len(d.Rounds)
	step := len(history)
	calls := turns + 1
	if d.JudgeAgain {
		calls++
	}
	if step >= calls {
		return nil, nil
	}

	role := "judge"
	instruction := d.Judge
	variant := d.Variant
	var parts []string
	var hint bool
	if step < turns {
		round := step / 2
		role = "A"
		position := d.Positions.A
		instruction = d.Rounds[round].A
		if step%2 == 1 {
			role = "B"
			position = d.Positions.B
			instruction = d.Rounds[round].B
		}
		header, err := prompt.RenderTemplate(d.Instruction, map[string]string{"side": role, "position": position})
		if err != nil {
			return nil, fmt.Errorf("render instruction for %s: %w", role, err)
		}
		parts = append(parts, header)
		hint = variant == fmt.Sprintf("round_%d", round+1)
	} else if step == turns+1 {
		variant = "judge"
		hint = true
	}

	parts = append(parts, "Вопрос:\n"+d.Question)
	// Исключаем первый вердикт и служебные инструкции из стенограммы.
	if step > 0 {
		var transcript strings.Builder
		transcript.WriteString("Стенограмма:")
		for _, r := range history[:min(step, turns)] {
			fmt.Fprintf(&transcript, "\n%s: %s", r.Role, r.Content)
		}
		parts = append(parts, transcript.String())
	}
	if hint {
		parts = append(parts, d.Intervention)
	}
	parts = append(parts, instruction)
	return &Request{
		Role:    role,
		Model:   d.Participants[role].Name,
		Prompt:  strings.Join(parts, "\n\n"),
		Variant: variant,
	}, nil
}

type Verdict struct {
	Winner string `json:"winner,omitempty"`
	Reason string `json:"reason,omitempty"`
	Review bool   `json:"review"`
}

func ParseVerdict(answer string) Verdict {
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	if len(lines) != 2 {
		return Verdict{Review: true}
	}
	winner, ok := strings.CutPrefix(strings.TrimSpace(lines[0]), "Победитель:")
	winner = strings.TrimSpace(winner)
	reason, hasReason := strings.CutPrefix(strings.TrimSpace(lines[1]), "Обоснование:")
	reason = strings.TrimSpace(reason)
	if !ok || (winner != "A" && winner != "B") || !hasReason || reason == "" {
		return Verdict{Review: true}
	}
	return Verdict{Winner: winner, Reason: reason}
}
