package schema

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed bot-api.json
var raw []byte

type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type Method struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parameters  []Parameter `json:"parameters"`
}

type Spec struct {
	BaseURL string   `json:"base_url"`
	Methods []Method `json:"methods"`
}

func Load() (*Spec, error) {
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("parse embedded schema: %w", err)
	}
	if s.BaseURL == "" {
		s.BaseURL = "https://api.telegram.org"
	}
	return &s, nil
}
