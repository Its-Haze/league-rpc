package discord

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/rs/zerolog"
)

// fakeIpcConn stands in for a real named-pipe connection, letting tests
// simulate a send failing (e.g. Discord's Ctrl+R reload) without a real pipe.
type fakeIpcConn struct {
	sendErr   error
	closed    bool
	sendCalls int
	sent      [][]byte
}

func (f *fakeIpcConn) Send(opcode int32, payload []byte) ([]byte, error) {
	f.sendCalls++
	f.sent = append(f.sent, append([]byte(nil), payload...))
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	return []byte(`{"cmd":"SET_ACTIVITY","data":{"code":1000}}`), nil
}

func (f *fakeIpcConn) Close() error {
	f.closed = true
	return nil
}

func newTestClient(t *testing.T, conns ...*fakeIpcConn) *Client {
	t.Helper()
	i := 0
	c := NewClient(config.NewStore(config.DefaultConfig()), zerolog.Nop())
	c.dial = func() (ipcConn, error) {
		if i >= len(conns) {
			t.Fatalf("dial called more times than test provided fake connections")
		}
		conn := conns[i]
		i++
		return conn, nil
	}
	return c
}

// Discord only drops an activity on a null; an empty activity object still
// registers one, showing the bare app name with a timer.
func TestClient_ClearPresenceSendsNullActivity(t *testing.T) {
	conn := &fakeIpcConn{}
	c := newTestClient(t, conn)

	if err := c.Connect(); err != nil {
		t.Fatalf("Connect() failed: %v", err)
	}
	if err := c.UpdatePresence(&RPCData{Details: "In Game"}); err != nil {
		t.Fatalf("UpdatePresence() failed: %v", err)
	}
	if err := c.ClearPresence(); err != nil {
		t.Fatalf("ClearPresence() failed: %v", err)
	}

	var frame struct {
		Args struct {
			Activity *json.RawMessage `json:"activity"`
		} `json:"args"`
	}
	last := conn.sent[len(conn.sent)-1]
	if err := json.Unmarshal(last, &frame); err != nil {
		t.Fatalf("failed to parse the SET_ACTIVITY frame: %v", err)
	}
	if frame.Args.Activity != nil && string(*frame.Args.Activity) != "null" {
		t.Fatalf("expected a null activity on clear, got %s", *frame.Args.Activity)
	}
}

func TestClient_ConnectThenUpdatePresenceSucceeds(t *testing.T) {
	conn := &fakeIpcConn{}
	c := newTestClient(t, conn)

	if err := c.Connect(); err != nil {
		t.Fatalf("Connect() failed: %v", err)
	}
	if !c.IsConnected() {
		t.Fatal("expected IsConnected() true after Connect()")
	}

	if err := c.UpdatePresence(&RPCData{Details: "In Game", State: "0/0/0"}); err != nil {
		t.Fatalf("UpdatePresence() failed: %v", err)
	}
	if conn.sendCalls != 2 { // handshake + activity
		t.Fatalf("expected 2 sends (handshake + activity), got %d", conn.sendCalls)
	}
}

func TestClient_SendFailureMarksDisconnectedImmediately(t *testing.T) {
	// Regression: Discord's Ctrl+R reload closes the pipe without killing
	// Discord.exe, so nothing but a failed send itself can signal this.
	conn := &fakeIpcConn{}
	c := newTestClient(t, conn)

	if err := c.Connect(); err != nil {
		t.Fatalf("Connect() failed: %v", err)
	}

	conn.sendErr = errors.New("The pipe is being closed.")
	if err := c.UpdatePresence(&RPCData{Details: "In Game"}); err == nil {
		t.Fatal("expected UpdatePresence() to fail once the pipe write fails")
	}

	if c.IsConnected() {
		t.Fatal("expected IsConnected() false immediately after a failed send, not after a process check")
	}

	// A second call must fail fast (not connected) rather than reuse the dead conn.
	if err := c.UpdatePresence(&RPCData{Details: "In Game"}); err == nil {
		t.Fatal("expected UpdatePresence() to keep failing while disconnected")
	}
}

func TestClient_ReconnectsWithFreshConnectionAfterDisconnect(t *testing.T) {
	first := &fakeIpcConn{}
	second := &fakeIpcConn{}
	c := newTestClient(t, first, second)

	if err := c.Connect(); err != nil {
		t.Fatalf("first Connect() failed: %v", err)
	}
	if err := c.Disconnect(); err != nil {
		t.Fatalf("Disconnect() failed: %v", err)
	}
	if !first.closed {
		t.Fatal("expected the first connection to be closed on Disconnect()")
	}
	if c.IsConnected() {
		t.Fatal("expected IsConnected() false after Disconnect()")
	}

	if err := c.Connect(); err != nil {
		t.Fatalf("second Connect() failed: %v", err)
	}
	if !c.IsConnected() {
		t.Fatal("expected IsConnected() true after reconnecting")
	}
	if err := c.UpdatePresence(&RPCData{Details: "In Game"}); err != nil {
		t.Fatalf("UpdatePresence() on the new connection failed: %v", err)
	}
	if second.sendCalls == 0 {
		t.Fatal("expected sends to go through the new connection")
	}
}

func TestClient_ClearPresenceNoopsWhenNotConnected(t *testing.T) {
	c := newTestClient(t)
	if err := c.ClearPresence(); err != nil {
		t.Fatalf("expected ClearPresence() to no-op without error when disconnected, got %v", err)
	}
}

// scriptedIpcConn returns its replies in order, then repeats the last one.
type scriptedIpcConn struct {
	fakeIpcConn
	replies []string
}

func (s *scriptedIpcConn) Send(opcode int32, payload []byte) ([]byte, error) {
	s.fakeIpcConn.Send(opcode, payload)
	if opcode == opcodeHandshake {
		return []byte(`{"cmd":"DISPATCH","evt":"READY","data":{"v":1}}`), nil
	}
	r := s.replies[0]
	if len(s.replies) > 1 {
		s.replies = s.replies[1:]
	}
	return []byte(r), nil
}

const (
	replyStripped = `{"cmd":"SET_ACTIVITY","data":{"details":"In Game","assets":{}},"evt":null}`
	replyKept     = `{"cmd":"SET_ACTIVITY","data":{"details":"In Game","assets":{"large_image":"mp:external/x/https/a","small_image":"mp:external/y/https/b"}},"evt":null}`
)

func connectScripted(t *testing.T, replies ...string) (*Client, *scriptedIpcConn) {
	t.Helper()
	conn := &scriptedIpcConn{replies: replies}
	c := NewClient(config.NewStore(config.DefaultConfig()), zerolog.Nop())
	c.dial = func() (ipcConn, error) { return conn, nil }
	if err := c.Connect(); err != nil {
		t.Fatalf("Connect() failed: %v", err)
	}
	return c, conn
}

var withImages = &RPCData{Details: "In Game", LargeImage: "https://a", SmallImage: "https://b"}

// Discord 2.0 drops URL images from roughly every other SET_ACTIVITY (seen 2026-12-12).
func TestClient_ResendsWhenDiscordStripsImages(t *testing.T) {
	c, conn := connectScripted(t, replyStripped, replyKept)
	if err := c.UpdatePresence(withImages); err != nil {
		t.Fatalf("UpdatePresence() failed: %v", err)
	}
	if conn.sendCalls != 3 { // handshake + stripped + kept
		t.Fatalf("expected one resend after a stripped reply, got %d sends", conn.sendCalls)
	}
}

func TestClient_GivesUpAfterMaxImageAttempts(t *testing.T) {
	c, conn := connectScripted(t, replyStripped)
	if err := c.UpdatePresence(withImages); err != nil {
		t.Fatalf("a stripped image is not a failed update, got %v", err)
	}
	if got := conn.sendCalls - 1; got != maxImageAttempts {
		t.Fatalf("expected %d activity sends, got %d", maxImageAttempts, got)
	}
	if !c.IsConnected() {
		t.Fatal("stripped images must not drop the connection")
	}
}

func TestClient_NoResendWithoutImages(t *testing.T) {
	c, conn := connectScripted(t, replyStripped)
	if err := c.UpdatePresence(&RPCData{Details: "In Game"}); err != nil {
		t.Fatalf("UpdatePresence() failed: %v", err)
	}
	if conn.sendCalls != 2 {
		t.Fatalf("expected no resend for an activity without images, got %d sends", conn.sendCalls)
	}
}

func TestClient_ErrorReplyIsReported(t *testing.T) {
	c, _ := connectScripted(t, `{"cmd":"SET_ACTIVITY","data":{"code":4000,"message":"child \"state\" fails"},"evt":"ERROR"}`)
	if err := c.UpdatePresence(&RPCData{Details: "In Game", State: "x"}); err == nil {
		t.Fatal("expected an ERROR reply to surface as an error")
	}
	if !c.IsConnected() {
		t.Fatal("a rejected activity must not drop the connection")
	}
}

const leagueApp, tftApp = "league-app", "tft-app"

func useApps(t *testing.T, c *Client, league, tft string) {
	t.Helper()
	cfg := *c.store.Load()
	cfg.DiscordAppID, cfg.TFT.DiscordAppID = league, tft
	t.Setenv("APPDATA", t.TempDir())
	if err := c.store.Apply(cfg); err != nil {
		t.Fatal(err)
	}
}

func lastActivity(t *testing.T, conn *fakeIpcConn) string {
	t.Helper()
	var frame struct {
		Args struct {
			Activity *struct{ Details string } `json:"activity"`
		} `json:"args"`
	}
	if err := json.Unmarshal(conn.sent[len(conn.sent)-1], &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Args.Activity == nil {
		return "cleared"
	}
	return frame.Args.Activity.Details
}

func show(t *testing.T, c *Client, appID, details string) {
	t.Helper()
	if err := c.UpdatePresence(&RPCData{AppID: appID, Details: details}); err != nil {
		t.Fatalf("UpdatePresence(%s) failed: %v", appID, err)
	}
}

// Discord throttles handshakes, so going back and forth must not open more.
func TestClient_SwitchingGamesReusesBothConnections(t *testing.T) {
	league, tft := &fakeIpcConn{}, &fakeIpcConn{}
	c := newTestClient(t, league, tft)
	useApps(t, c, leagueApp, tftApp)
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}

	for range 3 {
		show(t, c, leagueApp, "league")
		show(t, c, tftApp, "tft")
		if got := lastActivity(t, league); got != "cleared" {
			t.Fatalf("League still shows %q under TFT", got)
		}
		if got := lastActivity(t, tft); got != "tft" {
			t.Fatalf("TFT shows %q", got)
		}
	}
	if league.closed || tft.closed {
		t.Error("a connection still in use was closed")
	}

	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if !league.closed || !tft.closed {
		t.Error("Disconnect left a connection open")
	}
}

func TestClient_ClosesAnAppNoGameUsesAnyMore(t *testing.T) {
	old, replacement := &fakeIpcConn{}, &fakeIpcConn{}
	c := newTestClient(t, old, replacement)
	useApps(t, c, leagueApp, "")
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	show(t, c, leagueApp, "league")
	useApps(t, c, "other-app", "")
	show(t, c, "other-app", "league")
	if !old.closed || lastActivity(t, old) != "cleared" {
		t.Error("the replaced application was not cleared and closed")
	}
}

func TestClient_SlowSwitchGivesUpAndReconnectsAsThatApp(t *testing.T) {
	first, late, third := &fakeIpcConn{}, &fakeIpcConn{}, &fakeIpcConn{}
	c := newTestClient(t, first)
	useApps(t, c, leagueApp, tftApp)
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}

	release := make(chan struct{})
	c.switchTimeout = 10 * time.Millisecond
	c.dial = func() (ipcConn, error) { <-release; return late, nil }
	if err := c.UpdatePresence(&RPCData{AppID: tftApp, Details: "tft"}); err == nil {
		t.Fatal("expected the switch to give up")
	}
	if c.IsConnected() || !first.closed {
		t.Fatal("expected a disconnect so the supervisor reconnects")
	}
	close(release)

	c.dial = func() (ipcConn, error) { return third, nil }
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(third.sent[0]), tftApp) {
		t.Errorf("reconnected with %s, want %s", third.sent[0], tftApp)
	}
}

func TestMapStateToPresence_PicksTheAppPerGame(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DiscordAppID, cfg.TFT.DiscordAppID = leagueApp, tftApp
	league, tft := state.NewState(), state.NewState()
	tft.TFTClient = true
	if got := MapStateToPresence(league, cfg).AppID; got != leagueApp {
		t.Errorf("League app = %q", got)
	}
	if got := MapStateToPresence(tft, cfg).AppID; got != tftApp {
		t.Errorf("TFT app = %q", got)
	}
	cfg.TFT.DiscordAppID = ""
	if got := MapStateToPresence(tft, cfg).AppID; got != leagueApp {
		t.Errorf("TFT without its own app = %q, want League's", got)
	}
}

// failingSender rejects updates while fail is set.
type failingSender struct {
	*fakePresenceSender
	fail bool
}

func (f *failingSender) UpdatePresence(rpc *RPCData) error {
	if f.fail {
		return errNotConnected
	}
	return f.fakePresenceSender.UpdatePresence(rpc)
}

func TestUpdater_FailedAppSwitchIsNotUndoneByTheHeartbeat(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DiscordAppID, cfg.TFT.DiscordAppID = leagueApp, tftApp
	sender := &failingSender{fakePresenceSender: newFakePresenceSender()}
	u := NewUpdater(sender, config.NewStore(cfg), zerolog.Nop())

	u.ImmediateUpdate(state.NewState())
	tft := state.NewState()
	tft.TFTClient = true
	sender.fail = true
	u.ImmediateUpdate(tft)
	sender.fail = false
	u.heartbeat()

	if got := sender.sendAt(sender.sendCount() - 1).AppID; got != tftApp {
		t.Errorf("heartbeat sent app %q, want %q", got, tftApp)
	}
}
