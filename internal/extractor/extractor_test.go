package extractor

import (
	"context"
	"errors"
	"testing"
)

func TestExtractValidationAndDeadSession(t *testing.T) {
	if _, err := Extract(context.Background(), nil, Browser{}, nil); !errors.Is(err, ErrNoLinksSelected) {
		t.Fatalf("expected ErrNoLinksSelected, got %v", err)
	}
	if !sessionIsDead(errors.New("Target closed")) {
		t.Fatal("expected Target closed to be recognized as dead session")
	}
	if sessionIsDead(errors.New("validation failed")) {
		t.Fatal("unexpected dead session match")
	}
}
