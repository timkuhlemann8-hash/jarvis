package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Offizielle Spotify-Schnittstelle. Der Nutzer legt dafür einmal eine eigene
// kostenlose App bei Spotify an und trägt nur deren Client-ID ein; ein Passwort
// oder Geheimnis bekommt Jarvis nie zu sehen (Anmeldung mit PKCE).

var (
	spotifyAPI      = "https://api.spotify.com/v1"
	spotifyAccounts = "https://accounts.spotify.com"
)

const (
	spotifyRedirect = "http://" + localAddr + "/spotify/callback"
	spotifyScopes   = "user-read-playback-state user-modify-playback-state user-read-currently-playing playlist-read-private playlist-modify-private playlist-modify-public user-library-read user-library-modify user-top-read"
)

type spotify struct {
	cfg *Config
	pc  Desktop

	mu      sync.Mutex
	access  string
	expires time.Time
	state   string // läuft gerade eine Anmeldung?
	verify  string
}

var spotifyLabels = map[string]string{"now": "was läuft", "search": "suche", "play": "spiele ab", "queue": "in die Warteschlange", "playlists": "deine Playlists",
	"create_playlist": "neue Playlist", "add_to_playlist": "zur Playlist hinzufügen", "like": "gefällt mir", "top_artists": "deine Lieblingskünstler", "top_tracks": "deine Lieblingslieder", "newest": "das Neueste von"}

func (s *spotify) connected() bool { return s != nil && s.cfg.View().SpotifyToken != "" }

func randomText(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// loginURL beginnt eine Anmeldung bei Spotify.
func (s *spotify) loginURL() (string, error) {
	id := s.cfg.View().SpotifyClient
	if id == "" {
		return "", errors.New("Trag zuerst deine Spotify-Client-ID in den Einstellungen ein.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state, s.verify = randomText(24), randomText(64)
	sum := sha256.Sum256([]byte(s.verify))
	return spotifyAccounts + "/authorize?" + url.Values{
		"client_id": {id}, "response_type": {"code"}, "redirect_uri": {spotifyRedirect}, "scope": {spotifyScopes}, "state": {s.state},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}.Encode(), nil
}

func (s *spotify) finishLogin(ctx context.Context, state, code string) error {
	s.mu.Lock()
	want, verify := s.state, s.verify
	s.state, s.verify = "", ""
	s.mu.Unlock()
	if !same(state, want) || code == "" {
		return errors.New("Diese Anmeldung gehört nicht zu Jarvis oder ist abgelaufen. Bitte noch einmal verbinden.")
	}
	return s.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {spotifyRedirect}, "code_verifier": {verify}})
}

func (s *spotify) token(ctx context.Context, v url.Values) error {
	v.Set("client_id", s.cfg.View().SpotifyClient)
	req, err := http.NewRequestWithContext(ctx, "POST", spotifyAccounts+"/api/token", strings.NewReader(v.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := spotifyHTTP.Do(req)
	if err != nil {
		return errors.New("Spotify ist gerade nicht erreichbar.")
	}
	defer resp.Body.Close()
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t)
	if resp.StatusCode != 200 || t.Access == "" {
		log.Printf("Spotify-Anmeldung: %d %s", resp.StatusCode, t.Error)
		if t.Error == "invalid_grant" {
			_ = s.cfg.SetSpotifyToken("")
			return errors.New("Deine Spotify-Anmeldung ist abgelaufen. Verbinde Spotify in den Einstellungen neu.")
		}
		return errors.New("Spotify hat die Anmeldung abgelehnt. Stimmen Client-ID und Redirect-URI?")
	}
	if t.Refresh != "" {
		if err := s.cfg.SetSpotifyToken(t.Refresh); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.access, s.expires = t.Access, time.Now().Add(time.Duration(t.Expires-60)*time.Second)
	s.mu.Unlock()
	return nil
}

func (s *spotify) logout() error {
	s.mu.Lock()
	s.access = ""
	s.mu.Unlock()
	return s.cfg.SetSpotifyToken("")
}

var spotifyHTTP = &http.Client{Timeout: 15 * time.Second}

var errPremium = errors.New("Dafür verlangt Spotify ein Premium-Konto.")

var errNoDevice = errors.New("Spotify läuft gerade auf keinem Gerät.")

func (s *spotify) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	for try := 0; ; try++ {
		s.mu.Lock()
		tok, fresh := s.access, time.Now().Before(s.expires)
		s.mu.Unlock()
		if tok == "" || !fresh {
			r := s.cfg.SpotifyToken()
			if r == "" {
				return errors.New("Spotify ist noch nicht verbunden. Das geht in den Einstellungen.")
			}
			if err := s.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {r}}); err != nil {
				return err
			}
			continue
		}
		var rd io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				return err
			}
			rd = bytes.NewReader(b)
		}
		u := spotifyAPI + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := spotifyHTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return errStopped
			}
			return errors.New("Spotify ist gerade nicht erreichbar.")
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == 401 && try == 0:
			s.mu.Lock()
			s.access = ""
			s.mu.Unlock()
			continue
		case resp.StatusCode == 204 || resp.StatusCode < 300 && (out == nil || len(b) == 0):
			return nil
		case resp.StatusCode < 300:
			return json.Unmarshal(b, out)
		}
		log.Printf("Spotify %s %s: %d %.200s", method, path, resp.StatusCode, b)
		switch {
		case resp.StatusCode == 403 && bytes.Contains(b, []byte("PREMIUM_REQUIRED")):
			return errPremium
		case resp.StatusCode == 403:
			return errors.New("Spotify erlaubt das mit deinem Zugang nicht.")
		case resp.StatusCode == 404 && strings.HasPrefix(path, "/me/player"):
			return errNoDevice
		case resp.StatusCode == 404:
			return errors.New("Das finde ich bei Spotify nicht.")
		case resp.StatusCode == 429:
			return errors.New("Spotify bremst gerade wegen zu vieler Anfragen. Versuch es gleich noch einmal.")
		}
		return errors.New("Spotify hat das abgelehnt.")
	}
}

type spItem struct {
	Name    string   `json:"name"`
	URI     string   `json:"uri"`
	ID      string   `json:"id"`
	Release string   `json:"release_date"`
	Artists []spItem `json:"artists"`
	Owner   *struct {
		Name string `json:"display_name"`
	} `json:"owner"`
}

func (i spItem) label() string {
	if len(i.Artists) > 0 {
		var n []string
		for _, a := range i.Artists {
			n = append(n, a.Name)
		}
		return i.Name + " von " + strings.Join(n, ", ")
	}
	return i.Name
}

type spPage struct {
	Items []*spItem `json:"items"` // Spotify liefert manchmal leere Einträge
}

func (p spPage) list() []spItem {
	var out []spItem
	for _, i := range p.Items {
		if i != nil && i.URI != "" {
			out = append(out, *i)
		}
	}
	return out
}

func (s *spotify) search(ctx context.Context, q, kinds string) (map[string][]spItem, error) {
	var r map[string]spPage
	err := s.call(ctx, "GET", "/search", url.Values{"q": {shorten(q, 200)}, "type": {kinds}, "limit": {"10"}}, nil, &r)
	out := map[string][]spItem{}
	for k, p := range r {
		out[strings.TrimSuffix(k, "s")] = p.list()
	}
	return out, err
}

// device sucht diesen PC unter den Spotify-Geräten und öffnet Spotify, wenn nötig.
func (s *spotify) device(ctx context.Context) (string, error) {
	host, _ := os.Hostname()
	for i := range 16 {
		var r struct {
			Devices []struct {
				ID, Name, Type string
				Active         bool `json:"is_active"`
				Restricted     bool `json:"is_restricted"`
			}
		}
		if err := s.call(ctx, "GET", "/me/player/devices", nil, nil, &r); err != nil {
			return "", err
		}
		best, score := "", 0
		for _, d := range r.Devices {
			v := 0
			if d.Type == "Computer" {
				v = 2
			}
			if strings.EqualFold(d.Name, host) {
				v = 4
			}
			if d.Active && v > 0 {
				v++
			}
			if v > score && !d.Restricted && d.ID != "" {
				best, score = d.ID, v
			}
		}
		if best != "" {
			return best, nil
		}
		if i == 0 {
			if err := s.pc.OpenSpotify(); err != nil {
				return "", err
			}
		}
		select {
		case <-ctx.Done():
			return "", errStopped
		case <-time.After(spotifyWait):
		}
	}
	return "", errNoDevice
}

var spotifyWait = 1500 * time.Millisecond

// play startet ein Lied, Album, einen Künstler oder eine Playlist und prüft,
// ob danach wirklich etwas läuft.
func (s *spotify) play(ctx context.Context, uris ...string) (string, error) {
	dev, err := s.device(ctx)
	if err != nil {
		return "", err
	}
	body := map[string]any{}
	if len(uris) == 1 && !strings.HasPrefix(uris[0], "spotify:track:") {
		body["context_uri"] = uris[0]
	} else if len(uris) > 0 {
		body["uris"] = uris
	}
	if err := s.call(ctx, "PUT", "/me/player/play", url.Values{"device_id": {dev}}, body, nil); err != nil {
		return "", err
	}
	for range 6 {
		select {
		case <-ctx.Done():
			return "", errStopped
		case <-time.After(spotifyWait / 3):
		}
		if n, ok, err := s.now(ctx); err == nil && ok {
			return "Läuft: " + n + ".", nil
		}
	}
	return "", errors.New("Spotify hat den Auftrag angenommen, es spielt aber noch nichts.")
}

func (s *spotify) now(ctx context.Context) (string, bool, error) {
	var r struct {
		Playing bool    `json:"is_playing"`
		Item    *spItem `json:"item"`
	}
	if err := s.call(ctx, "GET", "/me/player/currently-playing", nil, nil, &r); err != nil {
		return "", false, err
	}
	if r.Item == nil {
		return "", false, nil
	}
	return r.Item.label(), r.Playing, nil
}

func (s *spotify) top(ctx context.Context, what string, n int) ([]spItem, error) {
	var p spPage
	err := s.call(ctx, "GET", "/me/top/"+what, url.Values{"limit": {fmt.Sprint(n)}, "time_range": {"medium_term"}}, nil, &p)
	return p.list(), err
}

func (s *spotify) playlists(ctx context.Context) ([]spItem, error) {
	var p spPage
	err := s.call(ctx, "GET", "/me/playlists", url.Values{"limit": {"50"}}, nil, &p)
	return p.list(), err
}

func (s *spotify) newest(ctx context.Context, artist string) (spItem, error) {
	id := ""
	if artist == "" || reFavArtist.MatchString(artist) {
		t, err := s.top(ctx, "artists", 1)
		if err != nil {
			return spItem{}, err
		}
		if len(t) == 0 {
			return spItem{}, errors.New("Spotify kennt deinen Lieblingskünstler noch nicht. Sag mir einen Namen.")
		}
		id = t[0].ID
	} else {
		r, err := s.search(ctx, artist, "artist")
		if err != nil {
			return spItem{}, err
		}
		if len(r["artist"]) == 0 {
			return spItem{}, fmt.Errorf("Den Künstler „%s“ finde ich bei Spotify nicht.", artist)
		}
		id = r["artist"][0].ID
		for _, a := range r["artist"] {
			if simplify(a.Name) == simplify(artist) {
				id = a.ID
				break
			}
		}
	}
	var p spPage
	if err := s.call(ctx, "GET", "/artists/"+url.PathEscape(id)+"/albums", url.Values{"include_groups": {"album,single"}, "limit": {"10"}}, nil, &p); err != nil {
		return spItem{}, err
	}
	l := p.list()
	if len(l) == 0 {
		return spItem{}, errors.New("Da finde ich keine Veröffentlichung.")
	}
	return slices.MaxFunc(l, func(a, b spItem) int { return strings.Compare(a.Release, b.Release) }), nil
}

var (
	reFavArtist = regexp.MustCompile(`(?i)lieblings(?:künstler|band|sänger|rapper|interpret)`)
	moods       = []struct {
		re    *regexp.Regexp
		query string
	}{
		{regexp.MustCompile(`(?i)entspann|chill|ruhig|relax`), "chill"},
		{regexp.MustCompile(`(?i)party|feier|tanz`), "party hits"},
		{regexp.MustCompile(`(?i)training|gym|workout|sport|motiv`), "workout motivation"},
		{regexp.MustCompile(`(?i)lern|konzentr|fokus|focus|arbeit`), "deep focus"},
		{regexp.MustCompile(`(?i)schlaf|einschlafen`), "sleep"},
		{regexp.MustCompile(`(?i)traurig|sad|liebeskummer`), "sad songs"},
		{regexp.MustCompile(`(?i)fröhlich|gute laune|glücklich|happy`), "gute laune"},
		{regexp.MustCompile(`(?i)gaming|zocken`), "gaming"},
		{regexp.MustCompile(`(?i)weihnacht`), "weihnachten"},
		{regexp.MustCompile(`(?i)romantisch|date`), "romantic"},
	}
)

func moodQuery(q string) string {
	if len(strings.Fields(q)) > 3 {
		return ""
	}
	for _, m := range moods {
		if m.re.MatchString(q) {
			return m.query
		}
	}
	return ""
}

// find übersetzt "One More Time von Daft Punk", "Daft Punk", "entspannte" oder
// den Namen einer eigenen Playlist in etwas, das Spotify abspielen kann.
func (s *spotify) find(ctx context.Context, q string) ([]string, error) {
	if q == "liked" {
		var p struct {
			Items []struct{ Track *spItem }
		}
		if err := s.call(ctx, "GET", "/me/tracks", url.Values{"limit": {"50"}}, nil, &p); err != nil {
			return nil, err
		}
		var uris []string
		for _, i := range p.Items {
			if i.Track != nil && strings.HasPrefix(i.Track.URI, "spotify:track:") {
				uris = append(uris, i.Track.URI)
			}
		}
		if len(uris) == 0 {
			return nil, errors.New("Du hast bei Spotify noch keine Lieblingssongs.")
		}
		return uris, nil
	}
	if reFavArtist.MatchString(q) {
		t, err := s.top(ctx, "artists", 1)
		if err != nil {
			return nil, err
		}
		if len(t) > 0 {
			return []string{t[0].URI}, nil
		}
	}
	key := simplify(q)
	if own, err := s.playlists(ctx); err == nil && len(key) > 2 {
		for _, p := range own {
			if simplify(p.Name) == key {
				return []string{p.URI}, nil
			}
		}
	}
	if m := moodQuery(q); m != "" {
		r, err := s.search(ctx, m, "playlist")
		if err != nil {
			return nil, err
		}
		if l := r["playlist"]; len(l) > 0 {
			return []string{l[0].URI}, nil
		}
	}
	query := q
	if i := strings.LastIndex(strings.ToLower(q), " von "); i > 0 {
		query = q[:i] + " " + q[i+5:]
	}
	r, err := s.search(ctx, query, "track,artist,album")
	if err != nil {
		return nil, err
	}
	for _, kind := range []string{"artist", "track", "album"} {
		for _, i := range r[kind] {
			if simplify(i.Name) == key {
				return []string{i.URI}, nil
			}
		}
	}
	for _, kind := range []string{"track", "artist", "album"} {
		if l := r[kind]; len(l) > 0 {
			return []string{l[0].URI}, nil
		}
	}
	return nil, fmt.Errorf("„%s“ finde ich bei Spotify nicht.", q)
}

var (
	reNewest    = regexp.MustCompile(`(?i)^(?:den |das |die )?neue(?:ste[nrs]?|[nrs]?) +(?:song|lied|track|single|album|musik) +von +(.+)$`)
	errFallback = errors.New("über das Fenster versuchen")
)

// playText ist der Weg für gesprochene Musikwünsche.
func (s *spotify) playText(ctx context.Context, q string) (string, error) {
	var uris []string
	var err error
	if m := reNewest.FindStringSubmatch(q); m != nil {
		var i spItem
		if i, err = s.newest(ctx, strings.TrimPrefix(m[1], "meinem ")); err == nil {
			uris = []string{i.URI}
		}
	} else if q != "" {
		uris, err = s.find(ctx, q)
	}
	if err != nil {
		return "", err
	}
	t, err := s.play(ctx, uris...)
	if q == "" && err != nil && ctx.Err() == nil { // nichts zum Fortsetzen da
		if uris, e := s.find(ctx, "liked"); e == nil {
			t, err = s.play(ctx, uris...)
		}
	}
	if errors.Is(err, errPremium) || errors.Is(err, errNoDevice) {
		log.Print("Spotify: ", err)
		return "", errFallback
	}
	return t, err
}

func listing(items []spItem) string {
	var b strings.Builder
	for _, i := range items {
		fmt.Fprintf(&b, "%s | %s\n", i.label(), i.URI)
	}
	return orElse(strings.TrimSpace(b.String()), "Nichts gefunden.")
}

// do ist das Werkzeug für Claude.
func (s *spotify) do(ctx context.Context, a Args) (Result, error) {
	if !s.connected() {
		return Result{}, errors.New("Spotify ist noch nicht verbunden. Der Nutzer kann das in den Einstellungen tun. Mit play_music geht einfaches Abspielen auch so.")
	}
	text := func(t string, err error) (Result, error) { return Result{Text: t}, err }
	uris := a.list("uris")
	switch a.str("action") {
	case "now":
		n, on, err := s.now(ctx)
		if err != nil || n == "" {
			return text("Es läuft nichts.", err)
		}
		return text(map[bool]string{true: "Läuft: ", false: "Pausiert: "}[on]+n, nil)
	case "search":
		r, err := s.search(ctx, a.str("query"), orElse(a.str("kind"), "track"))
		if err != nil {
			return Result{}, err
		}
		return text(listing(slices.Concat(r["track"], r["artist"], r["album"], r["playlist"])), nil)
	case "play":
		if len(uris) == 0 {
			return Result{}, errors.New("Es fehlen die uris.")
		}
		return text(s.play(ctx, uris...))
	case "queue":
		for _, u := range uris {
			if err := s.call(ctx, "POST", "/me/player/queue", url.Values{"uri": {u}}, nil, nil); err != nil {
				return Result{}, err
			}
		}
		return text("In der Warteschlange.", nil)
	case "playlists":
		l, err := s.playlists(ctx)
		return text(listing(l), err)
	case "create_playlist":
		if a.str("name") == "" {
			return Result{}, errors.New("Die Playlist braucht einen Namen.")
		}
		var p spItem
		if err := s.call(ctx, "POST", "/me/playlists", nil, map[string]any{"name": a.str("name"), "public": false, "description": "Von Jarvis erstellt"}, &p); err != nil {
			return Result{}, err
		}
		if err := s.addTo(ctx, p.ID, uris); err != nil {
			return Result{}, fmt.Errorf("Die Playlist ist angelegt, aber die Lieder fehlen noch: %w", err)
		}
		return text(fmt.Sprintf("Playlist „%s“ mit %d Liedern angelegt: %s", a.str("name"), len(uris), p.URI), nil)
	case "add_to_playlist":
		id := strings.TrimPrefix(a.str("playlist"), "spotify:playlist:")
		if id == "" || len(uris) == 0 {
			return Result{}, errors.New("Es fehlen playlist oder uris.")
		}
		return text(fmt.Sprintf("%d Lieder hinzugefügt.", len(uris)), s.addTo(ctx, id, uris))
	case "like":
		if len(uris) == 0 {
			var r struct{ Item *spItem }
			if err := s.call(ctx, "GET", "/me/player/currently-playing", nil, nil, &r); err != nil {
				return Result{}, err
			}
			if r.Item == nil {
				return Result{}, errors.New("Es läuft gerade nichts.")
			}
			uris = []string{r.Item.URI}
		}
		return text("Ist bei deinen Lieblingssongs.", s.call(ctx, "PUT", "/me/library", url.Values{"uris": {strings.Join(uris[:min(40, len(uris))], ",")}}, nil, nil))
	case "top_artists", "top_tracks":
		l, err := s.top(ctx, strings.TrimPrefix(a.str("action"), "top_"), 20)
		return text(listing(l), err)
	case "newest":
		i, err := s.newest(ctx, a.str("query"))
		return text(fmt.Sprintf("%s (%s) | %s", i.label(), i.Release, i.URI), err)
	}
	return Result{}, errors.New("Unbekannte Spotify-Aktion.")
}

func (s *spotify) addTo(ctx context.Context, playlist string, uris []string) error {
	for part := range slices.Chunk(uris, 100) {
		if err := s.call(ctx, "POST", "/playlists/"+url.PathEscape(playlist)+"/items", nil, map[string]any{"uris": part}, nil); err != nil {
			return err
		}
	}
	return nil
}
