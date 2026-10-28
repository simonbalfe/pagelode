package fetch

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func PDFText(ctx context.Context, body []byte) (string, error) {
	command := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-q", "-", "-")
	command.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("pdf: pdftotext: %w %s", err, strings.TrimSpace(stderr.String()))
	}
	pages := strings.Split(stdout.String(), "\f")
	result := make([]string, 0, len(pages))
	for _, page := range pages {
		if value := tidy(page); value != "" {
			result = append(result, value)
		}
	}
	return strings.Join(result, "\n\n"), nil
}
