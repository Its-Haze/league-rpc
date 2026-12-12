package lcu

import (
	"net/http"
	"testing"

	lcu "github.com/its-haze/lcu-gopher"
)

func TestFetchDiscordLinked(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		linked bool
		errs   bool
	}{
		{"linked", http.StatusOK, "true", true, false},
		{"unlinked", http.StatusOK, "false", false, false},
		{"endpoint gone", http.StatusNotFound, `{"httpStatus":404}`, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newRoutedClient(t, map[string]struct {
				status int
				body   string
			}{"/lol-chat/v1/is-discord-linked": {tt.status, tt.body}})

			if err := c.fetchDiscordLinked(); (err != nil) != tt.errs {
				t.Fatalf("fetchDiscordLinked() error = %v, want error %v", err, tt.errs)
			}
			if got := c.DiscordLinked(); got != tt.linked {
				t.Errorf("DiscordLinked() = %v, want %v", got, tt.linked)
			}
		})
	}
}

func TestDiscordLinkedFollowsEventsAndDisconnect(t *testing.T) {
	c, _ := newRoutedClient(t, nil)
	send := func(eventType string, data interface{}) {
		c.handleDiscordLinkedUpdate(&lcu.Event{EventType: eventType, Data: data})
	}

	send("Update", true)
	if !c.DiscordLinked() {
		t.Fatal("expected linked after an Update carrying true")
	}
	send("Update", "garbage")
	if !c.DiscordLinked() {
		t.Fatal("an unreadable update must keep the last known value")
	}
	send("Delete", nil)
	if c.DiscordLinked() {
		t.Fatal("expected unlinked after a Delete")
	}

	send("Update", true)
	if err := c.Disconnect(); err != nil {
		t.Fatalf("Disconnect() failed: %v", err)
	}
	if c.DiscordLinked() {
		t.Fatal("a closed League client must not leave the hint up")
	}
}
