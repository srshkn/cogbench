package config

import (
	"strings"
)

// normaliz подготавливает конфигурацию к валидации: удаляет крайние пробелы
// в служебных строках и задаёт значения по умолчанию для URL и наборов переменных.
// Тексты шаблонов и значения переменных сохраняются без изменений.
func (c *Config) normaliz() {
	c.SсhemaVersion = strings.TrimSpace(c.SсhemaVersion)

	// Нормализуем имена провайдеров, адреса и имена моделей.
	for i := range c.Providers {
		provider := &c.Providers[i]
		provider.Name = strings.TrimSpace(provider.Name)

		provider.URL = strings.TrimSpace(provider.URL)

		// Для Ollama без указанного адреса используем локальный сервер.
		if provider.URL == "" && provider.Name == string(ollama) {
			provider.URL = string(baseURLOllama)
		}

		for j := range provider.Models {
			model := &provider.Models[j]
			model.Name = strings.TrimSpace(model.Name)
		}
	}

	// Удаляем крайние пробелы в именах экспериментов и названиях режимов.
	for i := range c.Experiments {
		experiment := &c.Experiments[i]
		experiment.Name = strings.TrimSpace(experiment.Name)

		experiment.Protocol = strings.TrimSpace(experiment.Protocol)
		if experiment.Protocol == "" {
			experiment.Protocol = "single"
		}
		if experiment.Protocol == "debate" {
			if experiment.DebateSettings != nil && experiment.Interventions == nil {
				experiment.Interventions = []string{"none"}
			}
			continue
		}
		for j := range experiment.Modes {
			experiment.Modes[j] = strings.TrimSpace(
				experiment.Modes[j],
			)
		}

		for j := range experiment.Tasks {
			task := &experiment.Tasks[j]

			// Задача без vars получает один вариант без подстановок.
			// Явный vars: [] сохраняем, чтобы валидация сообщила об ошибке.
			if experiment.Protocol == "single" && task.Vars == nil {
				task.Vars = []map[string]string{{}}
			}
		}
	}
}
