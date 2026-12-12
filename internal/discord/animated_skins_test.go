package discord

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"
)

const riotSkinsURL = communityDragonBaseURL + "/plugins/rcp-be-lol-game-data/global/default/v1/skins.json"

// Matches the animation a skin plays, e.g. Viego_Skin43_centered.webm.
var animatedSplash = regexp.MustCompile(`AnimatedSplash/(\w+?)_Skin0*(\d+)_centered\.`)

// TestAnimatedSkins_CoverRiots needs the network and fails when Riot adds a
// skin, so it only runs when asked for. The release skill runs it.
func TestAnimatedSkins_CoverRiots(t *testing.T) {
	if os.Getenv("CHECK_ANIMATED_SKINS") == "" {
		t.Skip("set CHECK_ANIMATED_SKINS=1 to compare against Riot's skins")
	}

	resp, err := http.Get(riotSkinsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var skins json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&skins); err != nil {
		t.Fatalf("reading %s (%s): %v", riotSkinsURL, resp.Status, err)
	}

	found := map[string]bool{}
	for _, m := range animatedSplash.FindAllSubmatch(skins, -1) {
		found[fmt.Sprintf("%s_%s", m[1], m[2])] = true
	}
	if len(found) == 0 {
		t.Fatal("found no animated skins, so Riot's data has changed shape")
	}
	for key := range found {
		if _, ok := animatedSkins[key]; !ok {
			t.Errorf("%s is animated in League but has no GIF here", key)
		}
	}

	for key, filename := range animatedSkins {
		url := fmt.Sprintf("%s/animated_skins/%s?raw=true", githubAssetsBaseURL, filename)
		gif, err := http.Head(url)
		if err != nil {
			t.Errorf("%s: %v", key, err)
			continue
		}
		gif.Body.Close()
		if gif.StatusCode != http.StatusOK {
			t.Errorf("%s: %s returned %s", key, url, gif.Status)
		}
	}
}
