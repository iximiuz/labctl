package labcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iximiuz/labctl/api"
)

func TestWaitPlay(t *testing.T) {
	defer func(d time.Duration) { playPollInterval = d }(playPollInterval)
	playPollInterval = 5 * time.Millisecond

	tests := []struct {
		name    string
		states  []string // One per poll, the last one repeats. Empty = HTTP 500.
		wantErr []string
	}{
		{name: "stops right away", states: []string{"STOPPED"}},
		{name: "stops eventually", states: []string{"STOPPING", "STOPPING", "STOPPED"}},
		{name: "survives a failed poll", states: []string{"STOPPING", "", "STOPPED"}},
		{
			name:    "never stops",
			states:  []string{"STOPPING"},
			wantErr: []string{"timed out after 200ms waiting for playground play-1 to stop", "last seen state: STOPPING"},
		},
		{
			name:    "every poll fails",
			states:  []string{""},
			wantErr: []string{"timed out after 200ms waiting for playground play-1 to stop", "500"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cli := newWaitTestCLI(t, tt.states)

			err := WaitPlay(context.Background(), cli, "play-1", "stop", 200*time.Millisecond,
				func(p *api.Play) bool { return !p.IsActive() })

			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q doesn't contain %q", err, want)
				}
			}
		})
	}
}

func TestWaitPlayInterrupted(t *testing.T) {
	cli := newWaitTestCLI(t, []string{"STOPPING"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := WaitPlay(ctx, cli, "play-1", "stop", time.Minute, func(p *api.Play) bool { return !p.IsActive() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func newWaitTestCLI(t *testing.T, states []string) CLI {
	t.Helper()

	var polls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := states[min(int(polls.Add(1)), len(states))-1]
		if state == "" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"play-1","status":{"stateEvents":[{"state":%q}]}}`, state)
	}))
	t.Cleanup(srv.Close)

	cli := NewCLI(io.NopCloser(strings.NewReader("")), io.Discard, io.Discard, "test")
	cli.SetClient(api.NewClient(api.ClientOptions{BaseURL: srv.URL, APIBaseURL: srv.URL}))
	return cli
}
