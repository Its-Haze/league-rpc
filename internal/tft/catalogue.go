package tft

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/its-haze/league-rpc/internal/discord"
)

const (
	companionsURL = "https://raw.communitydragon.org/latest/plugins/rcp-be-lol-game-data/global/default/v1/companions.json"

	catalogueTimeout = 20 * time.Second
	artTimeout       = 5 * time.Second

	// catalogueRetry limits downloads of the 1 MB list when an id is missing,
	// as a tactician newer than Community Dragon's data would be.
	catalogueRetry = 30 * time.Minute
)

// HTTPDoer is anything that can execute an *http.Request, satisfied by
// *http.Client. Injected so tests never hit the network.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Tactician is the Little Legend or chibi shown as presence art.
type Tactician struct {
	Name    string
	IconURL string

	// squareURLs are sharper art to try before IconURL, nil once settled.
	squareURLs []string
}

// Catalogue resolves the tactician ids found in party messages.
type Catalogue struct {
	doer HTTPDoer
	now  func() time.Time

	mu        sync.Mutex
	byID      map[string]Tactician
	fetchedAt time.Time
}

// NewCatalogue builds a Catalogue that downloads through doer on first use.
func NewCatalogue(doer HTTPDoer) *Catalogue {
	return &Catalogue{doer: doer, now: time.Now}
}

// Lookup returns the tactician for id, downloading the list when the cached
// one doesn't have it.
func (c *Catalogue) Lookup(ctx context.Context, id string) (Tactician, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.byID[id]; ok {
		return c.withSquareArt(ctx, id), nil
	}
	if c.byID == nil || c.now().Sub(c.fetchedAt) >= catalogueRetry {
		byID, err := c.fetch(ctx)
		if err != nil {
			return Tactician{}, err
		}
		c.byID, c.fetchedAt = byID, c.now()
	}
	if _, ok := c.byID[id]; ok {
		return c.withSquareArt(ctx, id), nil
	}
	return Tactician{}, fmt.Errorf("tft: no tactician with id %s", id)
}

// withSquareArt picks the first square picture that exists, else the wide icon.
// A failed request leaves the choice open for the next lookup.
func (c *Catalogue) withSquareArt(ctx context.Context, id string) Tactician {
	t := c.byID[id]
	for _, url := range t.squareURLs {
		found, err := c.exists(ctx, url)
		if err != nil {
			return t
		}
		if found {
			t.IconURL = url
			break
		}
	}
	t.squareURLs = nil
	c.byID[id] = t
	return t
}

func (c *Catalogue) exists(ctx context.Context, url string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, artTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false, fmt.Errorf("tft: building the art request: %w", err)
	}
	resp, err := c.doer.Do(req)
	if err != nil {
		return false, fmt.Errorf("tft: checking tactician art: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("tft: tactician art answered %d", resp.StatusCode)
	}
}

func (c *Catalogue) fetch(ctx context.Context) (map[string]Tactician, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogueTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, companionsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("tft: building the tactician request: %w", err)
	}
	resp, err := c.doer.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tft: downloading tacticians: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tft: tactician list answered %d", resp.StatusCode)
	}

	var entries []struct {
		ContentID    string `json:"contentId"`
		Name         string `json:"name"`
		LoadoutsIcon string `json:"loadoutsIcon"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, fmt.Errorf("tft: decoding tacticians: %w", err)
	}

	byID := make(map[string]Tactician, len(entries))
	for _, e := range entries {
		_, path, ok := strings.Cut(e.LoadoutsIcon, "ASSETS/")
		if !ok {
			continue
		}
		path = strings.ToLower(path)
		byID[e.ContentID] = Tactician{
			Name:       e.Name,
			IconURL:    discord.GetTFTCompanionURL(path),
			squareURLs: discord.GetTFTCompanionSquareURLs(path),
		}
	}
	return byID, nil
}
