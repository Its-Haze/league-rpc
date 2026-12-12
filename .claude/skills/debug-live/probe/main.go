// Command probe runs league-rpc's own detection and resolution code against the live client.
// Run from league-rpc/: go run ./.claude/skills/debug-live/probe/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	lcu "github.com/its-haze/lcu-gopher"
	"github.com/its-haze/league-rpc/internal/championdata"
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/livegame"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fmt.Println("== lcu-gopher detection")
	client := probeLCU()

	fmt.Println("\n== live client (2999) via internal/livegame")
	lg := livegame.NewClient(livegame.NewProductionHTTPDoer())
	active, err := lg.ActivePlayer(ctx)
	if err != nil {
		fmt.Printf("FAIL activeplayer: %v (normal outside InProgress/Watching)\n", err)
		finish(client)
		return
	}
	fmt.Printf("OK   activeplayer riotId=%q level=%d\n", active.RiotID, active.Level)

	all, err := lg.AllGameData(ctx)
	if err != nil {
		fmt.Printf("FAIL allgamedata: %v\n", err)
		finish(client)
		return
	}
	fmt.Printf("OK   gameMode=%s map=%d gameTime=%.0fs players=%d\n",
		all.GameData.GameMode, all.GameData.MapNumber, all.GameData.GameTime, len(all.AllPlayers))

	me, ok := livegame.FindPlayer(all.AllPlayers, active.RiotID)
	if !ok {
		fmt.Println("FAIL FindPlayer: activeplayer riotId not in allPlayers (riotId format change?)")
		finish(client)
		return
	}
	fmt.Printf("OK   rawChampionName=%q rawSkinName=%q skinID=%d\n", me.RawChampionName, me.RawSkinName, me.SkinID)

	fmt.Println("\n== resolution via internal/championdata (fresh resolver, current DDragon)")
	res, err := championdata.NewResolver(championdata.NewProductionHTTPDoer()).
		Resolve(ctx, me.RawChampionName, me.RawSkinName, me.SkinID)
	if err != nil {
		fmt.Printf("FAIL Resolve: %v (app falls back to the champ select presence)\n", err)
		finish(client)
		return
	}
	fmt.Printf("OK   id=%s name=%q baseSkinID=%d skin=%q chroma=%q\n", res.ID, res.Name, res.BaseSkinID, res.SkinName, res.ChromaName)
	fmt.Printf("     display: %q\n", discord.FormatSkinName(res.Name, res.SkinName, res.ChromaName))

	url := discord.GetChampionSkinURL(res.ID, res.BaseSkinID)
	fmt.Printf("     image:   %s -> %s\n", url, headStatus(ctx, url))
	finish(client)
}

func probeLCU() *lcu.Client {
	cfg := lcu.DefaultConfig()
	cfg.Timeout = 5 * time.Second
	client, err := lcu.NewClient(cfg)
	if err != nil {
		fmt.Printf("FAIL NewClient: %v\n", err)
		return nil
	}
	if err := client.Connect(); err != nil {
		fmt.Printf("FAIL Connect: %v (process scan and lockfile both failed, or health check rejected)\n", err)
		return nil
	}
	fmt.Println("OK   connected")
	for _, ep := range []string{"/lol-gameflow/v1/gameflow-phase", "/riotclient/region-locale"} {
		fmt.Printf("     GET %s -> %s\n", ep, lcuGet(client, ep, 200))
	}
	return client
}

func lcuGet(c *lcu.Client, ep string, limit int) string {
	resp, err := c.Get(ep)
	if err != nil {
		return "error: " + err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var compact any
	if json.Unmarshal(body, &compact) == nil {
		body, _ = json.Marshal(compact)
	}
	s := string(body)
	if len(s) > limit {
		s = s[:limit] + "..."
	}
	return fmt.Sprintf("%d %s", resp.StatusCode, s)
}

func headStatus(ctx context.Context, url string) string {
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "error: " + err.Error()
	}
	resp.Body.Close()
	return resp.Status
}

func finish(c *lcu.Client) {
	if c != nil {
		_ = c.Disconnect()
	}
	os.Exit(0)
}
