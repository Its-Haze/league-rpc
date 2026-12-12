package tft

import (
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
)

// defaultQueueName covers queues newer than this build.
const defaultQueueName = "Teamfight Tactics"

// queueNames are the names the League client used for these queues. The Riot
// Client sends only the id.
var queueNames = map[int]string{
	1090: "Teamfight Tactics (Normal)",
	1100: "Teamfight Tactics (Ranked)",
	1110: "Teamfight Tactics (Tutorial)",
	1120: "Teamfight Tactics (Normal Hyper Roll)",
	1130: "Teamfight Tactics (Hyper Roll)",
	1140: "Teamfight Tactics (Normal Double Up)",
	1141: "Teamfight Tactics (Double Up 1v7 Bots)",
	1150: "Teamfight Tactics (Double Up)",
	1160: "Teamfight Tactics (Double Up)",
	1170: "Teamfight Tactics (Fortune's Favor)",
	1180: "Teamfight Tactics (Soul Brawl)",
	1190: "Teamfight Tactics (Choncc's Classic Treasure)",
	1210: "Teamfight Tactics (Choncc's Classic Treasure)",
	1220: "Tocker's Trials",
	2200: "Teamfight Tactics (Normal)",
	3000: "TFT Standard Custom",
	3010: "TFT Hyper Roll Custom",
	3020: "TFT Double Up Custom",
	6000: "Teamfight Tactics (Set 3.5 Revival: Galaxies)",
}

func queueName(id int) string {
	if name, ok := queueNames[id]; ok {
		return name
	}
	return defaultQueueName
}

// snapshot is everything known about the TFT client. The three sources arrive
// separately and in any order; apply merges them into one State.
type snapshot struct {
	gameplay bool
	presence presence
	party    *party // nil until the first message: past ones can't be fetched

	// playedMillis is the ActivityMillis of the latest match, so the still
	// locked party on the post-game screen is not read as a new queue.
	playedMillis int64

	// match is the current match's stats, zero until its first round ends.
	match Match

	// finishedGameID is the last match that ended. Its stats file stays on disk
	// and must not be read as the next match's.
	finishedGameID int64

	tacticianID string
	tactician   Tactician
}

func (s *snapshot) setGameplay(gameplay bool) {
	if s.gameplay && !gameplay && s.match.GameID != 0 {
		s.finishedGameID = s.match.GameID
	}
	if !gameplay {
		s.match = Match{}
	}
	s.gameplay = gameplay
	s.markPlayed()
}

// setMatch stores m when it belongs to the match being played now.
func (s *snapshot) setMatch(m Match) {
	start := s.presence.StartMillis
	if !s.gameplay || start == 0 || m.GameID == s.finishedGameID || m.WrittenAt.UnixMilli() < start {
		return
	}
	s.match = m
	s.setTactician(m.TacticianID)
}

func (s *snapshot) setParty(p *party) {
	s.party = p
	s.markPlayed()
	s.setTactician(p.TacticianID)
}

// setTactician records a newly equipped tactician. Riot sends one message with
// none when a party is joined, so an empty id means "not yet", never "none".
func (s *snapshot) setTactician(id string) {
	if id != "" && id != s.tacticianID {
		s.tacticianID = id
		s.tactician = Tactician{}
	}
}

func (s *snapshot) markPlayed() {
	if s.gameplay && s.party != nil {
		s.playedMillis = s.party.ActivityMillis
	}
}

// phase maps the sources onto the League client's phases, so both clients
// share one set of presence builders.
func (s *snapshot) phase() types.GameFlowPhase {
	switch {
	case s.gameplay:
		return types.GameFlowInProgress
	case s.party == nil:
		// Started mid-session. Presence can only prove a lobby.
		if s.presence.QueueID != 0 && s.presence.PartySize > 0 && s.presence.StartMillis == 0 {
			return types.GameFlowLobby
		}
		return types.GameFlowNone
	case s.party.ActivityMillis != 0 && s.party.ActivityMillis != s.playedMillis:
		return types.GameFlowMatchmaking
	case s.party.ActivityMillis != 0, s.party.QueueID == 0:
		return types.GameFlowNone
	default:
		return types.GameFlowLobby
	}
}

// apply writes the merged view into st.
func (s *snapshot) apply(st *state.State) {
	phase := s.phase()

	st.GameFlowPhase = phase
	st.TFTClient = true
	st.GameMode = types.GameModeTFT
	st.MapID = types.MapTFT
	if s.presence.MapID != 0 {
		st.MapID = types.MapID(s.presence.MapID)
	}

	queueID := s.presence.QueueID
	st.Players, st.MaxPlayers = s.presence.PartySize, s.presence.PartyMax
	if s.party != nil {
		st.Players, st.MaxPlayers = s.party.Size, s.party.MaxSize
		if s.party.QueueID != 0 {
			queueID = s.party.QueueID
		}
	}
	st.QueueID = types.QueueID(queueID)
	st.QueueName = queueName(queueID)

	st.GameStartTime, st.QueueStartTime = 0, 0
	switch phase {
	case types.GameFlowInProgress:
		st.GameStartTime = s.presence.StartMillis / 1000
	case types.GameFlowMatchmaking:
		st.QueueStartTime = s.party.ActivityMillis / 1000
	}

	switch s.presence.ChatState {
	case "away":
		st.Availability = types.AvailabilityAway
	case "dnd":
		st.Availability = types.AvailabilityDND
	default:
		st.Availability = types.AvailabilityOnline
	}

	st.TFTRank = s.presence.Rank
	st.TFTHealth = s.match.Health
	st.TFTPlacement = s.match.Placement
	st.TFTCompanionName = s.tactician.Name
	st.TFTCompanionIcon = s.tactician.IconURL
}
