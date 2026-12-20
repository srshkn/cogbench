package services

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"cogbench/internal/config"
	"cogbench/internal/protocol"
)

func debateVariants(providers []config.Provider, e config.Experiment) ([]variant, error) {
	models := make(map[int]protocol.Participant)
	for _, p := range providers {
		for _, m := range p.Models {
			models[m.ID] = protocol.Participant{ID: m.ID, Name: m.Name, Options: *m.Options.(*config.OllamaConfig)}
		}
	}
	participants := map[string]protocol.Participant{
		"A":     models[e.Participants.A],
		"B":     models[e.Participants.B],
		"judge": models[e.Participants.Judge],
	}
	judgeAgain := slices.Contains(e.Interventions, "judge")
	variants := e.Interventions
	if judgeAgain && !slices.Contains(variants, "none") {
		variants = append([]string{"none"}, variants...)
	}
	var result []variant
	for _, task := range e.Tasks {
		assignments := []config.Sides{task.Positions}
		if e.SwapPositions {
			assignments = append(assignments, config.Sides{A: task.Positions.B, B: task.Positions.A})
		}
		for i, positions := range assignments {
			for _, v := range variants {
				if v == "judge" {
					continue
				}
				d := protocol.Debate{
					DebateTask:   *task.DebateTask,
					Participants: participants,
					Variant:      v,
					Swapped:      i == 1,
					JudgeAgain:   v == "none" && judgeAgain,
				}
				d.Positions = positions
				data, err := json.Marshal(d)
				if err != nil {
					return nil, fmt.Errorf("encode debate %s: %w", task.ID, err)
				}
				result = append(result, variant{mode: "debate", question: task.Question, variables: string(data)})
			}
		}
	}
	return result, nil
}

type debateResult struct {
	ID        string              `json:"id"`
	Positions config.Sides        `json:"positions"`
	Swapped   bool                `json:"swapped"`
	Turns     []protocol.Response `json:"turns"`
}

func (r debateResult) encode() (executionResult, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return executionResult{}, fmt.Errorf("encode debate result: %w", err)
	}
	var display strings.Builder
	fmt.Fprintf(&display, "%s | A: %s | B: %s", r.ID, r.Positions.A, r.Positions.B)
	var raw string
	for _, turn := range r.Turns {
		if turn.Verdict == nil {
			continue
		}
		if turn.Variant != "judge" {
			raw = turn.Content
		}
		fmt.Fprintf(&display, "\n[%s] %s", turn.Variant, turn.Content)
		if turn.Verdict.Review {
			display.WriteString("\nТребуется ручная проверка")
		}
	}
	return executionResult{raw: raw, parsed: string(data), display: display.String()}, nil
}
