package llm

func object(properties map[string]any, required []string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func enumList(values []string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": values}}
}

func nullable(kind string) map[string]any {
	return map[string]any{"type": []string{kind, "null"}}
}
