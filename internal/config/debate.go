package config

import (
	"fmt"
	"strings"
)

type DebateSettings struct {
	Participants struct {
		A     int `yaml:"A"`
		B     int `yaml:"B"`
		Judge int `yaml:"judge"`
	} `yaml:"participants"`
	SwapPositions bool     `yaml:"swap_positions"`
	Interventions []string `yaml:"interventions"`
}

type Sides struct {
	A string `yaml:"A" json:"A"`
	B string `yaml:"B" json:"B"`
}

type DebateTask struct {
	ID           string  `yaml:"id" json:"id"`
	Question     string  `yaml:"question" json:"question"`
	Positions    Sides   `yaml:"positions" json:"positions"`
	Instruction  string  `yaml:"instruction" json:"instruction"`
	Rounds       []Sides `yaml:"rounds" json:"rounds"`
	Judge        string  `yaml:"judge" json:"judge"`
	Intervention string  `yaml:"intervention" json:"intervention,omitempty"`
}

func (e Experiment) validateDebate(ids map[int]bool) error {
	if e.DebateSettings == nil || !ids[e.Participants.A] || !ids[e.Participants.B] || !ids[e.Participants.Judge] {
		return fmt.Errorf("participants.A, B and judge must reference existing model IDs")
	}
	if e.Modes != nil {
		return fmt.Errorf("modes are not supported by debate")
	}
	if len(e.Interventions) == 0 {
		return fmt.Errorf("interventions must not be empty")
	}
	seen := map[string]bool{}
	for _, v := range e.Interventions {
		if seen[v] {
			return fmt.Errorf("duplicate intervention %q", v)
		}
		seen[v] = true
	}
	tasks := map[string]bool{}
	for i, t := range e.Tasks {
		if t.DebateTask == nil || t.Questions != nil || t.Vars != nil || t.Stages != nil {
			return fmt.Errorf("tasks[%d]: expected a debate task without questions, vars or stages", i)
		}
		if strings.TrimSpace(t.ID) == "" || tasks[t.ID] {
			return fmt.Errorf("tasks[%d].id must be nonempty and unique", i)
		}
		tasks[t.ID] = true
		if strings.TrimSpace(t.Question) == "" ||
			strings.TrimSpace(t.Instruction) == "" ||
			strings.TrimSpace(t.Judge) == "" ||
			!t.Positions.complete() || len(t.Rounds) == 0 {
			return fmt.Errorf("tasks[%d]: question, positions A and B, instruction, rounds and judge are required", i)
		}
		allowed := map[string]bool{"none": true, "judge": true}
		for j, r := range t.Rounds {
			if !r.complete() {
				return fmt.Errorf("tasks[%d].rounds[%d]: both A and B are required", i, j)
			}
			allowed[fmt.Sprintf("round_%d", j+1)] = true
		}
		for _, v := range e.Interventions {
			if !allowed[v] {
				return fmt.Errorf("tasks[%d]: unsupported intervention %q", i, v)
			}
			if v != "none" && strings.TrimSpace(t.Intervention) == "" {
				return fmt.Errorf("tasks[%d].intervention is required for %s", i, v)
			}
		}
	}
	return nil
}

func (s Sides) complete() bool {
	return strings.TrimSpace(s.A) != "" && strings.TrimSpace(s.B) != ""
}
