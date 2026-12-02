package ollama

type ModelDetails struct {
	Family            string `json:"family"`
	QuantizationLevel string `json:"quantization_level"`
}

type Model struct {
	Model   string       `json:"model"`
	Digest  string       `json:"digest"`
	Details ModelDetails `json:"ditails"`
}

type ListModelsResponse struct {
	Models []Model `json:"models"`
}
