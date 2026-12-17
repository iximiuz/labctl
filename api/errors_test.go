package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBareMachineRefusalIsNotSupportedForBareVMs(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want bool
	}{
		{"tunnel", http.StatusBadRequest, `{"error":"Tunnels are not supported on bare machines."}`, true},
		{"journal", http.StatusBadRequest, `{"error":"Journal streaming is not supported on bare machines."}`, true},
		{"another bad request", http.StatusBadRequest, `{"error":"Missing machine."}`, false},
		{"another status", http.StatusConflict, `{"error":"Tunnels are not supported on bare machines."}`, false},
		{"html page", http.StatusBadRequest, `<html>not supported on bare machines</html>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			_, err := NewClient(ClientOptions{APIBaseURL: srv.URL}).Post(context.Background(), "/plays/1/tunnels", nil, nil, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := errors.Is(err, ErrNotSupportedForBareVMs); got != tc.want {
				t.Fatalf("error %q: got %v, want %v", err, got, tc.want)
			}
			if !tc.want && !errors.As(err, new(*StatusError)) {
				t.Fatalf("error %q is not a StatusError", err)
			}
		})
	}
}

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
