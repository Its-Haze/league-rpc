package lcu

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	lcu "github.com/its-haze/lcu-gopher"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
	"github.com/rs/zerolog"
)

// Recorded from a live client sitting in CheckedIntoTournament. The Clash
// team lobby is not a /lol-lobby/v2/lobby, which is what broke presence.
const (
	clashLobby404 = `{"errorCode":"RPC_ERROR","httpStatus":404,"message":"LOBBY_NOT_FOUND"}`

	clashMetadata = `{"currentLobbyStatus":{"isCustom":false,"isPracticeTool":false,` +
		`"lobbyId":"aaaa62ea-2e06-4362-9d27-d604be03f3cf",` +
		`"memberSummonerIds":[94378164,24003379,137647987,66278842,42186945],"queueId":700},` +
		`"lastQueuedLobbyStatus":null}`

	clashQueue700 = `{"id":700,"name":"Clash","type":"CLASH","description":"Clash",` +
		`"detailedDescription":"","isRanked":true,"mapId":11,"gameMode":"CLASSIC",` +
		`"maximumParticipantListSize":5}`
)

// routes maps an LCU path to the status and body it answers with.
func newRoutedClient(t *testing.T, routes map[string]struct {
	status int
	body   string
}) (*Client, *state.Manager) {
	t.Helper()
	stateMgr := state.NewManager(zerolog.Nop())
	c := &Client{state: stateMgr, logger: zerolog.Nop()}
	c.getFn = func(path string) (*http.Response, error) {
		r, ok := routes[path]
		if !ok {
			return nil, fmt.Errorf("no route for %s", path)
		}
		return &http.Response{
			StatusCode: r.status,
			Body:       io.NopCloser(strings.NewReader(r.body)),
		}, nil
	}
	return c, stateMgr
}

func clashRoutes() map[string]struct {
	status int
	body   string
} {
	return map[string]struct {
		status int
		body   string
	}{
		"/lol-lobby/v2/lobby":                              {http.StatusNotFound, clashLobby404},
		"/lol-gameflow/v1/gameflow-metadata/player-status": {http.StatusOK, clashMetadata},
		"/lol-game-queues/v1/queues/700":                   {http.StatusOK, clashQueue700},
	}
}

func TestRefreshLobbyAndQueue_ResolvesClashWithoutALobby(t *testing.T) {
	c, stateMgr := newRoutedClient(t, clashRoutes())

	if !c.refreshLobbyAndQueue() {
		t.Fatal("refreshLobbyAndQueue() = false, want true (metadata path should resolve Clash)")
	}

	got := stateMgr.Get()
	if got.QueueName != "Clash" {
		t.Errorf("QueueName = %q, want %q", got.QueueName, "Clash")
	}
	if got.QueueType != "CLASH" {
		t.Errorf("QueueType = %q, want %q", got.QueueType, "CLASH")
	}
	if got.QueueID != types.QueueID(700) {
		t.Errorf("QueueID = %d, want 700", got.QueueID)
	}
	if got.MapID != types.MapSummonersRift {
		t.Errorf("MapID = %d, want %d", got.MapID, types.MapSummonersRift)
	}
	if got.GameMode != types.GameModeClassic {
		t.Errorf("GameMode = %q, want CLASSIC", got.GameMode)
	}
	if got.Players != 5 || got.MaxPlayers != 5 {
		t.Errorf("Players/MaxPlayers = %d/%d, want 5/5", got.Players, got.MaxPlayers)
	}
	if got.IsCustom || got.IsPractice {
		t.Errorf("IsCustom/IsPractice = %v/%v, want false/false", got.IsCustom, got.IsPractice)
	}
}

// Before the metadata refresh existed, Clash presence fell through to the
// CLASSIC default and showed the map name where the queue belongs.
func TestRefreshLobbyAndQueue_ClashDetailsAreNotTheMapName(t *testing.T) {
	c, stateMgr := newRoutedClient(t, clashRoutes())
	c.refreshLobbyAndQueue()

	if name := stateMgr.Get().GetQueueName(); name == "" || name == "Summoner's Rift" {
		t.Errorf("GetQueueName() = %q, want the resolved queue name", name)
	}
}

func TestFetchQueueInfo_ErrorBodyDoesNotBlankTheName(t *testing.T) {
	routes := map[string]struct {
		status int
		body   string
	}{
		"/lol-game-queues/v1/queues/700": {http.StatusNotFound, clashLobby404},
	}
	c, _ := newRoutedClient(t, routes)

	if _, err := c.fetchQueueInfo(700); err == nil {
		t.Fatal("fetchQueueInfo() error = nil, want an error on a non-200 response")
	}
}

func TestResolveLobbyFromMetadata_KeepsKnownNameWhenQueueLookupFails(t *testing.T) {
	routes := map[string]struct {
		status int
		body   string
	}{
		"/lol-game-queues/v1/queues/700": {http.StatusNotFound, clashLobby404},
	}
	c, stateMgr := newRoutedClient(t, routes)
	stateMgr.UpdateField(func(s *state.State) { s.QueueName = "Clash" })

	c.resolveLobbyFromMetadata("lobby-1", 700, 5, false, false)

	if got := stateMgr.Get().QueueName; got != "Clash" {
		t.Errorf("QueueName = %q, want it kept as %q", got, "Clash")
	}
}

// The gameflow phase event is the only signal Clash gives us, so it has to
// re-resolve the queue; nothing else fires during a Clash check-in.
func TestHandleGameFlowPhaseUpdate_CheckedIntoTournamentResolvesQueue(t *testing.T) {
	c, stateMgr := newRoutedClient(t, clashRoutes())

	c.handleGameFlowPhaseUpdate(&lcu.Event{
		EventType: "Update",
		URI:       "/lol-gameflow/v1/gameflow-phase",
		Data:      string(types.GameFlowCheckedIntoTournament),
	})

	got := stateMgr.Get()
	if got.GameFlowPhase != types.GameFlowCheckedIntoTournament {
		t.Errorf("GameFlowPhase = %q, want CheckedIntoTournament", got.GameFlowPhase)
	}
	if got.QueueName != "Clash" {
		t.Errorf("QueueName = %q, want %q", got.QueueName, "Clash")
	}
}

// lcu-gopher runs each handler in its own goroutine, so a slow queue lookup for
// GameStart must not finish after InProgress and drag the phase backwards.
func TestHandleGameFlowPhaseUpdate_SlowLookupDoesNotRewindPhase(t *testing.T) {
	c, stateMgr := newRoutedClient(t, clashRoutes())
	routed := c.getFn

	blocked, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	c.getFn = func(path string) (*http.Response, error) {
		if held.CompareAndSwap(false, true) {
			close(blocked)
			<-release
		}
		return routed(path)
	}
	phaseEvent := func(p types.GameFlowPhase) *lcu.Event {
		return &lcu.Event{EventType: "Update", URI: "/lol-gameflow/v1/gameflow-phase", Data: string(p)}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.handleGameFlowPhaseUpdate(phaseEvent(types.GameFlowGameStart))
	}()
	<-blocked
	c.handleGameFlowPhaseUpdate(phaseEvent(types.GameFlowInProgress))
	close(release)
	<-done

	if got := stateMgr.Get().GameFlowPhase; got != types.GameFlowInProgress {
		t.Fatalf("GameFlowPhase = %q, want InProgress", got)
	}
}

// With no lobby the metadata still answers, with queueId -1. Looking that up
// 404s and logs a warning, so it has to count as finding nothing.
func TestRefreshLobbyAndQueue_NoLobbySkipsTheQueueLookup(t *testing.T) {
	tests := []struct {
		name     string
		isCustom bool
		found    bool
		queue    string
	}{
		{"idle in client", false, false, "Clash"},
		{"custom lobby without a queue", true, true, "Custom Game"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			routes := clashRoutes()
			meta := routes["/lol-gameflow/v1/gameflow-metadata/player-status"]
			meta.body = fmt.Sprintf(`{"currentLobbyStatus":{"isCustom":%t,"isPracticeTool":false,`+
				`"lobbyId":"","memberSummonerIds":[],"queueId":-1}}`, tt.isCustom)
			routes["/lol-gameflow/v1/gameflow-metadata/player-status"] = meta

			c, stateMgr := newRoutedClient(t, routes)
			routed := c.getFn
			c.getFn = func(path string) (*http.Response, error) {
				if strings.HasPrefix(path, "/lol-game-queues/") {
					t.Errorf("unexpected queue lookup: %s", path)
				}
				return routed(path)
			}
			stateMgr.UpdateField(func(s *state.State) { s.QueueName = "Clash" })

			if got := c.refreshLobbyAndQueue(); got != tt.found {
				t.Errorf("refreshLobbyAndQueue() = %v, want %v", got, tt.found)
			}
			if got := stateMgr.Get().QueueName; got != tt.queue {
				t.Errorf("QueueName = %q, want %q", got, tt.queue)
			}
		})
	}
}
