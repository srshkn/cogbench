package config

import (
	"fmt"
	"net/url"
	"strings"
)

// validat проверяет нормализованную конфигурацию и возвращает первую ошибку
// с путём к полю. Доступность моделей проверяется отдельно перед запуском.
func (c *Config) validat() error {
	// Принимаем только поддерживаемую версию структуры YAML.
	if c.SсhemaVersion != string(schemaV0) {
		return fmt.Errorf(
			"schema_version must be %q, got %q",
			schemaV0,
			c.SсhemaVersion,
		)
	}

	// Для построения плана нужен хотя бы один провайдер с моделями.
	if len(c.Providers) == 0 {
		return fmt.Errorf(
			"providers must contain at least one provider",
		)
	}

	for i, provider := range c.Providers {
		if provider.Name != string(ollama) {
			return fmt.Errorf(
				"providers[%d].name: unsupported provider %q; supported: %q",
				i,
				provider.Name,
				ollama,
			)
		}

		// Проверяем формат адреса; сетевые запросы здесь не выполняются.
		u, err := url.Parse(provider.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return fmt.Errorf(
				"providers[%d].url must be an absolute HTTP or HTTPS URL, got %q",
				i,
				provider.URL,
			)
		}

		if len(provider.Models) == 0 {
			return fmt.Errorf(
				"providers[%d].models must contain at least one model",
				i,
			)
		}

		for j, model := range provider.Models {
			if model.Name == "" {
				return fmt.Errorf(
					"providers[%d].models[%d].name must not be empty",
					i,
					j,
				)
			}
		}
	}

	// Пустой список экспериментов не создаёт заданий для выполнения.
	if len(c.Experiments) == 0 {
		return fmt.Errorf(
			"experiments must contain at least one experiment",
		)
	}

	for i, experiment := range c.Experiments {
		if experiment.Name == "" {
			return fmt.Errorf(
				"experiments[%d].name must not be empty",
				i,
			)
		}

		// Число повторов задаётся явно: пропущенное поле также имеет значение 0.
		if experiment.Repeat <= 0 {
			return fmt.Errorf(
				"experiments[%d] (%q): repeat must be explicitly set to a positive integer",
				i,
				experiment.Name,
			)
		}

		if len(experiment.Modes) == 0 {
			return fmt.Errorf(
				"experiments[%d].modes must contain at least one mode",
				i,
			)
		}

		// Допускаем только реализованные режимы формирования промпта.
		for j, mode := range experiment.Modes {
			switch Mode(mode) {
			case Direct, CoT:
			default:
				return fmt.Errorf(
					"experiments[%d].modes[%d]: unsupported mode %q; supported: %q, %q",
					i,
					j,
					mode,
					Direct,
					CoT,
				)
			}
		}

		if len(experiment.Tasks) == 0 {
			return fmt.Errorf(
				"experiments[%d].tasks must contain at least one task",
				i,
			)
		}

		// Дополняем ошибку задачи её положением в конфигурации.
		for j, task := range experiment.Tasks {
			if err := validateTask(task); err != nil {
				return fmt.Errorf(
					"experiments[%d].tasks[%d]: %w",
					i,
					j,
					err,
				)
			}
		}
	}

	return nil
}

// validateTask проверяет структуру задачи и наличие текста вопросов.
// Синтаксис шаблонов и подстановки проверяются при рендеринге во время
// создания плана эксперимента, чтобы не выполнять рендеринг дважды.
func validateTask(task Task) error {
	if len(task.Questions) == 0 {
		return fmt.Errorf(
			"questions must contain at least one question",
		)
	}

	// При нормализации отсутствующий vars заменяется одним пустым набором.
	// Явный vars: [] остаётся пустым и не должен молча исключать задачу из плана.
	if len(task.Vars) == 0 {
		return fmt.Errorf(
			"vars must contain at least one variable set; omit vars for a task without substitutions",
		)
	}

	for i, question := range task.Questions {
		if strings.TrimSpace(question.Template) == "" {
			return fmt.Errorf(
				"questions[%d].template must not be empty",
				i,
			)
		}
	}

	return nil
}
