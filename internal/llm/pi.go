package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"
)

const piPrefix = "pi/"

const piJSONRule = "\n\nReturn only one JSON object that matches this JSON Schema, with no prose and no code fences:\n"

func IsLocalCLI(model string) bool {
	return isClaudeCode(model) || isPi(model)
}

func isPi(model string) bool {
	return strings.HasPrefix(model, piPrefix)
}

func (c *Client) piGenerate(ctx context.Context, call prompt) (string, error) {
	schema, err := json.Marshal(call.schema)
	if err != nil {
		return "", fmt.Errorf("llm: %s encode schema: %w", call.name, err)
	}
	run, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	command := exec.CommandContext(run, "pi", "-p",
		"--model", strings.TrimPrefix(c.config.Model, piPrefix),
		"--system-prompt", call.system+piJSONRule+string(schema),
		"--no-session",
		"--no-tools",
		"--no-context-files",
		"--no-skills",
		"--no-prompt-templates",
		"--no-mcp",
		"--offline",
	)
	command.Dir = os.TempDir()
	command.Stdin = strings.NewReader(strings.ToValidUTF8(call.user, ""))
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("llm: %s pi: %w: %s", call.name, err, stderrTail(stderr.String()))
	}
	content, ok := jsonObject(stdout.String())
	if !ok {
		return "", fmt.Errorf("llm: %s pi: no JSON object in answer: %s", call.name, stderrTail(stdout.String()))
	}
	return content, nil
}

func jsonObject(text string) (string, bool) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return "", false
	}
	candidate := text[start : end+1]
	return candidate, json.Valid([]byte(candidate))
}

func stderrTail(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= errorBodyBytes {
		return text
	}
	start := len(text) - errorBodyBytes
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}
