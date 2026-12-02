package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-monitoring/internal/store"
)

// Pocket Core app links (docs/links.md in pocket-homelab-core): another
// Pocket app may read here for a person with a pcx_ token, only within these
// scopes. Every route not listed in linkRoutes stays closed to it.

var linkOffers = []core.Offer{
	{Scope: "monitoring:read", Name: "See your servers", Description: "Read your servers' status and headline numbers (CPU, memory, disk, temperature), their uptime checks with certificate dates, and their alerts — what Pocket Hub shows as a status tile and Pocket Day notes when something went down."},
	// admin-only by its reserved name in Core; reaches only homelabPath (homelab.go)
	homelabOffer,
}

// capabilities is what Pocket Search, Pocket Day and Pocket Hub may ask
// Monitoring (docs/capabilities.md in pocket-homelab-core); Register adds the
// pocket:search/day/widget offers. All three only read what the app has
// already measured and stored: none of them runs a check or reads a server.
// There is no quick line to keep here: a check needs a kind and a target.
var capabilities = core.Capabilities{
	Search: &core.Searchable{What: "Your uptime checks and servers, by name",
		Kinds: []string{"monitor", "server"}, Bangs: []string{"monitoring", "status"}},
	Day:    &core.DayFeed{Label: "Monitoring", One: "incident", Many: "incidents", What: "What went down that day and for how long, and the alerts about your servers"},
	Widget: &core.Widget{Title: "Box status", What: "What is down now, then warnings such as a disk nearly full, with CPU, memory and disk"},
}

type linkRoute struct {
	methods string
	path    *regexp.Regexp
	scope   string
}

var linkRoutes = []linkRoute{
	{"GET", regexp.MustCompile(`^/api/v1/auth/me$`), ""},
	{"GET", regexp.MustCompile(`^/api/v1/(servers|alerts|changes)$`), "monitoring:read"},
	{"GET", regexp.MustCompile(`^/api/v1/servers/[0-9]+(/snapshot|/history|/live)?$`), "monitoring:read"},
	// uptime checks with their certificate dates (Pocket Renewals tracks TLS certificates)
	{"GET", regexp.MustCompile(`^/api/v1/servers/[0-9]+/checks$`), "monitoring:read"},
}

var errLinkScope = errors.New("outside the link's scope")

func linkAllows(scopes []string, r *http.Request) bool {
	// homelab:admin-read reaches the homelab route and nothing else, and no
	// other scope reaches that route
	if r.URL.Path == homelabPath {
		return (r.Method == http.MethodGet || r.Method == http.MethodHead) && hasScope(scopes, scopeHomelab)
	}
	if hasScope(scopes, scopeHomelab) {
		rest := make([]string, 0, len(scopes))
		for _, sc := range scopes {
			if sc != scopeHomelab {
				rest = append(rest, sc)
			}
		}
		if len(rest) == 0 {
			return false
		}
		scopes = rest
	}
	if capabilities.LinkAllows(scopes, r) {
		return true
	}
	for _, lr := range linkRoutes {
		if !strings.Contains(" "+lr.methods+" ", " "+r.Method+" ") || !lr.path.MatchString(r.URL.Path) {
			continue
		}
		if lr.scope == "" {
			return true
		}
		if hasScope(scopes, lr.scope) {
			return true
		}
	}
	return false
}

// linkUser validates a pcx_ token and maps it to the person it acts for.
func (s *Server) linkUser(ctx context.Context, tok string, r *http.Request) (*store.User, error) {
	in, err := s.core.Introspect(ctx, tok)
	if err != nil {
		return nil, err
	}
	if !in.Active || !in.Delegated() || in.User == nil || in.User.Email == "" {
		return nil, http.ErrNoCookie
	}
	if !linkAllows(strings.Fields(in.Scope), r) {
		return nil, errLinkScope
	}
	s.linkApps.Store(tok, in.App)
	return s.coreIdentityUser(ctx, in)
}

func (s *Server) userEmail(ctx context.Context, uid int64) string {
	if u, err := s.store.GetUser(ctx, uid); err == nil {
		return u.Email
	}
	return ""
}
