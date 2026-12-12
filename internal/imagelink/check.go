// Package imagelink checks that a link a user pasted points at an image Discord
// can show, before it goes anywhere near their presence.
package imagelink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
)

const (
	checkTimeout = 10 * time.Second
	largeFile    = 8 << 20
	userAgent    = "Mozilla/5.0 (compatible; league-rpc)"
)

// HTTPDoer is anything that can execute an *http.Request, satisfied by
// *http.Client. Injected so tests never hit the network.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// NewProductionHTTPDoer returns the client used for the real check.
func NewProductionHTTPDoer() HTTPDoer {
	return &http.Client{Timeout: checkTimeout}
}

// Checker checks image links over doer.
type Checker struct {
	doer HTTPDoer
}

// New builds a Checker over doer.
func New(doer HTTPDoer) *Checker {
	return &Checker{doer: doer}
}

// Check reports whether link is an image. The error and the warning are both
// meant for the user; a warning means the link works today.
func (c *Checker) Check(ctx context.Context, link string) (warning string, err error) {
	if err := config.ValidateImageURL(link); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", errors.New("that doesn't look like a link")
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.doer.Do(req)
	if err != nil {
		return "", errors.New("that link didn't answer, so check it or try again")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("that link doesn't open (error %d)", resp.StatusCode)
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return "", errors.New("that link stopped answering, so try again")
	}
	if kind := imageType(head); kind == "" {
		if strings.HasPrefix(http.DetectContentType(head), "text/html") {
			return "", errors.New("that's a web page, not an image. Right-click the image itself and copy its address")
		}
		return "", errors.New("that isn't a PNG, JPEG, GIF, WebP or AVIF image")
	}

	if expires(link) {
		return "Discord's own attachment links stop working after a while. Host the image somewhere else to keep it.", nil
	}
	if resp.ContentLength > largeFile {
		return fmt.Sprintf("That file is %d MB, so it may be slow to show up.", resp.ContentLength>>20), nil
	}
	return "", nil
}

// imageType sniffs head instead of trusting the server's Content-Type, which
// is often wrong. Go doesn't recognize AVIF.
func imageType(head []byte) string {
	switch kind := http.DetectContentType(head); kind {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return kind
	}
	if len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")) {
		if brand := string(head[8:12]); brand == "avif" || brand == "avis" {
			return "image/avif"
		}
	}
	return ""
}

// expires reports whether link is a Discord attachment, which Discord signs
// with an expiry.
func expires(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return (host == "cdn.discordapp.com" || host == "media.discordapp.net") && strings.Contains(u.Path, "attachments/")
}
