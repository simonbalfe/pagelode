package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const promptsDir = "prompts"

func savePrompt(directory string, user string) (string, error) {
	if directory == "" {
		return "", nil
	}
	sum := sha256.Sum256([]byte(judgeSystem + "\n\n---\n\n" + user))
	name := hex.EncodeToString(sum[:])
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", fmt.Errorf("audit: prompts: %w", err)
	}
	path := filepath.Join(directory, name+".txt")
	if _, err := os.Stat(path); err == nil {
		return name, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("audit: prompts: %w", err)
	}
	if err := os.WriteFile(path, []byte(judgeSystem+"\n\n---\n\n"+user), 0o644); err != nil {
		return "", fmt.Errorf("audit: prompts: %w", err)
	}
	return name, nil
}
