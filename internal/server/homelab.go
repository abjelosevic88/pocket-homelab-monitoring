package server

import (
	"context"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-monitoring/internal/store"
)

// Server-wide reads for admins (docs/homelab.md in pocket-homelab-core):
// Pocket Insights reads the box's uptime numbers with a pcx_ token whose
// scope includes homelab:admin-read. The scope reaches only homelabPath and
// no other scope reaches homelabPath (linkAllows); the handler also checks
// that the person is an admin of Core. Only machine numbers leave: per check
// and day the minutes measured and the minutes down, and every outage with
// its minutes. Never a check's address, notes, keyword, error messages or
// whose server it is.

const (
	scopeHomelab     = "homelab:admin-read"
	homelabPath      = "/api/v1/pocket/homelab"
	homelabMaxDays   = 400
	homelabDefDays   = 90
	homelabMaxEvents = 2000
)

var homelabOffer = core.Offer{
	Scope: scopeHomelab, Name: "Read this box's uptime (admins only)",
	Description: "Box-wide numbers for admins only: for every uptime check on this box, the minutes it was checked and the minutes it was down each day, and each outage with how long it lasted. No personal data: no names, e-mail addresses, notes or addresses of what is checked.",
}

var homelabMetrics = map[string]string{
	"checked_min": "Minutes an uptime check measured",
	"down_min":    "Minutes an uptime check was down",
}

type homelabDay struct {
	Day    string  `json:"day"`
	Target string  `json:"target"`
	Name   string  `json:"name"`
	Metric string  `json:"metric"`
	Value  float64 `json:"value"`
}

type homelabEvent struct {
	At     string  `json:"at"`
	Target string  `json:"target"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Value  float64 `json:"value"`
	Detail string  `json:"detail"`
	URL    string  `json:"url"`
}

type homelabAnswer struct {
	SchemaVersion string            `json:"schema_version"`
	App           string            `json:"app"`
	Complete      bool              `json:"complete"`
	Since         string            `json:"since"`
	Until         string            `json:"until"`
	GeneratedAt   string            `json:"generated_at"`
	Metrics       map[string]string `json:"metrics"`
	Days          []homelabDay      `json:"days"`
	Events        []homelabEvent    `json:"events"`
}

func hasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want {
			return true
		}
	}
	return false
}

// requestToken is the bearer or X-API-Key token of a request, if any.
func requestToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return r.Header.Get("X-API-Key")
}

// homelabAdmin: a link token counts when Core says its person is an admin
// (and the token carries the scope; linkAllows already made sure); anyone
// else signed in counts when their account here is an admin.
func (s *Server) homelabAdmin(r *http.Request) bool {
	if tok := requestToken(r); tok != "" && s.core.Configured() && core.IsLinkToken(tok) {
		in, err := s.core.Introspect(r.Context(), tok)
		return err == nil && in.Active && in.User != nil && in.User.Role == "admin" && hasScope(strings.Fields(in.Scope), scopeHomelab)
	}
	u := userFrom(r.Context())
	return u != nil && u.Role == "admin"
}

func (s *Server) handleHomelab(w http.ResponseWriter, r *http.Request) {
	if !s.homelabAdmin(r) {
		writeErr(w, http.StatusForbidden, "admins only")
		return
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	since := today.AddDate(0, 0, -homelabDefDays)
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "since must be a date like 2026-09-03")
			return
		}
		if t.After(today) {
			writeErr(w, http.StatusBadRequest, "since is in the future")
			return
		}
		since = t
	}
	if oldest := today.AddDate(0, 0, -homelabMaxDays); since.Before(oldest) {
		since = oldest
	}
	ans, err := s.homelab(r.Context(), since, now)
	if err != nil {
		s.fail(w, err, "homelab")
		return
	}
	writeJSON(w, http.StatusOK, ans)
}

// homelab gathers every uptime check on the box, whoever owns it, from since
// (a UTC midnight) to now.
//
//   - checked_min comes from the daily rollup (check_days, kept 400 days):
//     the results that day times the check's interval (its retry interval for
//     results that were down), at most a day. The rollup is kept per day of
//     the box's time zone; its date is taken as the UTC day.
//   - down_min and the outage events come from check_events (every going
//     down and coming back, kept 400 days), split exactly at UTC midnights.
//     An outage still going on counts until now. A day's checked_min is never
//     below its down_min.
func (s *Server) homelab(ctx context.Context, since, now time.Time) (*homelabAnswer, error) {
	ans := &homelabAnswer{
		SchemaVersion: "1", App: "monitoring", Complete: true,
		Since: since.Format("2006-01-02"), Until: now.Format("2006-01-02"),
		GeneratedAt: now.Format(time.RFC3339), Metrics: homelabMetrics,
		Days: []homelabDay{}, Events: []homelabEvent{},
	}
	all, err := s.store.AllChecks(ctx)
	if err != nil {
		return nil, err
	}
	checks := make(map[int64]store.Check, len(all))
	targets := map[int64]string{}
	guess := s.homelabGuesser(ctx)
	for _, c := range all {
		checks[c.ID] = s.checkNow(c)
		targets[c.ID] = guess(c)
	}

	type key struct {
		day string
		id  int64
	}
	checked := map[key]float64{}
	down := map[key]float64{}

	rows, err := s.store.DB.QueryContext(ctx, `SELECT check_id, day, up, down FROM check_days WHERE day >= ? AND day <= ?`, ans.Since, ans.Until)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var day string
		var up, dn int
		if err := rows.Scan(&id, &day, &up, &dn); err != nil {
			rows.Close()
			return nil, err
		}
		c, ok := checks[id]
		if !ok {
			continue
		}
		retry := c.RetryS
		if retry <= 0 {
			retry = c.IntervalS
		}
		checked[key{day, id}] = math.Min(1440, float64(up*c.IntervalS+dn*retry)/60)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	servers, err := s.store.AllServers(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(servers))
	for _, sv := range servers {
		ids = append(ids, sv.ID)
	}
	events, err := s.store.CheckEventsBetween(ctx, ids, since.Unix(), now.Unix()+1)
	if err != nil {
		return nil, err
	}
	var outages []homelabEvent
	for i, e := range events {
		c, ok := checks[e.CheckID]
		if !ok || e.Status != store.CheckDown {
			continue
		}
		start := time.Unix(e.T, 0).UTC()
		var end time.Time
		ongoing := false
		if i+1 < len(events) && events[i+1].CheckID == e.CheckID {
			end = time.Unix(events[i+1].T, 0).UTC()
		} else if c.Enabled && c.Status == store.CheckDown {
			end, ongoing = now, true
		} else {
			// paused or deleted while down: down until it was last checked
			end = time.Unix(c.LastAt, 0).UTC()
		}
		if end.After(now) {
			end = now
		}
		if !end.After(start) {
			continue
		}
		// its minutes on each UTC day from since on
		for t := maxTime(start, since); t.Before(end); {
			next := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
			down[key{t.Format("2006-01-02"), c.ID}] += minTime(end, next).Sub(t).Minutes()
			t = next
		}
		if start.Before(since) {
			continue
		}
		mins := end.Sub(start).Minutes()
		detail := "down " + lasted(mins)
		if ongoing {
			detail += ", still down"
		}
		u := ""
		if s.cfg.BaseURL != "" {
			u = strings.TrimRight(s.cfg.BaseURL, "/") + checkPath(c)
		}
		outages = append(outages, homelabEvent{At: start.Format(time.RFC3339), Target: targets[c.ID], Name: c.Name,
			Kind: "outage", Value: round1(mins), Detail: detail, URL: u})
	}
	sort.SliceStable(outages, func(i, j int) bool { return outages[i].At > outages[j].At })
	if len(outages) > homelabMaxEvents {
		outages, ans.Complete = outages[:homelabMaxEvents], false
	}
	if outages != nil {
		ans.Events = outages
	}

	for k, v := range down {
		if checked[k] < v {
			checked[k] = math.Min(1440, v)
		}
	}
	add := func(k key, metric string, v float64) {
		if v = round1(v); v > 0 {
			c := checks[k.id]
			ans.Days = append(ans.Days, homelabDay{Day: k.day, Target: targets[k.id], Name: c.Name, Metric: metric, Value: v})
		}
	}
	for k, v := range checked {
		add(k, "checked_min", v)
	}
	for k, v := range down {
		add(k, "down_min", v)
	}
	sort.Slice(ans.Days, func(i, j int) bool {
		a, b := ans.Days[i], ans.Days[j]
		if a.Day != b.Day {
			return a.Day < b.Day
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Metric < b.Metric
	})
	return ans, nil
}

// homelabGuesser returns the best guess at the Pocket app a check is about
// (its slug), or "" when there is none. Candidates, asked of Pocket Core
// (only a registered app counts; each slug asked once):
//
//  1. the check's name: "Pocket Money" or "Pocket Money (API)" → money,
//     "Pocket Cost Split" → cost-split (then cost), "pocket-money" → money;
//  2. the first label of the host the check reaches (money.example.org →
//     money), only when that app's own address is on the same host, so a
//     check of some other service that happens to share a slug's name is not
//     taken for the app.
//
// Without Pocket Core every target is "".
func (s *Server) homelabGuesser(ctx context.Context) func(store.Check) string {
	known := map[string]*core.Resolved{}
	resolve := func(slug string) *core.Resolved {
		if slug == "" || !s.core.Configured() {
			return nil
		}
		if r, ok := known[slug]; ok {
			return r
		}
		r, err := s.core.Resolve(ctx, slug)
		if err != nil || r == nil || r.Slug == "" {
			r = nil
		}
		known[slug] = r
		return r
	}
	return func(c store.Check) string {
		for _, slug := range nameSlugs(c.Name) {
			if r := resolve(slug); r != nil {
				return r.Slug
			}
		}
		if host := checkHost(c); host != "" {
			label, _, _ := strings.Cut(host, ".")
			if r := resolve(label); r != nil && (hostOf(r.PublicURL) == host || hostOf(r.URL) == host) {
				return r.Slug
			}
		}
		return ""
	}
}

// nameSlugs are the slugs a check's name points at, the likeliest first.
func nameSlugs(name string) []string {
	n := strings.ToLower(strings.TrimSpace(name))
	if rest, ok := strings.CutPrefix(n, "pocket-"); ok {
		end := strings.IndexFunc(rest, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') })
		if end >= 0 {
			rest = rest[:end]
		}
		return []string{strings.Trim(rest, "-")}
	}
	rest, ok := strings.CutPrefix(n, "pocket ")
	if !ok {
		return nil
	}
	if i := strings.IndexAny(rest, "(-–—:·|/"); i >= 0 {
		rest = rest[:i]
	}
	words := strings.FieldsFunc(rest, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	switch len(words) {
	case 0:
		return nil
	case 1:
		return words
	}
	return []string{strings.Join(words, "-"), words[0]}
}

// checkHost is the host name a check reaches (lower case), "" for an IP
// address or a push check.
func checkHost(c store.Check) string {
	var h string
	switch c.Kind {
	case "http":
		h = hostOf(c.Target)
	case "tcp", "dns":
		h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.Target), "."))
	}
	if h == "" || net.ParseIP(h) != nil || !strings.Contains(h, ".") {
		return ""
	}
	return h
}

func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
