package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Call ist ein erkannter Befehl: entweder eine Aktion oder eine fertige Antwort.
type Call struct {
	Name  string
	Args  Args
	Reply string
}

var (
	reWake   = regexp.MustCompile(`(?i)^(?:(?:hey|hallo|hi|ok|okay)[ ,]+)?jarvis[ ,.!:]*`)
	rePolite = regexp.MustCompile(`(?i)^(?:bitte|(?:kannst|könntest|würdest) du(?: mir)?(?: bitte)?(?: mal)?|mach mir(?: mal)?)[ ,]+`)
	reTail   = regexp.MustCompile(`(?i)[ ,]+(?:bitte|danke)$`)
	reAnd    = regexp.MustCompile(`(?i) +und(?: +(?:dann|danach))? +|, *(?:(?:dann|danach) +)?`)

	reOpen    = regexp.MustCompile(`(?i)^(?:öffne|öffnen|starte|start)(?: mal| mir| bitte)* +(?:(?:den|die|das|meinen|meine|mein) +)?(.+)$`)
	reOpen2   = regexp.MustCompile(`(?i)^mach(?:e)?(?: mal| mir| bitte)* +(?:(?:den|die|das|meinen|meine|mein) +)?(.+?) +(?:auf|an)$`)
	reOpen3   = regexp.MustCompile(`(?i)^(?:(?:den|die|das|meinen|meine|mein) +)?(.+?) +(?:öffnen|starten)$`)
	reClose   = regexp.MustCompile(`(?i)^(?:schließe?|schliess|beende)(?: mal| bitte)* +(?:(?:den|die|das|meinen|meine|mein) +)?(.+)$`)
	reClose2  = regexp.MustCompile(`(?i)^mach(?:e)?(?: mal| bitte)* +(?:(?:den|die|das) +)?(.+?) +zu$`)
	reClose3  = regexp.MustCompile(`(?i)^(?:(?:den|die|das) +)?(.+?) +(?:schließen|beenden)$`)
	reFolder  = regexp.MustCompile(`(?i)^(downloads?|dokumente|desktop|bilder|fotos|videos|musik)(?:[- ]?ordner)?$`)
	reDomain  = regexp.MustCompile(`(?i)^(?:[a-z0-9-]+\.)+[a-z]{2,}(?:/\S*)?$`)
	reVolSet  = regexp.MustCompile(`(?i)^(?:(?:stell|stelle|mach|setz|setze) +)?(?:die +)?(?:lautstärke|ton|musik)(?: +(?:auf|bei))? +(\d{1,3}) *(?:%|prozent)?$`)
	reVolUp   = regexp.MustCompile(`(?i)^(?:mach(?:e)?(?: es| das| die musik| den ton)? +)?(?:(viel|etwas|ein bisschen) +)?(lauter|leiser)$`)
	reMute    = regexp.MustCompile(`(?i)^(?:stumm|ton (?:aus|an)|stummschalten|(?:mach|schalte?) (?:den ton|es) (?:aus|an|stumm))$`)
	reNext    = regexp.MustCompile(`(?i)^(?:nächste[rs]?(?: (?:lied|titel|song|track))?|(?:lied|song|titel) überspringen|überspring(?:e|en)?(?: das lied)?|skip)$`)
	rePrev    = regexp.MustCompile(`(?i)^(?:vorherige[rs]?|letzte[rs]?|voriges?) (?:lied|titel|song|track)$`)
	reOn      = regexp.MustCompile(`(?i)^(?:such|suche|zeig|zeige|öffne)(?: mir| mal)* +(?:nach +)?(.+?) +(?:auf|bei|in|über) +(youtube|spotify|google maps|maps|amazon|google)(?: +ab)?$`)
	reOn2     = regexp.MustCompile(`(?i)^(?:such|suche)(?: mir| mal)* +(?:auf|bei|in) +(youtube|spotify|google maps|maps|amazon|google) +(?:nach +)?(.+)$`)
	reSearch  = regexp.MustCompile(`(?i)^(?:googel|google|googele|such|suche)(?: mir| mal)*(?: im internet)? +(?:nach +)?(.+)$`)
	reNav     = regexp.MustCompile(`(?i)^(?:navigiere?|route|bring mich) +(?:zu[rm]?|nach) +(.+)$`)
	reTime    = regexp.MustCompile(`(?i)^(?:wie spät ist es|wie viel uhr ist es|wieviel uhr ist es|uhrzeit)$`)
	reDate    = regexp.MustCompile(`(?i)^(?:welcher tag ist heute|welches datum (?:ist|haben wir) heute|der wievielte ist heute|datum|welchen tag haben wir(?: heute)?)$`)
	reTimer   = regexp.MustCompile(`(?i)^(?:(?:stell|stelle|starte|setz|setze|mach)(?: mir)? +)?(?:einen? +)?(?:timer|wecker)(?: +(?:auf|für|von|in|über))? +(.+)$`)
	reTimer2  = regexp.MustCompile(`(?i)^(?:(?:stell|stelle|starte|setz|setze)(?: mir)? +)?(?:einen? +)?(.+?)[- ]timer$`)
	reRemind  = regexp.MustCompile(`(?i)^erinner(?:e)? mich in (.+?(?:sekunden?|minuten?|stunden?))(?:,? +(?:an +(?:den +|die +|das +)?|daran,? +(?:dass +)?)?(.+))?$`)
	reTimerQ  = regexp.MustCompile(`(?i)^(?:wie lange (?:läuft|geht) (?:der|mein) timer(?: noch)?|(?:welche )?timer(?: anzeigen)?)$`)
	reTimerX  = regexp.MustCompile(`(?i)^(?:(?:stopp?e?|lösche?|beende) (?:den|die|alle|meinen) timer|timer (?:aus|stopp?|stoppen|löschen|abbrechen))$`)
	reNote    = regexp.MustCompile(`(?i)^(?:notiz|notiere?(?: dir| mir)?|merk(?:e)? dir(?:,? bitte)?|schreib(?:e)?(?: dir| mir)? auf)[ :,]+(?:dass +)?(.+)$`)
	reNotes   = regexp.MustCompile(`(?i)^(?:(?:zeig|zeige|lies)(?: mir)?(?: meine| die)? notizen(?: vor)?|meine notizen|was sind meine notizen)$`)
	reShot    = regexp.MustCompile(`(?i)^(?:(?:mach|mache|zeig|zeige)(?: mir| mal)* +)?(?:einen? +|meinen +|den +)?(?:screenshot|bildschirmfoto|bildschirm)$`)
	reDesk    = regexp.MustCompile(`(?i)^(?:(?:zeig|zeige)(?: mir)?(?: den)? desktop|(?:minimiere )?alles? (?:minimieren|weg)|minimiere alles?|desktop frei)$`)
	reStatus  = regexp.MustCompile(`(?i)^(?:(?:pc|computer|system)[- ]?status|wie (?:geht es|gehts|geht's) (?:dem|meinem) (?:pc|computer)|(?:wie voll ist (?:der|mein) )?akku(?:stand)?|status)$`)
	reWeather = regexp.MustCompile(`(?i)^(?:wie (?:ist|wird) (?:das |heute das )?wetter|wetter|regnet es|wie warm ist es|wie kalt ist es)(?: (?:heute|draußen|gerade|morgen))*(?: +in +(.+?))?(?: (?:heute|gerade|morgen))?$`)
	reLock    = regexp.MustCompile(`(?i)^(?:sperre?(?: (?:den|meinen))? (?:pc|computer|bildschirm)|(?:(?:den|meinen) )?(?:pc|computer|bildschirm) sperren)$`)
	reOff     = regexp.MustCompile(`(?i)^(?:(?:fahr|fahre)(?: (?:den|meinen))? (?:pc|computer|rechner) (?:runter|herunter)|(?:(?:den|meinen) )?(?:pc|computer|rechner) (?:runterfahren|herunterfahren|ausschalten|ausmachen|aus)|(?:mach|schalte?) (?:den|meinen) (?:pc|computer|rechner) aus|herunterfahren|runterfahren)$`)
	reRestart = regexp.MustCompile(`(?i)^(?:starte (?:den|meinen) (?:pc|computer|rechner) neu|(?:(?:den|meinen) )?(?:pc|computer|rechner) neu ?starten|neustart|neu ?starten)$`)
	reSleep   = regexp.MustCompile(`(?i)^(?:energie ?sparen|ruhezustand|standby|energiesparmodus|(?:versetz|versetze|schick|schicke) (?:den|meinen) (?:pc|computer) (?:in den (?:ruhezustand|standby|energiesparmodus)|schlafen))$`)
	reCancel  = regexp.MustCompile(`(?i)^(?:abbrechen|brich ab|nicht (?:herunterfahren|runterfahren)|herunterfahren abbrechen)$`)
	reHello   = regexp.MustCompile(`(?i)^(?:hallo|hi|hey|moin|servus|guten (?:morgen|tag|abend))$`)
	reThanks  = regexp.MustCompile(`(?i)^(?:danke|dankeschön|vielen dank|danke dir)$`)
	reHelp    = regexp.MustCompile(`(?i)^(?:hilfe|was kannst du(?: alles)?|befehle)$`)

	reThisWin   = regexp.MustCompile(`(?i)^(?:das |dieses |mein |aktuelle )*(?:fenster|programm)?$`)
	reBright    = regexp.MustCompile(`(?i)^(?:mach(?:e)? )?(?:den |die )?(?:bildschirm|helligkeit|monitor)? ?(heller|dunkler)$`)
	reBrightSet = regexp.MustCompile(`(?i)^(?:(?:stell|stelle|setz|setze|mach) )?(?:die )?helligkeit (?:auf )?(\d{1,3}) ?(?:%|prozent)?$`)
	reType      = regexp.MustCompile(`(?i)^(?:schreib|schreibe|tipp|tippe|diktiere?)[ :]+(.+)$`)

	reYes = regexp.MustCompile(`(?i)^(?:ja|jo|jep|jawohl|yes|ja,? bitte|ja,? mach(?: das)?|mach das|bestätigen|sicher|klar)$`)
	reNo  = regexp.MustCompile(`(?i)^(?:nein|nee|ne|nö|no|stopp?|abbrechen|lass (?:es|das)|doch nicht)$`)

	reAmount = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?|[a-zäöüß]+) *(sekunden?|sek|s|minuten?|min|stunden?|std|h)(?:$|[ ,])`)
)

var numberWords = map[string]float64{
	"ein": 1, "eine": 1, "einer": 1, "einen": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7,
	"acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12, "fünfzehn": 15, "zwanzig": 20, "dreißig": 30, "vierzig": 40,
	"fünfundvierzig": 45, "fünfzig": 50, "sechzig": 60, "neunzig": 90, "halbe": 0.5, "halben": 0.5, "anderthalb": 1.5, "eineinhalb": 1.5,
}

func parseSeconds(s string) int {
	total := 0.0
	for _, m := range reAmount.FindAllStringSubmatch(s, -1) {
		n, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
		if err != nil {
			var ok bool
			if n, ok = numberWords[strings.ToLower(m[1])]; !ok {
				return 0
			}
		}
		switch strings.ToLower(m[2])[0] {
		case 'm':
			n *= 60
		case 'h':
			n *= 3600
		case 's':
			if strings.HasPrefix(strings.ToLower(m[2]), "st") {
				n *= 3600
			}
		}
		total += n
	}
	return int(total)
}

var sites = map[string]string{
	"youtube": "https://www.youtube.com", "google": "https://www.google.com", "gmail": "https://mail.google.com",
	"netflix": "https://www.netflix.com", "tiktok": "https://www.tiktok.com", "instagram": "https://www.instagram.com",
	"amazon": "https://www.amazon.de", "twitch": "https://www.twitch.tv", "whatsapp": "https://web.whatsapp.com",
	"chatgpt": "https://chatgpt.com", "claude": "https://claude.ai", "wikipedia": "https://de.wikipedia.org",
	"google maps": "https://maps.google.com", "maps": "https://maps.google.com", "spotify": "https://open.spotify.com",
	"facebook": "https://www.facebook.com", "reddit": "https://www.reddit.com", "ebay": "https://www.ebay.de",
	"discord": "https://discord.com/app",
}

func cleanInput(s string) string {
	s = strings.TrimSpace(s)
	s = reWake.ReplaceAllString(s, "")
	s = strings.TrimRight(strings.TrimSpace(s), ".!? ")
	for {
		t := reTail.ReplaceAllString(rePolite.ReplaceAllString(s, ""), "")
		if t == s {
			return s
		}
		s = t
	}
}

const helpText = "Sag zum Beispiel: Öffne Spotify und spiel Musik. Spiel Daft Punk. Schließ Chrome. Mach das Fenster groß. Lautstärke auf 30. Schreib Hallo. Nächstes Lied. Timer 10 Minuten. Zeig den Bildschirm. Sperr den PC. Räum meine Downloads auf. Such die Datei Rechnung. Bereite meinen PC für einen Gaming-Abend vor."

// parseLocal versteht feste Befehle ohne Internet und ohne Kosten.
// nil heißt: nicht verstanden.
func (j *Jarvis) parseLocal(text string) []Call {
	text = cleanInput(text)
	if text == "" {
		return nil
	}
	for _, t := range []string{text, loosen(text)} {
		if all := j.parseParts(t); all != nil {
			return all
		}
	}
	if c, ok := j.parseOne(text); ok {
		return []Call{c}
	}
	return nil
}

// parseParts zerlegt "öffne Spotify und mach lauter", aber nur, wenn jeder
// Teil für sich klar ist.
func (j *Jarvis) parseParts(text string) []Call {
	parts := reAnd.Split(text, -1)
	if len(parts) < 2 {
		return nil
	}
	var all []Call
	opening := false
	for _, p := range parts {
		c, ok := j.parseOne(cleanInput(p))
		if !ok && opening {
			c, ok = j.openTarget(p) // "öffne Word und Excel"
		}
		if !ok {
			return nil
		}
		opening = c.Name == "open_app" || c.Name == "open_url" || c.Name == "open_folder"
		all = append(all, c)
	}
	return all
}

func (j *Jarvis) openTarget(t string) (Call, bool) {
	t = strings.TrimSpace(t)
	low := strings.ToLower(t)
	if m := reFolder.FindStringSubmatch(t); m != nil {
		n := strings.ToLower(m[1])
		switch n {
		case "download":
			n = "downloads"
		case "fotos":
			n = "bilder"
		}
		return Call{Name: "open_folder", Args: Args{"name": n}}, true
	}
	if _, ok := j.findApp(t); ok {
		return Call{Name: "open_app", Args: Args{"name": t}}, true
	}
	if u, ok := sites[low]; ok {
		return Call{Name: "open_url", Args: Args{"url": u}}, true
	}
	if reDomain.MatchString(t) {
		return Call{Name: "open_url", Args: Args{"url": low}}, true
	}
	return Call{}, false
}

// parseOne versucht den Satz erst wörtlich, dann ohne Füllwörter.
func (j *Jarvis) parseOne(t string) (Call, bool) {
	if c, ok := j.parseExact(t); ok {
		return c, true
	}
	if l := loosen(t); l != t && l != "" {
		return j.parseExact(l)
	}
	return Call{}, false
}

func (j *Jarvis) parseExact(t string) (Call, bool) {
	act := func(name string, a Args) (Call, bool) { return Call{Name: name, Args: a}, true }
	say := func(s string) (Call, bool) { return Call{Reply: s}, true }
	is := func(re *regexp.Regexp) bool { return re.MatchString(t) }
	site := func(s string) string {
		s = strings.ToLower(s)
		if s == "google maps" {
			return "maps"
		}
		return s
	}
	now := time.Now()

	switch {
	case is(reTime):
		return say(fmt.Sprintf("Es ist %s Uhr.", now.Format("15:04")))
	case is(reDate):
		return say("Heute ist " + germanDate(now) + ".")
	case is(reHello):
		name := j.cfg.View().Name
		if name != "" {
			name = ", " + name
		}
		return say("Hallo" + name + ". Was kann ich für dich tun?")
	case is(reThanks):
		return say("Gern geschehen.")
	case is(reHelp):
		return say(helpText)
	case is(reOff):
		return act("power", Args{"command": "shutdown"})
	case is(reRestart):
		return act("power", Args{"command": "restart"})
	case is(reSleep):
		return act("power", Args{"command": "sleep"})
	case is(reLock):
		return act("power", Args{"command": "lock"})
	case is(reCancel):
		return act("power", Args{"command": "cancel"})
	case is(reMute):
		return act("volume", Args{"mode": "mute"})
	case is(reNext):
		return act("media", Args{"command": "next"})
	case is(rePrev):
		return act("media", Args{"command": "previous"})
	case is(reTimerX):
		return act("timer_cancel", nil)
	case is(reTimerQ):
		return act("timer_list", nil)
	case is(reNotes):
		return act("notes_read", nil)
	case is(reShot):
		return act("look_at_screen", nil)
	case is(reDesk):
		return act("show_desktop", nil)
	case is(reStatus):
		return act("pc_status", nil)
	}
	for _, k := range keyPhrases {
		if k.re.MatchString(t) {
			return act("keys", Args{"name": k.name})
		}
	}
	for _, w := range windowPhrases {
		if m := w.re.FindStringSubmatch(t); m != nil {
			n := strings.TrimSpace(m[1])
			if reThisWin.MatchString(n) {
				n = ""
			}
			return act("window", Args{"command": w.name, "name": n})
		}
	}
	if m := reBright.FindStringSubmatch(t); m != nil {
		return act("brightness", Args{"mode": map[bool]string{true: "up", false: "down"}[strings.EqualFold(m[1], "heller")]})
	}
	if m := reBrightSet.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		return act("brightness", Args{"mode": "set", "value": n})
	}
	if m := reType.FindStringSubmatch(t); m != nil {
		return act("type_text", Args{"text": m[1]})
	}
	if m := reVolSet.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		return act("volume", Args{"mode": "set", "value": n})
	}
	if m := reVolUp.FindStringSubmatch(t); m != nil {
		v := map[string]int{"viel": 30, "etwas": 6, "ein bisschen": 6}[strings.ToLower(m[1])]
		return act("volume", Args{"mode": map[bool]string{true: "up", false: "down"}[strings.EqualFold(m[2], "lauter")], "value": v})
	}
	if m := reWeather.FindStringSubmatch(t); m != nil {
		return act("weather", Args{"city": m[1]})
	}
	if m := reRemind.FindStringSubmatch(t); m != nil {
		if s := parseSeconds(m[1]); s > 0 {
			return act("timer", Args{"seconds": s, "label": m[2]})
		}
	}
	for _, re := range []*regexp.Regexp{reTimer, reTimer2} {
		if m := re.FindStringSubmatch(t); m != nil {
			if s := parseSeconds(m[1]); s > 0 {
				return act("timer", Args{"seconds": s})
			}
		}
	}
	if reGaming.MatchString(t) && !reMusicAny.MatchString(t) {
		return act("gaming", nil)
	}
	if m := reTidy.FindStringSubmatch(t); m != nil {
		f := "downloads"
		if n := strings.ToLower(m[1] + m[2]); n == "desktop" || n == "schreibtisch" {
			f = "desktop"
		}
		return act("tidy", Args{"folder": f})
	}
	if m := reFile.FindStringSubmatch(t); m != nil {
		if v := strings.ToLower(m[1]); v == "öffne" || strings.HasPrefix(v, "zeig") {
			return act("open_file", Args{"query": m[2]})
		}
		return act("find_files", Args{"query": m[2]})
	}
	if m := reNote.FindStringSubmatch(t); m != nil {
		return act("note_add", Args{"text": m[1]})
	}
	if m := reNav.FindStringSubmatch(t); m != nil {
		return act("browser_search", Args{"query": m[1], "site": "maps"})
	}
	if c, ok := j.parseMusic(t); ok {
		return c, true
	}
	if m := reOn.FindStringSubmatch(t); m != nil {
		return act("browser_search", Args{"query": m[1], "site": site(m[2])})
	}
	if m := reOn2.FindStringSubmatch(t); m != nil {
		return act("browser_search", Args{"query": m[2], "site": site(m[1])})
	}
	for _, re := range []*regexp.Regexp{reOpen, reOpen2, reOpen3} {
		if m := re.FindStringSubmatch(t); m != nil {
			if c, ok := j.openTarget(m[1]); ok {
				return c, true
			}
		}
	}
	for _, re := range []*regexp.Regexp{reClose, reClose2, reClose3} {
		if m := re.FindStringSubmatch(t); m != nil && len(strings.Fields(m[1])) <= 3 {
			return act("close_app", Args{"name": m[1]})
		}
	}
	if m := reSearch.FindStringSubmatch(t); m != nil {
		return act("browser_search", Args{"query": m[1], "site": "google"})
	}
	return j.knownTarget(t) // nur "Spotify" oder "YouTube" heißt: öffnen
}

func germanDate(t time.Time) string {
	days := []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
	months := []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}
	return fmt.Sprintf("%s, der %d. %s %d", days[t.Weekday()], t.Day(), months[t.Month()-1], t.Year())
}

type phrase struct {
	re   *regexp.Regexp
	name string
}

func ph(name, re string) phrase { return phrase{regexp.MustCompile(`(?i)^(?:` + re + `)$`), name} }

var keyPhrases = []phrase{
	ph("copy", `kopier(?:e|en)?(?: das)?|strg c`), ph("paste", `(?:füge? (?:das |es )?ein|einfügen)|strg v`), ph("cut", `ausschneiden|schneid(?:e)? (?:das )?aus`),
	ph("undo", `rückgängig(?: machen)?|mach (?:das |es )?rückgängig`), ph("redo", `wiederholen|wiederherstellen`), ph("save", `speicher(?:e|n)?(?: das)?(?: ab)?`),
	ph("select_all", `alles (?:markieren|auswählen)|markier(?:e)? alles`), ph("new_tab", `(?:öffne )?(?:einen )?neue[rn]? tab(?: öffnen)?`),
	ph("close_tab", `(?:schließe? (?:den |diesen )?tab|tab (?:schließen|zu)|mach (?:den )?tab zu)`), ph("reopen_tab", `(?:letzten )?tab wieder(?:herstellen| öffnen)`),
	ph("next_tab", `nächster tab|tab wechseln|wechsel(?:e)? (?:den )?tab`), ph("refresh", `(?:seite )?(?:aktualisieren|neu laden)|lade (?:die )?seite neu`),
	ph("back", `(?:seite |geh )?zurück`), ph("fullscreen", `vollbild(?: an| aus)?|mach vollbild`), ph("zoom_in", `(?:zoom )?(?:reinzoomen|größer)|zoom rein`),
	ph("zoom_out", `rauszoomen|zoom raus|(?:zoom )?kleiner`), ph("page_down", `(?:scroll(?:e)?|geh) (?:runter|nach unten)|runterscrollen|weiter runter`),
	ph("page_up", `(?:scroll(?:e)?|geh) (?:hoch|nach oben)|hochscrollen|weiter hoch`), ph("enter", `(?:drück(?:e)? )?enter|abschicken|schick(?:e)? (?:es |das )?ab`),
	ph("escape", `(?:drück(?:e)? )?(?:escape|esc)`),
}

var windowPhrases = []phrase{
	ph("minimize", `(?:minimiere?|verkleinere?) (.+)`), ph("minimize", `(.+) (?:minimieren|verkleinern)`), ph("minimize", `mach(?:e)? (.*fenster|[^ ]+) klein`),
	ph("maximize", `(?:maximiere?|vergrößere?) (.+)`), ph("maximize", `(.+) (?:maximieren|vergrößern)`), ph("maximize", `mach(?:e)? (.*fenster|[^ ]+) groß`),
	ph("close", `(?:schließe?|schliess|mach) (das fenster|dieses fenster|fenster)(?: zu)?`), ph("close", `(fenster|das fenster) (?:schließen|zu)`),
	ph("left", `(?:schieb(?:e)? |pack(?:e)? |mach(?:e)? )?(.*?) ?(?:nach |auf die )links?(?: seite)?`), ph("right", `(?:schieb(?:e)? |pack(?:e)? |mach(?:e)? )?(.*?) ?(?:nach |auf die )rechts?(?: seite)?`),
	ph("focus", `(?:wechsel(?:e)?|geh|spring(?:e)?) zu (.+)`), ph("focus", `(?:hol(?:e)?|bring(?:e)?) (.+) (?:nach vorne|in den vordergrund|her)`),
}
