package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-monitoring/internal/config"
	"github.com/abjelosevic88/pocket-homelab-monitoring/internal/store"
)

// newHomelabHarness runs Monitoring against a fake Pocket Core that vouches
// for link tokens pcx_<alice|bob>_<scope keys joined by +> from Pocket
// Insights (alice is an admin of Core, bob a member), knows three apps (money
// on money.example.org, home on house.example.org, invoicing on
// billing.example.org) and remembers the manifest.
func newHomelabHarness(t *testing.T) (*harness, *Server, func() map[string]any) {
	t.Helper()
	scopes := map[string]string{"homelab": scopeHomelab, "read": "monitoring:read", "day": core.ScopeDay, "search": core.ScopeSearch, "widget": core.ScopeWidget}
	roles := map[string]string{"alice": "admin", "bob": "member"}
	apps := map[string]string{"money": "https://money.example.org", "home": "https://house.example.org", "invoicing": "https://billing.example.org"}
	var mu sync.Mutex
	var manifest map[string]any
	fc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/apps/register":
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			mu.Lock()
			manifest = m
			mu.Unlock()
			io.WriteString(w, `{}`)
		case "/api/v1/resolve":
			slug := r.URL.Query().Get("slug")
			pub, ok := apps[slug]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				io.WriteString(w, `{"error":"not found"}`)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"slug": slug, "name": "Pocket " + slug, "url": "http://127.0.0.1:1", "public_url": pub, "status": "ok"})
		case "/api/v1/auth/introspect":
			var in struct{ Token string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			parts := strings.Split(in.Token, "_")
			if len(parts) != 3 || parts[0] != "pcx" || roles[parts[1]] == "" {
				io.WriteString(w, `{"active":false}`)
				return
			}
			var sc []string
			for _, k := range strings.Split(parts[2], "+") {
				if scopes[k] == "" {
					io.WriteString(w, `{"active":false}`)
					return
				}
				sc = append(sc, scopes[k])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "kind": "delegated", "audience": "monitoring", "scope": strings.Join(sc, " "),
				"user": map[string]any{"id": 1, "sub": parts[1], "email": parts[1] + "@example.com", "name": parts[1], "role": roles[parts[1]]},
				"app":  map[string]any{"id": 9, "slug": "insights", "name": "Pocket Insights"}})
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(fc.Close)
	h, s := newHarnessWith(t, func(c *config.Config) {
		c.CoreURL, c.CoreRegistrationKey, c.BaseURL = fc.URL, "key", "https://mon.example.net"
	})
	return h, s, func() map[string]any { mu.Lock(); defer mu.Unlock(); return manifest }
}

// raw is a GET with its status and body as text.
func (h *harness) raw(tok, path string) (int, string) {
	h.t.Helper()
	req, _ := http.NewRequest("GET", h.srv.URL+"/api/v1"+path, nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestHomelabRead(t *testing.T) {
	h, s, manifest := newHomelabHarness(t)
	ctx := context.Background()
	adminTok := h.user(s, "carol@example.com", "admin")
	memberTok := h.user(s, "dave@example.com", "member")
	dave, _ := s.store.GetUserByEmail(ctx, "dave@example.com")

	// a member's server: the admin read is box-wide, whoever owns the checks
	sv := &store.Server{UserID: dave.ID, Name: "Dave's SECRET-MARKER box", Kind: "glances", URL: "http://127.0.0.1:9", Enabled: true, IntervalS: 10, Color: "#000"}
	if err := s.store.CreateServer(ctx, sv); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	day := func(n int) string { return today.AddDate(0, 0, -n).Format("2006-01-02") }
	check := func(name, kind, target string) *store.Check {
		c := &store.Check{ServerID: sv.ID, Name: name, Kind: kind, Target: target, Method: "GET", StatusCodes: "200-299", DNSType: "A",
			IntervalS: 60, RetryS: 30, TimeoutS: 10, Retries: 1, Enabled: true, Notify: true,
			Notes: "SECRET-MARKER note", Keyword: "SECRET-MARKER keyword", Group: "SECRET-MARKER group",
			Status: store.CheckUp, LastAt: now.Unix(), LastMsg: "SECRET-MARKER last", ChangedAt: now.Unix()}
		putCheck(t, s, c)
		return c
	}
	money := check("Pocket Money (API)", "http", "https://money.example.org/healthz?k=SECRET-MARKER")
	cash := check("Cash", "http", "https://money.example.org/api")
	homepage := check("Homepage", "http", "https://home.example.org/")
	invoices := check("Invoices", "http", "https://billing.example.org/")
	box := check("pocket-home", "tcp", "127.0.0.1")
	for _, d := range []struct {
		c        *store.Check
		day      string
		up, down int
	}{
		{money, day(3), 1440, 0}, {money, day(2), 1412, 28}, {money, day(1), 1420, 20},
		{cash, day(1), 700, 0}, {homepage, day(1), 1440, 0}, {invoices, day(1), 60, 0}, {box, day(1), 30, 0},
	} {
		s.store.ImportCheckDay(ctx, d.c.ID, store.CheckDay{Day: d.day, Up: d.up, Down: d.down})
		if _, err := s.store.DB.ExecContext(ctx, `UPDATE check_days SET down = ? WHERE check_id = ? AND day = ?`, d.down, d.c.ID, d.day); err != nil {
			t.Fatal(err)
		}
	}
	ev := func(c *store.Check, at time.Time, status int) {
		s.store.ImportCheckEvent(ctx, store.CheckEvent{CheckID: c.ID, T: at.Unix(), Status: status, Msg: "SECRET-MARKER error " + c.Name})
	}
	// Money: down 14 min two days ago, and from 23:50 yesterday-but-one over midnight for 20 min
	d2 := today.AddDate(0, 0, -2)
	ev(money, d2.Add(10*time.Hour), store.CheckDown)
	ev(money, d2.Add(10*time.Hour+14*time.Minute), store.CheckUp)
	ev(money, d2.Add(23*time.Hour+50*time.Minute), store.CheckDown)
	ev(money, d2.Add(24*time.Hour+10*time.Minute), store.CheckUp)

	if err := s.registerWithCore(ctx); err != nil {
		t.Fatal(err)
	}
	offered := map[string]map[string]any{}
	for _, o := range manifest()["offers"].([]any) {
		m := o.(map[string]any)
		offered[m["scope"].(string)] = m
	}
	if o := offered[scopeHomelab]; o == nil || !strings.Contains(o["name"].(string), "admins only") {
		t.Fatalf("homelab offer: %v", o)
	}

	// an admin of Core through the link: 200 and the shape
	code, body := h.raw("pcx_alice_homelab", "/pocket/homelab")
	if code != http.StatusOK {
		t.Fatalf("admin link: %d %s", code, body)
	}
	if strings.Contains(body, "SECRET-MARKER") || strings.Contains(body, "@example.com") || strings.Contains(body, "Dave") || strings.Contains(body, "healthz") {
		t.Fatalf("private text in the answer: %s", body)
	}
	var ans homelabAnswer
	if err := json.Unmarshal([]byte(body), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.SchemaVersion != "1" || ans.App != "monitoring" || !ans.Complete || ans.Since != day(90) || ans.Until != day(0) || ans.GeneratedAt == "" {
		t.Fatalf("head: %+v", ans)
	}
	if len(ans.Metrics) != 2 || ans.Metrics["checked_min"] == "" || ans.Metrics["down_min"] == "" {
		t.Fatalf("metrics: %v", ans.Metrics)
	}
	got := map[string]float64{}
	targets := map[string]string{}
	for _, d := range ans.Days {
		if d.Value == 0 {
			t.Errorf("zero row: %+v", d)
		}
		got[d.Day+" "+d.Name+" "+d.Metric] = d.Value
		targets[d.Name] = d.Target
	}
	for k, want := range map[string]float64{
		day(3) + " Pocket Money (API) checked_min": 1440,
		day(2) + " Pocket Money (API) checked_min": 1426, // 1412 + 28 × 30 s
		day(2) + " Pocket Money (API) down_min":    24,   // 14 + 10 before midnight
		day(1) + " Pocket Money (API) down_min":    10,
		day(1) + " Pocket Money (API) checked_min": 1430,
		day(1) + " Cash checked_min":               700,
		day(1) + " Invoices checked_min":           60,
		day(1) + " pocket-home checked_min":        30,
	} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	if _, ok := got[day(3)+" Pocket Money (API) down_min"]; ok || len(ans.Days) != 9 {
		t.Errorf("days: %+v", ans.Days)
	}
	for name, want := range map[string]string{"Pocket Money (API)": "money", "Cash": "money", "Homepage": "", "Invoices": "", "pocket-home": "home"} {
		if targets[name] != want {
			t.Errorf("target of %s = %q, want %q", name, targets[name], want)
		}
	}
	if len(ans.Events) != 2 {
		t.Fatalf("events: %+v", ans.Events)
	}
	first, second := ans.Events[0], ans.Events[1]
	if first.At != d2.Add(23*time.Hour+50*time.Minute).Format(time.RFC3339) || first.Value != 20 || first.Detail != "down 20 min" || first.Kind != "outage" ||
		first.Target != "money" || first.Name != "Pocket Money (API)" || first.URL != "https://mon.example.net/server/"+itoa64(sv.ID)+"?tab=uptime&check="+itoa64(money.ID) {
		t.Errorf("newest event: %+v", first)
	}
	if second.Value != 14 || second.Detail != "down 14 min" {
		t.Errorf("older event: %+v", second)
	}

	// since: from yesterday only; bad and future dates refused; at most 400 days back
	if c := h.do("pcx_alice_homelab", "GET", "/pocket/homelab?since="+day(1), nil, &ans); c != http.StatusOK || ans.Since != day(1) || len(ans.Events) != 0 {
		t.Fatalf("since yesterday: %d %+v", c, ans)
	}
	downRows := 0
	for _, d := range ans.Days {
		if d.Day != day(1) {
			t.Errorf("a day before since: %+v", d)
		}
		if d.Name == "Pocket Money (API)" && d.Metric == "down_min" && d.Value == 10 {
			downRows++
		}
	}
	if downRows != 1 {
		t.Errorf("yesterday's part of the outage over midnight: %+v", ans.Days)
	}
	for _, bad := range []string{"yesterday", "2026-13-01", "2026-1-5", day(-1)} {
		if c, b := h.raw("pcx_alice_homelab", "/pocket/homelab?since="+bad); c != http.StatusBadRequest {
			t.Errorf("since=%s: %d %s", bad, c, b)
		}
	}
	if c := h.do("pcx_alice_homelab", "GET", "/pocket/homelab?since=2001-01-01", nil, &ans); c != http.StatusOK || ans.Since != day(400) {
		t.Errorf("since long ago: %d %s", c, ans.Since)
	}

	// a member of Core with the scope: admins only
	if c, b := h.raw("pcx_bob_homelab", "/pocket/homelab"); c != http.StatusForbidden || !strings.Contains(b, `"admins only"`) {
		t.Errorf("member link: %d %s", c, b)
	}
	// other scopes never reach it, even an admin's
	for _, tok := range []string{"pcx_alice_read", "pcx_alice_day", "pcx_alice_search+widget", "pcx_bob_read"} {
		if c, _ := h.raw(tok, "/pocket/homelab"); c != http.StatusForbidden {
			t.Errorf("%s on the homelab route: %d", tok, c)
		}
	}
	// and the homelab scope reaches nothing else
	for _, p := range []string{"/servers", "/servers/" + itoa64(sv.ID) + "/checks", "/alerts", "/auth/me", "/pocket/day/" + day(1), "/pocket/widget", "/backup", "/users"} {
		if c, _ := h.raw("pcx_alice_homelab", p); c != http.StatusForbidden {
			t.Errorf("homelab scope on %s: %d", p, c)
		}
	}
	// with another scope on the same token, that one still works
	if c, _ := h.raw("pcx_alice_homelab+read", "/servers"); c != http.StatusOK {
		t.Errorf("homelab+read on /servers: %d", c)
	}
	if c, _ := h.raw("pcx_alice_homelab+read", "/pocket/homelab"); c != http.StatusOK {
		t.Errorf("homelab+read on the homelab route: %d", c)
	}
	// signed in here: an admin may, a member may not, nobody without a sign-in
	if c, b := h.raw(adminTok, "/pocket/homelab"); c != http.StatusOK || strings.Contains(b, "SECRET-MARKER") {
		t.Errorf("admin API token: %d", c)
	}
	if c, b := h.raw(memberTok, "/pocket/homelab"); c != http.StatusForbidden || !strings.Contains(b, `"admins only"`) {
		t.Errorf("member API token: %d %s", c, b)
	}
	if c, _ := h.raw("", "/pocket/homelab"); c != http.StatusUnauthorized {
		t.Errorf("no sign-in: %d", c)
	}
}

func TestHomelabLinkScope(t *testing.T) {
	req := func(method, path string) *http.Request { return httptest.NewRequest(method, path, nil) }
	for _, c := range []struct {
		scopes       []string
		method, path string
		want         bool
	}{
		{[]string{scopeHomelab}, "GET", homelabPath, true},
		{[]string{scopeHomelab}, "GET", homelabPath + "?since=2026-01-01", true},
		{[]string{scopeHomelab}, "POST", homelabPath, false},
		{[]string{scopeHomelab}, "GET", "/api/v1/auth/me", false},
		{[]string{scopeHomelab}, "GET", "/api/v1/servers", false},
		{[]string{scopeHomelab}, "GET", "/api/v1/pocket/widget", false},
		{[]string{"monitoring:read"}, "GET", homelabPath, false},
		{[]string{core.ScopeDay, core.ScopeSearch, core.ScopeWidget}, "GET", homelabPath, false},
		{[]string{"monitoring:read", scopeHomelab}, "GET", "/api/v1/servers", true},
		{[]string{"monitoring:read", scopeHomelab}, "GET", "/api/v1/auth/me", true},
	} {
		if got := linkAllows(c.scopes, req(c.method, c.path)); got != c.want {
			t.Errorf("%v %s %s = %v, want %v", c.scopes, c.method, c.path, got, c.want)
		}
	}
}

func TestNameSlugs(t *testing.T) {
	for name, want := range map[string]string{
		"Pocket Money":                     "money",
		"Pocket Requests (Jellyseerr API)": "requests",
		"Pocket Cost Split":                "cost-split cost",
		"pocket-money":                     "money",
		"pocket-cost-split (web)":          "cost-split",
		"Jellyfin":                         "",
		"Pocketbook":                       "",
	} {
		if got := strings.Join(nameSlugs(name), " "); got != want {
			t.Errorf("%q → %q, want %q", name, got, want)
		}
	}
}
