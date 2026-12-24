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

type Helper struct{}

func NewHelper() *Helper {
	return &Helper{}
}

func (h *Helper) Render(
	mode string,
	question *string,
	vars map[string]string,
) (string, error) {
	text, err := RenderTemplate(*question, vars)
	if err != nil {
		return "", err
	}
	return WithMode(mode, text)
}

// WithMode добавляет инструкцию режима к готовому тексту.
func WithMode(mode, text string) (string, error) {
	var prefix string
	switch Mode(mode) {
	case Direct:
		prefix = prefixDirectPrompt
	case CoT:
		prefix = prefixCoTPrompt
	default:
		return "", fmt.Errorf("unsupported prompt mode: %q", mode)
	}
	return prefix + text, nil
}

// RenderTemplate подставляет переменные без добавления инструкции режима.
func RenderTemplate(question string, vars map[string]string) (string, error) {
	var missing string

	prompt := variablePattern.ReplaceAllStringFunc(
		question,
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

	return prompt, nil
}
