package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestUntilSuccessDoesNotWaitAfterLastAttempt(t *testing.T) {
	failing := errors.New("still failing")
	attempts := 0

	start := time.Now()
	err := UntilSuccess(context.Background(), func() error {
		attempts++
		return failing
	}, 2, 300*time.Millisecond)
	elapsed := time.Since(start)

	if !errors.Is(err, failing) {
		t.Fatalf("expected the last error, got: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got: %d", attempts)
	}
	// One delay between the two attempts, none after the last one.
	if elapsed >= 550*time.Millisecond {
		t.Fatalf("expected about one retry delay (300ms), took %v", elapsed)
	}
}
