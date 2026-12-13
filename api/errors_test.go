package api

import (
	"errors"
	"testing"
)

func TestNotFoundErrorKeepsServerMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"api error", `{"error":"Course isn't started. Please start it first."}`, "not found: Course isn't started. Please start it first."},
		{"status message", `{"statusCode":404,"statusMessage":"Lesson not found."}`, "not found: Lesson not found."},
		{"empty body", ``, "not found"},
		{"html page", `<html>404</html>`, "not found"},
		{"blank message", `{"error":"  "}`, "not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := notFoundError([]byte(tc.body))
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("error %v doesn't match ErrNotFound", err)
			}
			if err.Error() != tc.want {
				t.Fatalf("got %q, want %q", err.Error(), tc.want)
			}
		})
	}
}
