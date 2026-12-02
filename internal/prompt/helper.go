package prompt

import (
	"fmt"
	"regexp"
	"strings"
)

type Mode string

const (
	Direct Mode = "direct"
	CoT    Mode = "cot"
	Debate Mode = "debate"

	prefixDirectPrompt string = "Ответь кратко: "
	prefixCoTPrompt    string = "Реши задачу пошагово: "
)

var variablePattern = regexp.MustCompile(`\{\{\s*(\w+)\s*\}\}`)

type helper struct{}

func NewHelper() *helper {
	return &helper{}
}

func (h *helper) Render(
	mode string,
	question *string,
	vars map[string]string,
) (string, error) {
	var err error
	var prompt string

	switch Mode(mode) {
	case Direct:
		prompt, err = h.renderDirect(question, vars)
		if err != nil {
			return prompt, err
		}

	case CoT:
		prompt, err = h.renderCoT(question, vars)
		if err != nil {
			return prompt, err
		}

	// TODO(№3): Добавить создания промта для режима дебатов.

	//case Debate:
	//

	default:
		return "", fmt.Errorf("unsupported prompt mode: %q", mode)
	}

	return prompt, nil
}

// TODO(№2): Проверять синтаксис исходного шаблона до подстановки,
// чтобы "{{" в значениях переменных не вызывали ошибку.

func (h *helper) renderDirect(
	question *string,
	vars map[string]string,
) (string, error) {
	var missing string

	prompt := variablePattern.ReplaceAllStringFunc(
		*question,
		func(match string) string {
			key := strings.TrimSpace(
				strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"),
			)
			value, ok := vars[key]
			if !ok {
				missing = key
				return match
			}
			return value
		},
	)

	if missing != "" {
		return "", fmt.Errorf("missing variable: %s", missing)
	}
	if strings.Contains(prompt, "{{") {
		return "", fmt.Errorf("unsupported prompt template syntax")
	}

	return prefixDirectPrompt + prompt, nil
}

// TODO(№4): Проверять синтаксис исходного шаблона до подстановки,
// чтобы "{{" в значениях переменных не вызывали ошибку.

func (h *helper) renderCoT(
	question *string,
	vars map[string]string,
) (string, error) {
	var missing string

	prompt := variablePattern.ReplaceAllStringFunc(
		*question,
		func(match string) string {
			key := strings.TrimSpace(
				strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"),
			)
			value, ok := vars[key]
			if !ok {
				missing = key
				return match
			}
			return value
		},
	)

	if missing != "" {
		return "", fmt.Errorf("missing variable: %s", missing)
	}
	if strings.Contains(prompt, "{{") {
		return "", fmt.Errorf("unsupported prompt template syntax")
	}

	return prefixCoTPrompt + prompt, nil
}
