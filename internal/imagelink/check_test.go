package imagelink

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeDoer struct {
	status int
	body   string
	length int64
	err    error
	calls  int
}

func (f *fakeDoer) Do(*http.Request) (*http.Response, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, ContentLength: f.length, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

const (
	gif  = "GIF89a......"
	avif = "\x00\x00\x00\x20ftypavif...."
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name, link    string
		doer          fakeDoer
		warning, fail string
	}{
		{"gif", "https://example.com/a.gif", fakeDoer{status: 200, body: gif}, "", ""},
		{"avif", "https://example.com/a", fakeDoer{status: 200, body: avif}, "", ""},
		{"page instead of image", "https://example.com/a", fakeDoer{status: 200, body: "<!DOCTYPE html><html>"}, "", "web page"},
		{"other file", "https://example.com/a", fakeDoer{status: 200, body: "%PDF-1.4"}, "", "isn't a PNG"},
		{"missing", "https://example.com/a", fakeDoer{status: 404}, "", "404"},
		{"unreachable", "https://example.com/a", fakeDoer{err: errors.New("x")}, "", "didn't answer"},
		{"discord attachment", "https://cdn.discordapp.com/attachments/1/2/a.gif?ex=1", fakeDoer{status: 200, body: gif}, "stop working", ""},
		{"large", "https://example.com/a.gif", fakeDoer{status: 200, body: gif, length: 20 << 20}, "20 MB", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warning, err := New(&tt.doer).Check(t.Context(), tt.link)
			if (err != nil) != (tt.fail != "") || (err != nil && !strings.Contains(err.Error(), tt.fail)) {
				t.Errorf("err = %v, want %q", err, tt.fail)
			}
			if (warning != "") != (tt.warning != "") || !strings.Contains(warning, tt.warning) {
				t.Errorf("warning = %q, want %q", warning, tt.warning)
			}
		})
	}
}

func TestCheck_BadLinkIsNeverFetched(t *testing.T) {
	doer := &fakeDoer{}
	if _, err := New(doer).Check(t.Context(), "file:///C:/cat.gif"); err == nil || doer.calls != 0 {
		t.Errorf("err = %v, calls = %d", err, doer.calls)
	}
}
