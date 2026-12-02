package provider

import (
	"net/http"
)

type Name string

const (
	Ollama Name = "ollama"
)

var BaseAddresse = map[Name]string{
	Ollama: "http://localhost:11434",
}

type client struct {
	client *http.Client
}

func NewClient() *client {
	return &client{}
}
