package tft

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Match is one player's line in the stats file the TFT client rewrites as
// each fight starts.
type Match struct {
	GameID      int64
	WrittenAt   time.Time
	Health      int
	Placement   int
	TacticianID string
}

// MatchFile reads that file. Riot doesn't document it, so a missing or changed
// file only costs the health and placement text.
type MatchFile struct {
	path string
}

// NewMatchFile points at the TFT client's stats file for this Windows user.
func NewMatchFile() *MatchFile {
	return &MatchFile{path: filepath.Join(os.Getenv("LOCALAPPDATA"), "TFT", "Saved", "Logs", "TFTEoGStats.json")}
}

// Read returns puuid's line. ok is false when there is no file yet or the
// player isn't in it.
func (f *MatchFile) Read(puuid string) (m Match, ok bool, err error) {
	info, err := os.Stat(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Match{}, false, nil
	}
	if err != nil {
		return Match{}, false, fmt.Errorf("tft: checking the stats file: %w", err)
	}
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return Match{}, false, fmt.Errorf("tft: reading the stats file: %w", err)
	}

	var file struct {
		GameID     int64 `json:"gameId"`
		StatsBlock struct {
			Players []struct {
				PUUID       string `json:"PUUID"`
				Standing    int    `json:"ffaStanding"`
				Health      int    `json:"health"`
				TacticianID string `json:"companionContentId"`
			} `json:"players"`
		} `json:"statsBlock"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return Match{}, false, fmt.Errorf("tft: decoding the stats file: %w", err)
	}
	for _, p := range file.StatsBlock.Players {
		if puuid != "" && p.PUUID == puuid {
			m := Match{GameID: file.GameID, WrittenAt: info.ModTime(), TacticianID: p.TacticianID}
			// Standing is -1 until the first round starts. Solo modes list one
			// player, always first, whose health counts lives.
			if p.Standing > 0 && len(file.StatsBlock.Players) > 1 {
				m.Health, m.Placement = p.Health, p.Standing
			}
			return m, true, nil
		}
	}
	return Match{}, false, nil
}
