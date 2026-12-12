// Package tft reads the standalone Teamfight Tactics client. That client has
// no local API, so everything comes from what the Riot Client relays about it.
package tft

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/its-haze/league-rpc/pkg/types"
)

const (
	productID = "teamfighttactics"

	// phaseGameplay is the product session phase held from match start until
	// the player leaves the match.
	phaseGameplay = "Gameplay"

	// rankedQueueType tags accountRank as the standard ranked ladder.
	rankedQueueType = "RANKED_TFT"

	queueKeyPrefix = "game_display_name_queueId_"
	mapKeyPrefix   = "game_map_displayname_"
)

// presence is the player's own chat presence for TFT.
type presence struct {
	QueueID     int
	MapID       int
	StartMillis int64
	PartySize   int
	PartyMax    int
	ChatState   string
	Rank        types.RankedStats
}

// decodePresence finds puuid's TFT entry in a /chat/v4/presences payload. ok
// is false when there is none, which is routine: friends arrive here too.
func decodePresence(payload []byte, puuid string) (p presence, ok bool, err error) {
	if len(payload) == 0 || puuid == "" {
		return presence{}, false, nil
	}

	var list struct {
		Presences []struct {
			PUUID      string `json:"puuid"`
			Product    string `json:"product"`
			State      string `json:"state"`
			PackedData string `json:"packedData"`
			Private    string `json:"private"`
		} `json:"presences"`
	}
	if err := json.Unmarshal(payload, &list); err != nil {
		return presence{}, false, fmt.Errorf("tft: decoding presences: %w", err)
	}

	for _, entry := range list.Presences {
		if entry.PUUID != puuid || entry.Product != productID {
			continue
		}
		p := presence{ChatState: entry.State}
		if err := decodePacked(entry.PackedData, &p); err != nil {
			return presence{}, false, err
		}
		p.Rank = decodeRank(entry.Private)
		return p, true, nil
	}
	return presence{}, false, nil
}

// decodePacked fills p from the base64 packedData blob, which is empty for a
// moment after login.
func decodePacked(blob string, p *presence) error {
	if blob == "" {
		return nil
	}
	raw, err := decodeBase64(blob)
	if err != nil {
		return fmt.Errorf("tft: decoding packedData: %w", err)
	}

	var packed struct {
		Activity struct {
			Mode     string `json:"mode"`
			Location string `json:"location"`
			Progress struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"progress"`
		} `json:"activity"`
		Party struct {
			CurrentSize int `json:"currentSize"`
			MaxSize     int `json:"maxSize"`
		} `json:"party"`
	}
	if err := json.Unmarshal(raw, &packed); err != nil {
		return fmt.Errorf("tft: parsing packedData: %w", err)
	}

	p.QueueID = trailingID(packed.Activity.Mode, queueKeyPrefix)
	p.MapID = trailingID(packed.Activity.Location, mapKeyPrefix)
	p.PartySize = packed.Party.CurrentSize
	p.PartyMax = packed.Party.MaxSize
	if packed.Activity.Progress.Type == "START_TIME" {
		p.StartMillis, _ = strconv.ParseInt(packed.Activity.Progress.Value, 10, 64)
	}
	return nil
}

// decodeRank reads "TIER,DIVISION,QUEUE" from the private blob. It carries no
// LP, and anything but the standard ranked ladder reads as unranked.
func decodeRank(blob string) types.RankedStats {
	raw, err := decodeBase64(blob)
	if err != nil {
		return types.RankedStats{}
	}
	var private struct {
		AccountRank string `json:"accountRank"`
	}
	if err := json.Unmarshal(raw, &private); err != nil {
		return types.RankedStats{}
	}

	parts := strings.Split(private.AccountRank, ",")
	if len(parts) != 3 || parts[2] != rankedQueueType || parts[0] == "UNRANKED" {
		return types.RankedStats{}
	}

	rank := types.RankedStats{
		Tier:          types.Tier(parts[0]),
		Division:      types.Division(parts[1]),
		PointsUnknown: true,
	}
	switch rank.Tier {
	case types.TierMaster, types.TierGrandmaster, types.TierChallenger:
		rank.Division = types.DivisionNA
	}
	return rank
}

// party is the player's current TFT party, the only live source that tells a
// lobby from a queue and names the equipped tactician.
type party struct {
	QueueID int
	Size    int
	MaxSize int

	// ActivityMillis is when the queue started. It stays set through the match
	// and the post-game screen, until the party unlocks.
	ActivityMillis int64

	TacticianID string
}

// decodeParty reads a parties/v1/notifications/tft message. No party at
// all reads as an empty one.
func decodeParty(data []byte) (party, error) {
	var message struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return party{}, fmt.Errorf("tft: decoding a party message: %w", err)
	}

	// Riot sends the payload as JSON inside a string.
	body := []byte(message.Payload)
	var quoted string
	if json.Unmarshal(body, &quoted) == nil {
		body = []byte(quoted)
	}

	var payload struct {
		Player struct {
			PUUID        string `json:"puuid"`
			CurrentParty *struct {
				Players []struct {
					PUUID    string `json:"puuid"`
					Role     string `json:"role"`
					Metadata struct {
						MemberData map[string]any `json:"memberData"`
					} `json:"metadata"`
				} `json:"players"`
				GameMode *struct {
					QueueID int `json:"queueId"`
				} `json:"gameMode"`
				MaxPartySize   int   `json:"maxPartySize"`
				ActivityLocked bool  `json:"activityLocked"`
				ActivityMillis int64 `json:"activityStartedUtcMillis"`
			} `json:"currentParty"`
		} `json:"player"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return party{}, fmt.Errorf("tft: parsing a party message: %w", err)
	}

	current := payload.Player.CurrentParty
	if current == nil {
		return party{}, nil
	}

	p := party{MaxSize: current.MaxPartySize}
	if current.GameMode != nil {
		p.QueueID = current.GameMode.QueueID
	}
	if current.ActivityLocked {
		p.ActivityMillis = current.ActivityMillis
	}
	for _, member := range current.Players {
		// Invited and declined players are listed too.
		if member.Role == "LEADER" || member.Role == "MEMBER" {
			p.Size++
		}
		if member.PUUID == payload.Player.PUUID {
			p.TacticianID, _ = member.Metadata.MemberData["TFT.Tactician"].(string)
		}
	}
	return p, nil
}

// decodeGameplay reports whether any TFT session in an external-sessions
// payload is in a match.
func decodeGameplay(payload []byte) (bool, error) {
	var sessions map[string]struct {
		ProductID string `json:"productId"`
		Phase     string `json:"phase"`
	}
	if err := json.Unmarshal(payload, &sessions); err != nil {
		return false, fmt.Errorf("tft: decoding product sessions: %w", err)
	}
	for _, s := range sessions {
		if s.ProductID == productID && s.Phase == phaseGameplay {
			return true, nil
		}
	}
	return false, nil
}

// decodeBase64 accepts padded and unpadded input.
func decodeBase64(s string) ([]byte, error) {
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

// trailingID parses the number after prefix, or 0 when there is none.
func trailingID(key, prefix string) int {
	rest, ok := strings.CutPrefix(key, prefix)
	if !ok {
		return 0
	}
	id, _ := strconv.Atoi(rest)
	return id
}
