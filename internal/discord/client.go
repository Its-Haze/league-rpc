package discord

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/discord/ipc"
	"github.com/rs/zerolog"
)

const (
	opcodeHandshake = 0
	opcodeFrame     = 1
)

var errNotConnected = errors.New("not connected to Discord RPC")

// ipcConn is what Client needs from a Discord IPC transport, letting tests
// substitute a fake for *ipc.Conn.
type ipcConn interface {
	Send(opcode int32, payload []byte) ([]byte, error)
	Close() error
}

// switchTimeout caps how long a presence update waits for another application's
// connection. Discord holds handshakes for many seconds after a burst of them.
const switchTimeout = 2 * time.Second

// Client is a Discord IPC client. It keeps one connection per application it
// has shown; an idle one shows nothing. Only current ever has a presence.
type Client struct {
	logger        zerolog.Logger
	store         *config.Store
	dial          func() (ipcConn, error)
	switchTimeout time.Duration

	mu        sync.Mutex
	connected bool
	conns     map[string]ipcConn // by application ID
	current   string             // application the presence is shown under
	wanted    string             // application last asked for, used on reconnect
}

// NewClient creates a new Discord RPC client
func NewClient(store *config.Store, logger zerolog.Logger) *Client {
	return &Client{
		logger:        logger,
		store:         store,
		dial:          dialIPC,
		switchTimeout: switchTimeout,
	}
}

// dialIPC adapts ipc.Dial's concrete return type to the ipcConn interface.
func dialIPC() (ipcConn, error) {
	return ipc.Dial()
}

// Connect opens the connection for the application last shown, or League's when
// there is none yet. Others open the first time they are needed.
func (c *Client) Connect() error {
	c.mu.Lock()
	appID := c.wanted
	c.mu.Unlock()
	if !c.configured(appID) {
		appID = c.store.Load().DiscordAppID
	}

	conn, err := c.open(appID)
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.conns = map[string]ipcConn{appID: conn}
	c.current = appID
	c.connected = true
	c.mu.Unlock()

	c.logger.Info().Msg("Successfully connected to Discord RPC")
	return nil
}

// open dials Discord's IPC pipe and performs the handshake as appID.
func (c *Client) open(appID string) (ipcConn, error) {
	c.logger.Info().Str("app_id", appID).Msg("Connecting to Discord RPC...")

	conn, err := c.dial()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Discord RPC: %w", err)
	}

	payload, err := json.Marshal(handshake{V: "1", ClientID: appID})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to build Discord handshake: %w", err)
	}
	if _, err := conn.Send(opcodeHandshake, payload); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to send Discord handshake: %w", err)
	}
	return conn, nil
}

// openWithin is open with a deadline. A connection that arrives late is closed.
func (c *Client) openWithin(appID string, limit time.Duration) (ipcConn, error) {
	type result struct {
		conn ipcConn
		err  error
	}
	done := make(chan result)
	gaveUp := make(chan struct{})
	go func() {
		conn, err := c.open(appID)
		select {
		case done <- result{conn, err}:
		case <-gaveUp:
			if err == nil {
				conn.Close()
			}
		}
	}()

	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.conn, r.err
	case <-timer.C:
		close(gaveUp)
		return nil, fmt.Errorf("discord did not answer for application %s within %s", appID, limit)
	}
}

// configured reports whether either game is set to show under appID.
func (c *Client) configured(appID string) bool {
	cfg := c.store.Load()
	return appID != "" && (appID == cfg.DiscordAppID || appID == cfg.TFTAppID())
}

// showAs makes appID the application presence is shown under, clearing the
// previous one only once the new connection is ready.
func (c *Client) showAs(appID string) error {
	c.mu.Lock()
	if !c.connected {
		if appID != "" {
			c.wanted = appID
		}
		c.mu.Unlock()
		return errNotConnected
	}
	if appID == "" || appID == c.current {
		c.mu.Unlock()
		return nil
	}
	c.wanted = appID
	previous := c.conns[c.current]
	next, open := c.conns[appID]
	c.mu.Unlock()

	if !open {
		var err error
		if next, err = c.openWithin(appID, c.switchTimeout); err != nil {
			// The Connection Supervisor reconnects, as wanted, without a deadline.
			c.drop()
			return err
		}
	}

	c.mu.Lock()
	if !c.connected || c.conns[c.current] != previous {
		c.mu.Unlock()
		next.Close()
		return errNotConnected
	}
	c.conns[appID] = next
	c.current = appID
	var unused []ipcConn
	for id, conn := range c.conns {
		if id != appID && !c.configured(id) {
			unused = append(unused, conn)
			delete(c.conns, id)
		}
	}
	c.mu.Unlock()

	// A failure here means that connection is already dead, and so is its presence.
	if payload, err := newActivityFrame(nil); err == nil {
		_, _ = previous.Send(opcodeFrame, payload)
	}
	for _, conn := range unused {
		conn.Close()
	}
	return nil
}

// drop closes every connection and reports whether there was one.
func (c *Client) drop() bool {
	c.mu.Lock()
	conns, wasConnected := c.conns, c.connected
	c.conns = nil
	c.current = ""
	c.connected = false
	c.mu.Unlock()

	for _, conn := range conns {
		conn.Close()
	}
	return wasConnected
}

// Disconnect closes the Discord RPC connections.
func (c *Client) Disconnect() error {
	if c.drop() {
		c.logger.Info().Msg("Disconnected from Discord RPC")
	}
	return nil
}

// UpdatePresence updates the Discord Rich Presence with the provided data.
func (c *Client) UpdatePresence(rpcData *RPCData) error {
	if rpcData == nil {
		return fmt.Errorf("rpc data is nil")
	}

	c.logger.Debug().
		Str("details", rpcData.Details).
		Str("state", rpcData.State).
		Msg("Updating Discord presence")

	if err := c.showAs(rpcData.AppID); err != nil {
		return fmt.Errorf("failed to switch Discord application: %w", err)
	}

	if err := c.setActivity(&activityPayload{
		Details: rpcData.Details,
		State:   rpcData.State,
		Assets: &activityAssets{
			LargeImage: rpcData.LargeImage,
			LargeText:  rpcData.LargeText,
			SmallImage: rpcData.SmallImage,
			SmallText:  rpcData.SmallText,
		},
		Timestamps: timestampFor(rpcData.Start),
	}); err != nil {
		return fmt.Errorf("failed to set Discord activity: %w", err)
	}

	c.logger.Debug().Msg("Discord presence updated successfully")
	return nil
}

// ClearPresence clears the Discord Rich Presence.
func (c *Client) ClearPresence() error {
	if !c.IsConnected() {
		return nil
	}

	c.logger.Debug().Msg("Clearing Discord presence")

	// Discord clears only on a null activity; an empty object still registers
	// one, which renders as the bare app name with a timer.
	if err := c.setActivity(nil); err != nil {
		return fmt.Errorf("failed to clear Discord activity: %w", err)
	}
	return nil
}

// newActivityFrame builds a SET_ACTIVITY frame; a nil activity clears.
func newActivityFrame(activity *activityPayload) ([]byte, error) {
	nonce, err := newNonce()
	if err != nil {
		return nil, err
	}
	return json.Marshal(activityFrame{
		Cmd: "SET_ACTIVITY",
		Args: activityArgs{
			Pid:      os.Getpid(),
			Activity: activity,
		},
		Nonce: nonce,
	})
}

// setActivity sends a SET_ACTIVITY frame. It marks the client disconnected
// on any transport failure, so IsConnected() reflects reality immediately.
func (c *Client) setActivity(activity *activityPayload) error {
	c.mu.Lock()
	conn := c.conns[c.current]
	connected := c.connected
	c.mu.Unlock()

	if !connected || conn == nil {
		return errNotConnected
	}

	payload, err := newActivityFrame(activity)
	if err != nil {
		return err
	}

	for attempt := 1; ; attempt++ {
		reply, err := conn.Send(opcodeFrame, payload)
		if err != nil {
			c.drop()
			return err
		}
		stripped, err := checkActivityReply(activity, reply)
		if err != nil {
			return err
		}
		if !stripped {
			return nil
		}
		if attempt == maxImageAttempts {
			c.logger.Warn().Int("attempts", attempt).Msg("Discord dropped the presence images on every attempt")
			return nil
		}
		c.logger.Debug().Int("attempt", attempt).Msg("Discord dropped the presence images, resending")
	}
}

// Discord 2.0 drops URL images from about every other SET_ACTIVITY, so a
// stripped reply is resent; observed alternation means one retry usually lands.
const maxImageAttempts = 3

// checkActivityReply reports an ERROR reply as an error, and stripped=true when
// images we sent are missing from the activity Discord echoed back.
func checkActivityReply(sent *activityPayload, reply []byte) (stripped bool, err error) {
	var r struct {
		Evt  string `json:"evt"`
		Data *struct {
			Message string          `json:"message"`
			Assets  *activityAssets `json:"assets"`
		} `json:"data"`
	}
	if json.Unmarshal(reply, &r) != nil || r.Data == nil {
		return false, nil
	}
	if r.Evt == "ERROR" {
		return false, fmt.Errorf("discord rejected the activity: %s", r.Data.Message)
	}
	if sent == nil || sent.Assets == nil {
		return false, nil
	}
	got := r.Data.Assets
	if got == nil {
		got = &activityAssets{}
	}
	return (sent.Assets.LargeImage != "" && got.LargeImage == "") ||
		(sent.Assets.SmallImage != "" && got.SmallImage == ""), nil
}

// IsConnected returns whether the client is connected to Discord.
func (c *Client) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

// timestampFor builds the "Elapsed" timer timestamp, or nil if unset.
func timestampFor(start int64) *activityTimestamp {
	if start <= 0 {
		return nil
	}
	return &activityTimestamp{Start: start}
}
