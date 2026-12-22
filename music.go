package main

import (
	"regexp"
	"strings"
)

var (
	rePlayA    = regexp.MustCompile(`(?i)^(?:spiel|spiele|spielst|play|hör|höre|starte) +(.+?)(?: +(?:ab|an))?$`)
	rePlayB    = regexp.MustCompile(`(?i)^(.+?) +(?:abspielen|spielen|hören|anhören|laufen lassen)$`)
	rePlayC    = regexp.MustCompile(`(?i)^(?:mach|mache|schalte?|leg|lege) +(.+?) +(?:an|auf)$`)
	rePlayD    = regexp.MustCompile(`(?i)^((?:etwas |ein bisschen )?musik|musik +(?:an|bitte)|.*(?:lieblings(?:songs|lieder|musik)|playlist)) *(?:an)?$`)
	reService  = regexp.MustCompile(`(?i)(?:^| +)(?:auf|bei|über|in|mit|von) +(spotify|youtube)$|^(spotify|youtube)$`)
	reMusicAny = regexp.MustCompile(`(?i)musik|song|lied|playlist|album|radio|spotify|sound|mucke|\bbeats?\b`)
	reNoTitle  = regexp.MustCompile(`(?i)^(?:ich|du|wir|er|kannst|dass?|bitte) |öffnen|starten`)
	reLiked    = regexp.MustCompile(`(?i)lieblings|gelikte|liked`)
	reFillMus  = regexp.MustCompile(`(?i)^(?:mir|mal|bitte|gerne?|jetzt|was|etwas|irgendwas|irgendeine?n?|ein bisschen|bisschen|ein paar|gute|coole|meine|die|der|das|den|eine?n?|von|musik|mucke|songs?|lied(?:er)?|playlist|album)(?: +|$)`)
	reStopMus  = regexp.MustCompile(`(?i)^(?:pause|pausieren?|stopp?|(?:mach|schalte?|dreh) (?:die |das |den )?(?:musik|video|lied|song|spotify) aus|(?:musik|video|spotify|lied) (?:aus|stoppen?|pausieren|anhalten|pause)|(?:stopp?e?|pausiere|halte?) (?:die |das |den )?(?:musik|video|lied|song|spotify)(?: an)?)$`)
	reGoOn     = regexp.MustCompile(`(?i)^(?:weiter|weiterspielen|play|(?:mach |spiel |spiele )?(?:die )?musik weiter(?:spielen)?|spiel weiter|fortsetzen)$`)
)

// parseMusic versteht alles rund um "spiel ...".
func (j *Jarvis) parseMusic(t string) (Call, bool) {
	switch {
	case reStopMus.MatchString(t):
		return Call{Name: "media", Args: Args{"command": "pause"}}, true
	case reGoOn.MatchString(t):
		return Call{Name: "media", Args: Args{"command": "play"}}, true
	}
	if reNot.MatchString(t) {
		return Call{}, false
	}
	rest, sure := "", false
	if m := rePlayA.FindStringSubmatch(t); m != nil {
		rest, sure = m[1], !strings.HasPrefix(strings.ToLower(t), "starte") && !strings.HasPrefix(strings.ToLower(t), "hör")
	} else if m := rePlayB.FindStringSubmatch(t); m != nil {
		rest, sure = m[1], !strings.HasSuffix(strings.ToLower(t), " spielen") || reMusicAny.MatchString(m[1])
		if strings.Contains(rest, ",") || len(strings.Fields(rest)) > 7 || reNoTitle.MatchString(rest) {
			return Call{}, false // ein ganzer Satz, kein Titel
		}
	} else if m := rePlayC.FindStringSubmatch(t); m != nil {
		rest = m[1]
	} else if m := rePlayD.FindStringSubmatch(t); m != nil {
		rest = m[1]
	} else {
		return Call{}, false
	}
	if f := strings.TrimSpace(reFiller.ReplaceAllString(rest, " ")); f != "" {
		rest = f
	}
	if !sure && !reMusicAny.MatchString(rest) {
		return Call{}, false
	}
	// "mach Spotify an", "starte Spotify" heißt nur öffnen.
	if !sure && reService.MatchString(rest) && !strings.Contains(rest, " ") {
		return Call{}, false
	}
	if reLiked.MatchString(rest) && !reFavArtist.MatchString(rest) {
		return Call{Name: "play_music", Args: Args{"query": "liked"}}, true
	}
	service := "spotify"
	video := strings.Contains(strings.ToLower(rest), "video")
	if m := reService.FindStringSubmatch(rest); m != nil {
		service = strings.ToLower(m[1] + m[2])
		rest = strings.TrimSpace(reService.ReplaceAllString(rest, ""))
	} else if video {
		service = "youtube"
	}
	for {
		n := strings.TrimSpace(reFillMus.ReplaceAllString(rest, ""))
		if n == rest {
			break
		}
		// "Die Ärzte", "Das Model": Artikel gehören zum Namen, wenn sonst nur ein Wort bleibt.
		if regexp.MustCompile(`(?i)^(?:die|der|das) `).MatchString(rest) && len(strings.Fields(n)) == 1 && !reFillMus.MatchString(n) {
			break
		}
		rest = n
	}
	// "spiel Minecraft": ein installiertes Spiel, kein Lied.
	if a, ok := j.findApp(rest); ok && rest != "" && simplify(a.Name) == simplify(rest) && !reMusicAny.MatchString(t) {
		return Call{Name: "open_app", Args: Args{"name": rest}}, true
	}
	return Call{Name: "play_music", Args: Args{"query": rest, "service": service}}, true
}

/* ---------- lockere Sprache ---------- */

var (
	reLead   = regexp.MustCompile(`(?i)^(?:also|ey|äh|ähm|so|okay|ok|jetzt|und|dann|bitte|komm|hey|jarvis|du sollst|sollst du|du|kannst du|könntest du|kannste|würdest du|ich (?:will|möchte|würde gerne?|hätte gerne?|brauche)(?: jetzt)?(?:,? dass (?:du|er|jarvis))?|lass(?: uns| mich)?|bring mich (?:zu|auf)|geh (?:mal )?(?:auf|zu|in)|zeig(?:e)?(?: mir)?)[ ,]+`)
	reFiller = regexp.MustCompile(`(?i)(^| )(?:mal|bitte|doch|einfach|kurz|jetzt|eben|gerade|schnell|halt|irgendwie|für mich|mir)(?:,| |$)`)
	reSpaces = regexp.MustCompile(`\s+`)
	verbEnds = strings.NewReplacer("öffnest", "öffnen", "aufmachst", "öffnen", "aufmachen", "öffnen", "anmachst", "starten", "anmachen", "starten",
		"startest", "starten", "abspielst", "spielen", "spielst", "spielen", "zumachst", "schließen", "zumachen", "schließen", "schließt", "schließen",
		"ausmachst", "ausmachen", "lauter machst", "lauter", "leiser machst", "leiser", "lauter machen", "lauter", "leiser machen", "leiser")
)

func loosen(t string) string {
	for {
		n := strings.TrimSpace(reLead.ReplaceAllString(t, ""))
		n = strings.TrimSpace(reSpaces.ReplaceAllString(reFiller.ReplaceAllString(n, " "), " "))
		if n == t || n == "" {
			break
		}
		t = n
	}
	return verbEnds.Replace(t)
}

var (
	reNot      = regexp.MustCompile(`(?i)\b(?:nicht|kein|keine|keinen|nie|niemals)\b`)
	reWantOpen = regexp.MustCompile(`(?i)öffn|aufmach|anmach|start|(?:^| )(?:mach|auf|geh|zeig|an)(?: |$)`)
	reWantPlay = regexp.MustCompile(`(?i)spiel|hör|mach|start|(?:^| )(?:an|play)(?: |$)`)
)

// guess rät bei freien Sätzen anhand von Stichwörtern, aber nur Harmloses:
// etwas öffnen, Musik, Lautstärke. Nie schließen, tippen oder herunterfahren.
func (j *Jarvis) guess(text string) []Call {
	t := loosen(cleanInput(text))
	words := strings.Fields(strings.Trim(t, ",.!?"))
	if len(words) == 0 || len(words) > 14 || reNot.MatchString(t) {
		return nil
	}
	var calls []Call
	if reWantOpen.MatchString(t) {
		seen := map[string]bool{}
		for i := 0; i < len(words); i++ {
			for n := min(3, len(words)-i); n > 0; n-- {
				c, ok := j.knownTarget(strings.Trim(strings.Join(words[i:i+n], " "), ",.!?"))
				if ok {
					if k := c.Args.str("name") + c.Args.str("url"); !seen[k] {
						seen[k] = true
						calls = append(calls, c)
					}
					i += n - 1
					break
				}
			}
		}
	}
	if reMusicAny.MatchString(t) && reWantPlay.MatchString(t) && regexp.MustCompile(`(?i)musik|song|lied|playlist|mucke|spiel`).MatchString(t) {
		calls = append(calls, Call{Name: "play_music", Args: Args{"service": "spotify"}})
	}
	low := strings.ToLower(t)
	if strings.Contains(low, "lauter") {
		calls = append(calls, Call{Name: "volume", Args: Args{"mode": "up"}})
	} else if strings.Contains(low, "leiser") {
		calls = append(calls, Call{Name: "volume", Args: Args{"mode": "down"}})
	}
	return calls
}

// knownTarget ist strenger als openTarget: nur eindeutige Namen zählen.
func (j *Jarvis) knownTarget(s string) (Call, bool) {
	low := strings.ToLower(s)
	if len(low) < 3 {
		return Call{}, false
	}
	if _, ok := builtin[low]; ok {
		return Call{Name: "open_app", Args: Args{"name": s}}, true
	}
	if a, ok := j.findApp(s); ok && (simplify(a.Name) == simplify(s) || len(appAliases[low]) > 0) {
		return Call{Name: "open_app", Args: Args{"name": s}}, true
	}
	if u, ok := sites[low]; ok {
		return Call{Name: "open_url", Args: Args{"url": u}}, true
	}
	return Call{}, false
}
