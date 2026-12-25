package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const claudeCodePrefix = "claude-code/"

type claudeCodeEnvelope struct {
	IsError          bool            `json:"is_error"`
	Subtype          string          `json:"subtype"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

func isClaudeCode(model string) bool {
	return strings.HasPrefix(model, claudeCodePrefix)
}

func (c *Client) claudeCodeGenerate(ctx context.Context, call prompt) (string, error) {
	schema, err := json.Marshal(call.schema)
	if err != nil {
		return "", fmt.Errorf("llm: %s encode schema: %w", call.name, err)
	}
	run, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	command := exec.CommandContext(run, "claude", "-p",
		"--model", strings.TrimPrefix(c.config.Model, claudeCodePrefix),
		"--output-format", "json",
		"--json-schema", string(schema),
		"--system-prompt", call.system,
		"--tools", "",
		"--setting-sources", "",
		"--strict-mcp-config",
		"--no-session-persistence",
		"--disable-slash-commands",
	)
	command.Dir = os.TempDir()
	command.Stdin = strings.NewReader(strings.ToValidUTF8(call.user, ""))
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("llm: %s claude: %w: %s", call.name, err, truncate(strings.TrimSpace(stderr.String()), errorBodyBytes))
	}
	var envelope claudeCodeEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		return "", fmt.Errorf("llm: %s claude decode: %w: %s", call.name, err, truncate(strings.TrimSpace(stdout.String()), errorBodyBytes))
	}
	structured := strings.TrimSpace(string(envelope.StructuredOutput))
	if envelope.IsError || envelope.Subtype != "success" || structured == "" || structured == "null" {
		return "", fmt.Errorf("llm: %s claude: %s: %s", call.name, envelope.Subtype, truncate(strings.TrimSpace(envelope.Result), errorBodyBytes))
	}
	return structured, nil
}
