// Package linkcard makes the title cards the chat shows for web pages. It runs
// in the API servers, next to the service's internal endpoints.
package linkcard

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ErrUnknownPartner reports a partner without a home page.
var ErrUnknownPartner = errors.New("linkcard: unknown partner")

// maxPage is the most bytes of a page that are searched for its title.
const maxPage = 1 << 20

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

var partners = map[string]string{
	"harbor": "https://harbor.example/",
	"lumen":  "https://www.lumen.example/en/",
}

// Previewer fetches pages and reads their titles.
type Previewer struct {
	client *http.Client
}

// New returns a Previewer.
func New() *Previewer {
	return &Previewer{client: &http.Client{Timeout: 10 * time.Second}}
}

// Partner returns the title of a partner's home page.
func (p *Previewer) Partner(ctx context.Context, name string) (string, error) {
	page, ok := partners[name]
	if !ok {
		return "", ErrUnknownPartner
	}
	return p.title(ctx, page)
}

// title fetches page and returns its title, or "" when the page has none.
func (p *Previewer) title(ctx context.Context, page string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return "", fmt.Errorf("linkcard: %w", err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("linkcard: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("linkcard: page answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return "", fmt.Errorf("linkcard: read page: %w", err)
	}
	m := titleTag.FindSubmatch(body)
	if m == nil {
		return "", nil
	}
	return strings.TrimSpace(html.UnescapeString(string(m[1]))), nil
}
