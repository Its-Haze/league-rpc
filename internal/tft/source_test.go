package tft

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/its-haze/league-rpc/internal/riotclient"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
)

const (
	self       = "self-puuid"
	abyssia    = "a4c2238f-9096-4644-8cd2-a511d7b5359f"
	ossia      = "eabd6fec-dd29-4fc2-a70b-92b050bffb35"
	matchStart = int64(1797082343000)
	queueStart = int64(1797082274000)
)

// The payload shapes below were captured from a live client, with every
// identifier replaced.

func presenceJSON(progress string) string {
	packed := `{"activity":{"mode":"game_display_name_queueId_1100","location":"game_map_displayname_22","progress":` + progress + `},"party":{"currentSize":2,"maxSize":3}}`
	return fmt.Sprintf(`{"presences":[
		{"puuid":"friend","product":"teamfighttactics","state":"away","packedData":"bm90IGpzb24=","private":""},
		{"puuid":"self-puuid","product":"league_of_legends","state":"chat","packedData":"","private":"e30="},
		{"puuid":"self-puuid","product":"teamfighttactics","state":"dnd","packedData":%q,"private":%q}]}`,
		base64.StdEncoding.EncodeToString([]byte(packed)),
		base64.StdEncoding.EncodeToString([]byte(`{"accountRank":"SILVER,III,RANKED_TFT"}`)))
}

func started() string { return fmt.Sprintf(`{"type":"START_TIME","value":"%d"}`, matchStart) }

const notInGame = `{"type":"CUSTOM","value":"NotInGame"}`

func sessionsJSON(phase string) string {
	return fmt.Sprintf(`{"a":{"productId":"riot_client","phase":"None"},"b":{"productId":"teamfighttactics","patchlineId":"live","phase":%q}}`, phase)
}

// partyJSON is a party message. activity 0 leaves the party unlocked.
func partyJSON(queue int, activity int64, tactician string) string {
	mode := "null"
	if queue != 0 {
		mode = fmt.Sprintf(`{"gameType":"MATCHED_GAME","queueId":%d,"maxPartySize":3}`, queue)
	}
	payload := fmt.Sprintf(`{"player":{"puuid":"self-puuid","currentParty":{"gameMode":%s,"maxPartySize":3,
		"activityLocked":%t,"activityStartedUtcMillis":%d,"players":[
		{"puuid":"self-puuid","role":"LEADER","metadata":{"memberData":{"TFT.Tactician":%q}}},
		{"puuid":"friend","role":"MEMBER"},
		{"puuid":"other","role":"INVITED"}]}}}`, mode, activity != 0, activity, tactician)
	quoted, _ := json.Marshal(payload)
	return fmt.Sprintf(`{"ackRequired":false,"resource":"parties/v1/notifications/tft","payload":%s}`, quoted)
}

type fakeTransport struct {
	mu        sync.Mutex
	bodies    map[string]string
	handlers  map[string]riotclient.Handler
	connected bool
}

func (f *fakeTransport) Connect() error    { f.setConnected(true); return nil }
func (f *fakeTransport) Disconnect() error { f.setConnected(false); return nil }
func (f *fakeTransport) IsConnected() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.connected }
func (f *fakeTransport) setConnected(v bool) {
	f.mu.Lock()
	f.connected = v
	f.mu.Unlock()
}

func (f *fakeTransport) Subscribe(name string, h riotclient.Handler) error {
	f.handlers[name] = h
	return nil
}

func (f *fakeTransport) Get(_ context.Context, path string) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, ok := f.bodies[path]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (f *fakeTransport) set(path, body string) {
	f.mu.Lock()
	f.bodies[path] = body
	f.mu.Unlock()
}

type fakeLookup map[string]Tactician

func (f fakeLookup) Lookup(_ context.Context, id string) (Tactician, error) {
	if t, ok := f[id]; ok {
		return t, nil
	}
	return Tactician{}, errors.New("unknown")
}

type fakeMatches struct {
	mu sync.Mutex
	m  Match
	ok bool
}

func (f *fakeMatches) Read(string) (Match, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m, f.ok, nil
}

func (f *fakeMatches) set(m Match) {
	f.mu.Lock()
	f.m, f.ok = m, true
	f.mu.Unlock()
}

type fixture struct {
	t         *testing.T
	source    *Source
	transport *fakeTransport
	matches   *fakeMatches
	state     *state.Manager
}

func connect(t *testing.T, phase, progress string, lastMatch ...Match) *fixture {
	t.Helper()
	f := &fixture{
		t: t,
		transport: &fakeTransport{
			handlers: map[string]riotclient.Handler{},
			bodies: map[string]string{
				chatSessionPath: `{"puuid":"self-puuid"}`,
				sessionsPath:    sessionsJSON(phase),
				presencesPath:   presenceJSON(progress),
				discordLinkPath: `{"available":true,"linked":true,"visible":false}`,
			},
		},
		matches: &fakeMatches{},
		state:   state.NewManager(zerolog.Nop()),
	}
	for _, m := range lastMatch {
		f.matches.set(m)
	}
	lookup := fakeLookup{
		abyssia: {Name: "Darkin Abyssia", IconURL: "abyssia.png"},
		ossia:   {Name: "Ossia", IconURL: "ossia.png"},
	}
	f.source = NewSource(f.transport, lookup, f.matches, f.state, zerolog.Nop())
	f.source.refresh, f.source.matchRefresh = 5*time.Millisecond, 5*time.Millisecond
	if err := f.source.Connect(); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = f.source.Disconnect() })
	return f
}

func (f *fixture) party(body string) {
	f.transport.handlers[messageEvent](riotclient.Event{
		EventType: "Create",
		URI:       "/riot-messaging-service/v1/message/parties/v1/notifications/tft",
		Data:      json.RawMessage(body),
	})
}

func (f *fixture) waitFor(what string, ok func(*state.State) bool) {
	f.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok(f.state.Get()) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	f.t.Fatalf("timed out waiting for %s; state %+v", what, *f.state.Get())
}

func phaseIs(want types.GameFlowPhase) func(*state.State) bool {
	return func(s *state.State) bool { return s.GameFlowPhase == want }
}

// One evening: home, lobby, queue, match, post-game, queue again.
func TestSource_FollowsASession(t *testing.T) {
	f := connect(t, "Idle", notInGame)

	f.party(partyJSON(0, 0, abyssia))
	f.waitFor("home", phaseIs(types.GameFlowNone))

	f.party(partyJSON(1100, 0, abyssia))
	f.waitFor("lobby", func(s *state.State) bool {
		return s.GameFlowPhase == types.GameFlowLobby && s.Players == 2 && s.MaxPlayers == 3 &&
			s.QueueName == "Teamfight Tactics (Ranked)" && s.TFTClient
	})

	f.party(partyJSON(1100, queueStart, abyssia))
	f.waitFor("queue with its real start", func(s *state.State) bool {
		return s.GameFlowPhase == types.GameFlowMatchmaking && s.QueueStartTime == queueStart/1000
	})

	f.transport.set(sessionsPath, sessionsJSON("Gameplay"))
	f.transport.handlers[presenceEvent](riotclient.Event{Data: json.RawMessage(presenceJSON(started()))})
	f.waitFor("match with its real start", func(s *state.State) bool {
		return s.GameFlowPhase == types.GameFlowInProgress && s.GameStartTime == matchStart/1000
	})

	// The party stays locked with the old activity on the post-game screen.
	f.transport.set(sessionsPath, sessionsJSON("Idle"))
	f.waitFor("post-game is idle, not a queue", phaseIs(types.GameFlowNone))

	f.party(partyJSON(1100, queueStart+3_600_000, abyssia))
	f.waitFor("the next queue", phaseIs(types.GameFlowMatchmaking))
}

func TestSource_TacticianChangeShowsInAnyPhase(t *testing.T) {
	f := connect(t, "Idle", notInGame)
	f.party(partyJSON(1100, 0, abyssia))
	f.waitFor("first tactician", func(s *state.State) bool { return s.TFTCompanionName == "Darkin Abyssia" })

	f.party(partyJSON(1100, 0, ossia))
	f.waitFor("new tactician", func(s *state.State) bool {
		return s.TFTCompanionName == "Ossia" && s.TFTCompanionIcon == "ossia.png"
	})

	// Riot omits the metadata in the first message after joining a party.
	f.party(partyJSON(1100, 0, ""))
	if got := f.state.Get().TFTCompanionName; got != "Ossia" {
		t.Errorf("tactician = %q after a message without one", got)
	}
}

func TestSource_StartedMidMatch(t *testing.T) {
	f := connect(t, "Gameplay", started())
	f.matches.set(Match{GameID: 1, WrittenAt: time.UnixMilli(matchStart + 60_000), Health: 72, Placement: 3, TacticianID: ossia})

	f.waitFor("everything without a party message", func(s *state.State) bool {
		return s.GameFlowPhase == types.GameFlowInProgress && s.GameStartTime == matchStart/1000 &&
			s.QueueID == 1100 && s.TFTHealth == 72 && s.TFTPlacement == 3 && s.TFTCompanionName == "Ossia" &&
			s.TFTRank.String() == "Silver III"
	})
	if !f.source.DiscordLinked() {
		t.Error("the Discord link was not read")
	}
}

func TestSource_IgnoresTheLastMatchsStats(t *testing.T) {
	f := connect(t, "Gameplay", started())
	f.matches.set(Match{GameID: 1, WrittenAt: time.UnixMilli(matchStart - 60_000), Health: -12, Placement: 5})
	time.Sleep(50 * time.Millisecond)
	if got := f.state.Get().TFTPlacement; got != 0 {
		t.Errorf("placement = %d from a file written before this match", got)
	}
}

func TestSource_ForgetsStatsWhenTheMatchEnds(t *testing.T) {
	f := connect(t, "Gameplay", started())
	last := Match{GameID: 1, WrittenAt: time.UnixMilli(matchStart + 60_000), Health: -12, Placement: 5}
	f.matches.set(last)
	f.waitFor("stats", func(s *state.State) bool { return s.TFTPlacement == 5 })

	f.transport.set(sessionsPath, sessionsJSON("Idle"))
	f.waitFor("no stats after the match", func(s *state.State) bool { return s.TFTPlacement == 0 && s.TFTHealth == 0 })

	// The file outlives its match and presence can lag behind the session.
	f.transport.set(sessionsPath, sessionsJSON("Gameplay"))
	f.waitFor("next match", phaseIs(types.GameFlowInProgress))
	time.Sleep(50 * time.Millisecond)
	if got := f.state.Get().TFTPlacement; got != 0 {
		t.Errorf("placement = %d carried into the next match", got)
	}
}

func TestSource_StartedInALobbyUsesPresence(t *testing.T) {
	f := connect(t, "Idle", notInGame)
	f.waitFor("lobby", func(s *state.State) bool {
		return s.GameFlowPhase == types.GameFlowLobby && s.Players == 2 && s.MaxPlayers == 3
	})
}

// Nothing but the last match's file names a tactician before a party update.
func TestSource_StartsWithTheLastMatchsTactician(t *testing.T) {
	f := connect(t, "Idle", notInGame, Match{GameID: 1, Placement: 5, TacticianID: abyssia})
	f.waitFor("last match's tactician, without its stats", func(s *state.State) bool {
		return s.TFTCompanionName == "Darkin Abyssia" && s.TFTPlacement == 0
	})
	f.party(partyJSON(1100, 0, ossia))
	f.waitFor("the party's tactician", func(s *state.State) bool { return s.TFTCompanionName == "Ossia" })
}

func TestSource_ConnectFailsBeforeLogin(t *testing.T) {
	transport := &fakeTransport{handlers: map[string]riotclient.Handler{}, bodies: map[string]string{chatSessionPath: `{"puuid":""}`}}
	s := NewSource(transport, fakeLookup{}, &fakeMatches{}, state.NewManager(zerolog.Nop()), zerolog.Nop())
	if err := s.Connect(); err == nil {
		t.Fatal("Connect succeeded without a signed-in player")
	}
	if transport.IsConnected() {
		t.Error("a failed Connect left the transport open")
	}
}

func TestDecodeParty_AcceptsAnObjectPayloadAndNoParty(t *testing.T) {
	p, err := decodeParty([]byte(`{"payload":{"player":{"puuid":"self-puuid","currentParty":null}}}`))
	if err != nil || p != (party{}) {
		t.Errorf("decodeParty = %+v, %v; want an empty party", p, err)
	}
}

func TestDecodeRank(t *testing.T) {
	tests := map[string]string{
		`{"accountRank":"GOLD,II,RANKED_TFT"}`:           "Gold II",
		`{"accountRank":"MASTER,I,RANKED_TFT"}`:          "Master",
		`{"accountRank":"UNRANKED,,"}`:                   "Unranked",
		`{"accountRank":"GOLD,II,RANKED_TFT_DOUBLE_UP"}`: "Unranked",
		`{}`: "Unranked",
	}
	for private, want := range tests {
		rank := decodeRank(base64.StdEncoding.EncodeToString([]byte(private)))
		if got := rank.String(); got != want {
			t.Errorf("%s = %q, want %q", private, got, want)
		}
	}
}

func TestMatchFile(t *testing.T) {
	f := &MatchFile{path: filepath.Join(t.TempDir(), "TFTEoGStats.json")}
	if _, ok, err := f.Read(self); ok || err != nil {
		t.Errorf("missing file = %v, %v; want nothing and no error", ok, err)
	}

	body := `{"gameId":42,"queueId":1100,"statsBlock":{"gameLengthSeconds":2331,"players":[
		{"PUUID":"other","ffaStanding":1,"health":34,"companionContentId":"x"},
		{"PUUID":"self-puuid","ffaStanding":5,"health":-12,"companionContentId":"` + abyssia + `"}]}}`
	if err := os.WriteFile(f.path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	m, ok, err := f.Read(self)
	if err != nil || !ok {
		t.Fatalf("Read = %v, %v", ok, err)
	}
	if m.GameID != 42 || m.Placement != 5 || m.Health != -12 || m.TacticianID != abyssia || m.WrittenAt.IsZero() {
		t.Errorf("Read = %+v", m)
	}

	if err := os.WriteFile(f.path, []byte(body[:80]), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Read(self); err == nil {
		t.Error("a half-written file was accepted")
	}
}

// fakeDoer serves the tactician list, and art only at the paths in art.
type fakeDoer struct {
	lists, heads int
	art          string
	headErr      error
}

func (d *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodHead {
		d.heads++
		if d.headErr != nil {
			return nil, d.headErr
		}
		status := http.StatusNotFound
		if d.art != "" && strings.HasSuffix(req.URL.Path, d.art) {
			status = http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: http.NoBody}, nil
	}
	d.lists++
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`[
		{"contentId":"` + ossia + `","name":"Ossia","loadoutsIcon":"/lol-game-data/assets/ASSETS/Loadouts/Companions/Tooltip_AkaliDragon_Ossia_Tier1.png"}]`))}, nil
}

func TestCatalogue(t *testing.T) {
	doer := &fakeDoer{}
	c := NewCatalogue(doer)
	if got, err := c.Lookup(t.Context(), ossia); err != nil || got.Name != "Ossia" {
		t.Errorf("Lookup = %+v, %v", got, err)
	}
	for range 3 {
		if _, err := c.Lookup(t.Context(), "newer-than-the-list"); err == nil {
			t.Error("an unknown tactician resolved")
		}
	}
	if doer.lists != 1 {
		t.Errorf("downloaded the list %d times, want 1", doer.lists)
	}
}

func TestCatalogue_PrefersSquareArt(t *testing.T) {
	const (
		wide   = "/default/assets/loadouts/companions/tooltip_akalidragon_ossia_tier1.png"
		square = "/default/assets/loot/companions/akalidragon/loot_akalidragon_ossia_tier1.png"
		second = "/latest/game/assets/loot/companions/akalidragon/loot_akalidragon_ossia_tier1.png"
	)
	for _, tc := range []struct {
		name, art, want string
		heads           int
	}{
		{"usual folder", square, square, 1},
		{"second folder", second, second, 2},
		{"no square art", "", wide, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doer := &fakeDoer{art: tc.art}
			c := NewCatalogue(doer)
			for range 2 {
				got, err := c.Lookup(t.Context(), ossia)
				if err != nil || !strings.HasSuffix(got.IconURL, tc.want) {
					t.Errorf("Lookup = %+v, %v, want art %s", got, err, tc.want)
				}
			}
			if doer.heads != tc.heads {
				t.Errorf("checked for art %d times, want %d", doer.heads, tc.heads)
			}
		})
	}

	t.Run("failed check is retried", func(t *testing.T) {
		doer := &fakeDoer{art: square, headErr: errors.New("offline")}
		c := NewCatalogue(doer)
		if got, err := c.Lookup(t.Context(), ossia); err != nil || !strings.HasSuffix(got.IconURL, wide) {
			t.Errorf("offline Lookup = %+v, %v", got, err)
		}
		doer.headErr = nil
		if got, _ := c.Lookup(t.Context(), ossia); !strings.HasSuffix(got.IconURL, square) {
			t.Errorf("Lookup after recovery = %+v", got)
		}
	})
}

func TestMatchFile_SoloModeHasNoPlacement(t *testing.T) {
	const self = "00000000-0000-0000-0000-000000000001"
	f := &MatchFile{path: filepath.Join(t.TempDir(), "stats.json")}
	body := `{"gameId":7,"queueId":1220,"statsBlock":{"players":[
		{"PUUID":"` + self + `","ffaStanding":1,"health":-99,"companionContentId":"` + ossia + `"}]}}`
	if err := os.WriteFile(f.path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	m, ok, err := f.Read(self)
	if err != nil || !ok {
		t.Fatalf("Read = %+v, %v, %v", m, ok, err)
	}
	if m.Placement != 0 || m.Health != 0 || m.TacticianID != ossia {
		t.Errorf("Read = %+v, want only the tactician", m)
	}
}

func TestSnapshot_NamesTheQueueFromItsID(t *testing.T) {
	for id, want := range map[int]string{
		1220: "Tocker's Trials",
		1100: "Teamfight Tactics (Ranked)",
		9999: defaultQueueName,
	} {
		st := &state.State{}
		s := snapshot{gameplay: true, presence: presence{QueueID: id}}
		s.apply(st)
		if st.QueueName != want {
			t.Errorf("queue %d = %q, want %q", id, st.QueueName, want)
		}
	}
}

func TestMatchFile_NoPlacementBeforeTheFirstRound(t *testing.T) {
	f := &MatchFile{path: filepath.Join(t.TempDir(), "stats.json")}
	body := `{"gameId":8,"queueId":1100,"statsBlock":{"players":[
		{"PUUID":"other","ffaStanding":-1,"health":0},
		{"PUUID":"` + self + `","ffaStanding":-1,"health":0,"companionContentId":"` + ossia + `"}]}}`
	if err := os.WriteFile(f.path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	m, ok, err := f.Read(self)
	if err != nil || !ok || m.Placement != 0 || m.Health != 0 || m.TacticianID != ossia {
		t.Errorf("Read = %+v, %v, %v, want only the tactician", m, ok, err)
	}
}
