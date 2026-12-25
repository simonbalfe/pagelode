package pipeline

import (
	"errors"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/llm"
)

func NewClassifier(configuration config.Config, enabled bool) (detect.Classifier, error) {
	if !enabled {
		return nil, nil
	}
	if configuration.LLMAPIKey == "" && !llm.IsLocalCLI(configuration.LLMModel) {
		return nil, errors.New("--llm needs OPENROUTER_API_KEY or a claude-code/ or pi/ PAGELODE_LLM_MODEL")
	}
	return llm.New(llm.Config{BaseURL: configuration.LLMBaseURL, APIKey: configuration.LLMAPIKey, Model: configuration.LLMModel, MaxInputTokens: configuration.LLMMaxInputTokens, Timeout: configuration.LLMTimeout, NoThinking: configuration.LLMNoThinking, ProviderSort: configuration.LLMProviderSort}), nil
}
