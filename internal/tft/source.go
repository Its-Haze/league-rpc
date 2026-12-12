package tft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"github.com/its-haze/league-rpc/internal/riotclient"
	"github.com/its-haze/league-rpc/internal/state"
)

const (
	chatSessionPath = "/chat/v1/session"
	presencesPath   = "/chat/v4/presences"
	sessionsPath    = "/product-session/v1/external-sessions"
	discordLinkPath = "/platform-ui/v1/discord-link"

	presenceEvent    = "OnJsonApiEvent_chat_v4_presences"
	sessionsEvent    = "OnJsonApiEvent_product-session_v1_external-sessions"
	messageEvent     = "OnJsonApiEvent_riot-messaging-service_v1_message"
	discordLinkEvent = "OnJsonApiEvent_platform-ui_v1_discord-link"

	partyURISuffix = "/parties/v1/notifications/tft"

	// The presence list carries every friend, so the cap is generous.
	maxBodySize = 8 << 20

	requestTimeout = 5 * time.Second

	// defaultRefresh backs up the session events and paces tactician retries.
	defaultRefresh = 10 * time.Second

	// defaultMatchRefresh is well under a round, the rate the file changes at.
	defaultMatchRefresh = 5 * time.Second
)

// Transport is the part of riotclient.Client a Source uses.
type Transport interface {
	Connect() error
	Disconnect() error
	IsConnected() bool
	Get(ctx context.Context, path string) (*http.Response, error)
	Subscribe(eventName string, handler riotclient.Handler) error
}

// TacticianLookup resolves a tactician id. *Catalogue satisfies this.
type TacticianLookup interface {
	Lookup(ctx context.Context, id string) (Tactician, error)
}

// MatchReader reads the running match's stats. *MatchFile satisfies this.
type MatchReader interface {
	Read(puuid string) (Match, bool, error)
}

// Source keeps a state.Manager in step with the TFT client. It satisfies the
// daemon's Connector interface.
type Source struct {
	transport Transport
	lookup    TacticianLookup
	matches   MatchReader
	state     *state.Manager
	logger    zerolog.Logger
	refresh   time.Duration

	matchRefresh time.Duration

	discordLinked atomic.Bool

	sessionsWake  chan struct{}
	tacticianWake chan struct{}

	mu           sync.Mutex
	puuid        string
	sawPresence  bool
	snap         snapshot
	cancel       context.CancelFunc
	subscribeErr error
}

// NewSource builds a Source that writes into stateMgr. The subscriptions are
// registered here and replayed by the transport on every connect.
func NewSource(transport Transport, lookup TacticianLookup, matches MatchReader, stateMgr *state.Manager, logger zerolog.Logger) *Source {
	s := &Source{
		transport:     transport,
		lookup:        lookup,
		matches:       matches,
		state:         stateMgr,
		logger:        logger,
		refresh:       defaultRefresh,
		matchRefresh:  defaultMatchRefresh,
		sessionsWake:  make(chan struct{}, 1),
		tacticianWake: make(chan struct{}, 1),
	}
	s.subscribeErr = errors.Join(
		transport.Subscribe(presenceEvent, s.onPresence),
		transport.Subscribe(messageEvent, s.onMessage),
		transport.Subscribe(sessionsEvent, func(riotclient.Event) { wake(s.sessionsWake) }),
		transport.Subscribe(discordLinkEvent, func(e riotclient.Event) { s.setDiscordLinked(e.Data) }),
	)
	return s
}

// Connect opens the Riot Client connection and reads what is already true. A
// failure on any required read leaves nothing connected.
func (s *Source) Connect() error {
	if s.subscribeErr != nil {
		return s.subscribeErr
	}
	s.reset()
	if err := s.transport.Connect(); err != nil {
		return err
	}
	if err := s.readInitial(); err != nil {
		_ = s.transport.Disconnect()
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	go loop(ctx, s.refresh, s.sessionsWake, s.refreshGameplay)
	go loop(ctx, s.refresh, s.tacticianWake, s.resolveTactician)
	go loop(ctx, s.matchRefresh, nil, s.refreshMatch)
	wake(s.tacticianWake)

	s.logger.Info().Msg("Reading Teamfight Tactics from the Riot Client")
	return nil
}

// Disconnect stops reading. The state keeps its last values, so a dropped
// connection doesn't flash an idle presence; Connect starts over.
func (s *Source) Disconnect() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()

	err := s.transport.Disconnect()
	s.discordLinked.Store(false)
	return err
}

// IsConnected reports the Riot Client connection.
func (s *Source) IsConnected() bool { return s.transport.IsConnected() }

// DiscordLinked reports whether the Riot account is linked to Discord. Riot
// then publishes its own presence, which competes with ours.
func (s *Source) DiscordLinked() bool { return s.discordLinked.Load() }

// reset drops everything but the tactician, which outlives a session and
// can't be fetched again until the next party message.
func (s *Source) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.puuid = ""
	s.sawPresence = false
	s.snap = snapshot{tacticianID: s.snap.tacticianID, tactician: s.snap.tactician}
	s.state.UpdateField(s.snap.apply)
}

func (s *Source) readInitial() error {
	body, err := s.get(chatSessionPath)
	if err != nil {
		return err
	}
	var session struct {
		PUUID string `json:"puuid"`
	}
	if err := json.Unmarshal(body, &session); err != nil {
		return fmt.Errorf("tft: decoding the chat session: %w", err)
	}
	if session.PUUID == "" {
		return errors.New("tft: the chat session has no puuid yet")
	}
	s.mu.Lock()
	s.puuid = session.PUUID
	s.mu.Unlock()

	if body, err = s.get(sessionsPath); err != nil {
		return err
	}
	gameplay, err := decodeGameplay(body)
	if err != nil {
		return err
	}

	// The client's own start time isn't readable: Vanguard guards the process.
	s.state.UpdateApplicationStartTime(time.Now().Unix())
	s.change(func(snap *snapshot) { snap.setGameplay(gameplay) })

	if body, err = s.get(presencesPath); err != nil {
		s.logger.Warn().Err(err).Msg("Could not read the current TFT presence")
	} else {
		s.applyPresence(body, true)
	}

	// Party updates can't be fetched, only waited for. Until one arrives the
	// last match's tactician is the best guess.
	if m, ok, err := s.matches.Read(session.PUUID); err == nil && ok {
		s.change(func(snap *snapshot) {
			if snap.tacticianID == "" {
				snap.setTactician(m.TacticianID)
			}
		})
	}

	if body, err = s.get(discordLinkPath); err != nil {
		s.logger.Debug().Err(err).Msg("Could not read the Discord link state")
	} else {
		s.setDiscordLinked(body)
	}
	return nil
}

func (s *Source) onPresence(event riotclient.Event) { s.applyPresence(event.Data, false) }

// applyPresence stores the player's own presence. A snapshot never overwrites
// an event, which is always newer.
func (s *Source) applyPresence(payload []byte, isSnapshot bool) {
	s.mu.Lock()
	puuid := s.puuid
	s.mu.Unlock()

	p, ok, err := decodePresence(payload, puuid)
	if err != nil {
		s.logger.Warn().Err(err).Msg("Could not read a TFT presence")
		return
	}
	if !ok {
		return
	}
	s.change(func(snap *snapshot) {
		if isSnapshot && s.sawPresence {
			return
		}
		s.sawPresence = s.sawPresence || !isSnapshot
		snap.presence = p
	})
}

func (s *Source) onMessage(event riotclient.Event) {
	if event.EventType == "Delete" || !strings.HasSuffix(event.URI, partyURISuffix) {
		return
	}
	p, err := decodeParty(event.Data)
	if err != nil {
		s.logger.Warn().Err(err).Msg("Could not read a TFT party update")
		return
	}
	s.change(func(snap *snapshot) {
		snap.setParty(&p)
	})
	wake(s.tacticianWake)
}

func (s *Source) refreshGameplay(context.Context) {
	body, err := s.get(sessionsPath)
	if err != nil {
		s.logger.Debug().Err(err).Msg("Could not refresh the TFT session")
		return
	}
	gameplay, err := decodeGameplay(body)
	if err != nil {
		s.logger.Warn().Err(err).Msg("Could not read the TFT session")
		return
	}
	s.change(func(snap *snapshot) { snap.setGameplay(gameplay) })
}

func (s *Source) refreshMatch(context.Context) {
	s.mu.Lock()
	gameplay, puuid := s.snap.gameplay, s.puuid
	s.mu.Unlock()
	if !gameplay {
		return
	}

	m, ok, err := s.matches.Read(puuid)
	if err != nil {
		// Usually the client is halfway through writing it.
		s.logger.Debug().Err(err).Msg("Could not read the TFT match stats")
		return
	}
	if !ok {
		return
	}
	s.change(func(snap *snapshot) { snap.setMatch(m) })
	wake(s.tacticianWake)
}

func (s *Source) resolveTactician(ctx context.Context) {
	s.mu.Lock()
	id, done := s.snap.tacticianID, s.snap.tactician.Name != ""
	s.mu.Unlock()
	if id == "" || done {
		return
	}

	t, err := s.lookup.Lookup(ctx, id)
	if err != nil {
		s.logger.Debug().Err(err).Msg("Could not resolve the tactician")
		return
	}
	s.logger.Info().Str("tactician", t.Name).Msg("TFT tactician updated")
	s.change(func(snap *snapshot) {
		// The player may have swapped tacticians during the download.
		if snap.tacticianID == id {
			snap.tactician = t
		}
	})
}

// change edits the snapshot and publishes the result. Holding the lock across
// both keeps publishes in the order the changes happened.
func (s *Source) change(edit func(*snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	before := s.state.Get().GameFlowPhase
	edit(&s.snap)
	s.state.UpdateField(s.snap.apply)
	if after := s.snap.phase(); after != before {
		s.logger.Info().Str("phase", string(after)).Msg("TFT phase changed")
	}
}

func (s *Source) setDiscordLinked(data []byte) {
	var link struct {
		Linked bool `json:"linked"`
	}
	if err := json.Unmarshal(data, &link); err != nil {
		return
	}
	s.discordLinked.Store(link.Linked)
}

// loop runs step on every wake and every tick until ctx is canceled.
func loop(ctx context.Context, interval time.Duration, wakeup <-chan struct{}, step func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wakeup:
		case <-ticker.C:
		}
		step(ctx)
	}
}

func (s *Source) get(path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	resp, err := s.transport.Get(ctx, path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tft: %s answered %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("tft: reading %s: %w", path, err)
	}
	return body, nil
}

// wake signals ch without blocking; one pending signal is enough.
func wake(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
