package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// OllamaConfig содержит настройки генерации для Ollama.
// Указатели позволяют отличать отсутствующее значение от явно заданного нуля.
type OllamaConfig struct {
	Temperature *float64 `yaml:"temperature" json:"temperature,omitempty"`
	Seed        *int64   `yaml:"seed" json:"seed,omitempty"`
	NumPredict  *int     `yaml:"num_predict" json:"num_predict,omitempty"`
	Stream      *bool
}

// Model описывает модель и её настройки у выбранного провайдера.
type Model struct {
	Name string `yaml:"name"`
	// Config сохраняет исходный узел YAML для разбора с учётом провайдера.
	Config yaml.Node `yaml:"config"`
	// Options содержит разобранные настройки и не загружается из YAML.
	Options any `yaml:"-"`
}

// Provider задаёт провайдера, его адрес и доступные для экспериментов модели.
type Provider struct {
	Name   string  `yaml:"name"`
	URL    string  `yaml:"url"`
	Models []Model `yaml:"models"`
}

// Question содержит шаблон промпта с подстановками вида {{name}}.
type Question struct {
	Template string `yaml:"template"`
}

// Task объединяет формулировки вопросов и наборы переменных.
// Каждый вопрос сочетается с каждым набором Vars.
type Task struct {
	Questions []Question          `yaml:"questions"`
	Vars      []map[string]string `yaml:"vars"`
}

// Experiment задаёт задачи, режимы и число повторов для всех моделей конфигурации.
type Experiment struct {
	Name   string   `yaml:"name"`
	Repeat int      `yaml:"repeat"`
	Modes  []string `yaml:"modes"`
	Tasks  []Task   `yaml:"tasks"`
}

// Config описывает структуру YAML-файла экспериментов.
type Config struct {
	SсhemaVersion string       `yaml:"schema_version"`
	Providers     []Provider   `yaml:"providers"`
	Experiments   []Experiment `yaml:"experiments"`
}

// New загружает YAML-файл, нормализует и проверяет конфигурацию,
// затем разбирает настройки моделей в типы соответствующих провайдеров.
func New(path *string) (*Config, error) {
	file, err := os.Open(*path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	var cfg Config

	decoder := yaml.NewDecoder(file)
	// Отклоняем неизвестные поля структуры; содержимое Model.Config
	// разбирается отдельно в ParseModelConfig.
	decoder.KnownFields(true)

	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}

	// Удаляем крайние пробелы и задаём значения по умолчанию до проверок.
	cfg.normaliz()

	if err := cfg.validat(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	// Сохраняем разобранные настройки в исходных элементах конфигурации.
	for i := range cfg.Providers {
		p := &cfg.Providers[i]

		for j := range p.Models {
			m := &p.Models[j]

			options, err := parseModelConfig(p.Name, *m)
			if err != nil {
				return nil, err
			}

			m.Options = options
		}
	}

	return &cfg, nil
}

// parseModelConfig преобразует узел Model.Config в настройки провайдера.
// Для Ollama возвращает *OllamaConfig; неизвестный провайдер вызывает ошибку.
func parseModelConfig(providerName string, m Model) (any, error) {
	var target any

	switch providerName {
	case "ollama":
		target = &OllamaConfig{}
	default:
		return nil, fmt.Errorf("unsupported provider: %s", providerName)
	}

	// Отсутствующий config означает настройки по умолчанию.
	if m.Config.Kind == 0 {
		return target, nil
	}

	// Настройки должны быть YAML-отображением с парами «ключ: значение».
	if m.Config.Kind != yaml.MappingNode {
		return nil, fmt.Errorf(
			"provider %q, model %q: config must be a mapping",
			providerName, m.Name,
		)
	}

	if err := m.Config.Decode(target); err != nil {
		return nil, fmt.Errorf(
			"provider %q, model %q: decode config: %w",
			providerName, m.Name, err,
		)
	}

	return target, nil
}
