package detect

import (
	"strings"
	"testing"
)

func TestWriteCodeHandlesNilNode(t *testing.T) {
	var builder strings.Builder
	writeCode(&builder, nil)
	if builder.Len() != 0 {
		t.Fatalf("expected empty output, got %q", builder.String())
	}
}
