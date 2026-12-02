package kit

import (
	"math/rand/v2"
	"strings"
)

// Offer is what one draw may choose from: a few palettes, kits and
// first-screen compositions instead of the whole catalogue, so two ideas
// do not settle on the same favourites.
type Offer struct {
	Palettes     []Palette
	Kits         []string
	Compositions []string
	Fonts        []string
	Surfaces     []string
}

// KitShortlist picks n kits for a draw: the kit that best matches the look
// the person asked for and the brief's words, then others at random.
// Avoided kits (the person's recent ones) are left out unless nothing else
// is left.
func KitShortlist(tokens, look []string, avoid map[string]bool, rng *rand.Rand, n int) []string {
	pool := make([]string, 0, len(kitNames))
	for _, k := range kitNames {
		if !avoid[k] {
			pool = append(pool, k)
		}
	}
	if len(pool) == 0 {
		pool = append(pool, kitNames...)
	}
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	best, bestScore := -1, 0
	for i, k := range pool {
		if s := kitMatch(k, tokens) + 2*lookMatch(k, look); s > bestScore {
			best, bestScore = i, s
		}
	}
	if best > 0 {
		pool[0], pool[best] = pool[best], pool[0]
	}
	if len(pool) > n {
		pool = pool[:n]
	}
	return pool
}

// kitMatch counts the brief's words that name what a kit is for (the "for
// florists, family apps, …" end of its description), compared by stem so
// "family" matches "families".
func kitMatch(name string, tokens []string) int {
	suits := map[string]bool{}
	about := strings.ToLower(kits[name].About)
	if i := strings.LastIndex(about, " for "); i >= 0 {
		about = about[i:]
	}
	for _, w := range strings.FieldsFunc(about, func(r rune) bool { return (r < 'a' || r > 'z') && r != '\'' }) {
		if st := stem(w); len(st) >= 4 {
			suits[st] = true
		}
	}
	score := 0
	for _, t := range tokens {
		if suits[stem(t)] {
			score++
		}
	}
	return score
}

// lookMatch counts the words of the asked-for look ("cosy and warm") that
// the kit's whole description uses.
func lookMatch(name string, look []string) int {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(kits[name].About), func(r rune) bool { return r < 'a' || r > 'z' }) {
		words[stem(w)] = true
	}
	score := 0
	for _, w := range look {
		if st := stem(strings.ToLower(w)); len(st) >= 4 && words[st] {
			score++
		}
	}
	return score
}

func stem(w string) string {
	w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "'")
	for _, suffix := range []string{"ies", "es", "s"} {
		if strings.HasSuffix(w, suffix) && len(w)-len(suffix) >= 4 {
			w = strings.TrimSuffix(w, suffix)
			if suffix == "ies" {
				w += "y"
			}
			break
		}
	}
	return w
}

// LookOption is one whole look a new design may take: a kit with a
// first-screen composition, heading font and page surface of its own
// ("" is a plain page).
type LookOption struct {
	Kit, Composition, Font, Surface string
}

// LookOptions dresses each offered kit as a whole look. Items many kits
// share (a common composition or font) are picked less often than ones
// only a few have, so the looks do not converge on the same few; recent
// ones and the art panel are left out while a kit has others.
func LookOptions(kitIDs []string, recent map[string]bool, rng *rand.Rand) []LookOption {
	shared := map[string]int{}
	for _, k := range kitNames {
		for _, v := range kits[k].Compositions {
			shared["c:"+v]++
		}
		for _, v := range kits[k].Fonts {
			shared["f:"+v]++
		}
		for _, v := range kits[k].Surfaces {
			shared["s:"+v]++
		}
	}
	pick := func(kind string, items []string, skip map[string]bool) string {
		var pool []string
		for _, v := range items {
			if !skip[v] {
				pool = append(pool, v)
			}
		}
		if len(pool) == 0 {
			pool = items
		}
		if len(pool) == 0 {
			return ""
		}
		total := 0.0
		for _, v := range pool {
			total += 1 / float64(max(shared[kind+v], 1))
		}
		r := rng.Float64() * total
		for _, v := range pool {
			if r -= 1 / float64(max(shared[kind+v], 1)); r <= 0 {
				return v
			}
		}
		return pool[len(pool)-1]
	}
	noArt := map[string]bool{"art": true}
	for v := range recent {
		noArt[v] = true
	}
	out := make([]LookOption, 0, len(kitIDs))
	for _, k := range kitIDs {
		o := LookOption{
			Kit:         k,
			Composition: pick("c:", kits[k].Compositions, noArt),
			Font:        pick("f:", kits[k].Fonts, recent),
		}
		if rng.IntN(3) > 0 {
			o.Surface = pick("s:", kits[k].Surfaces, recent)
		}
		out = append(out, o)
	}
	return out
}

// OfferOf is the catalogue offer that lists the looks' parts.
func OfferOf(palettes []Palette, looks []LookOption) Offer {
	o := Offer{Palettes: palettes}
	for _, l := range looks {
		o.Kits = appendNew(o.Kits, l.Kit)
		o.Compositions = appendNew(o.Compositions, l.Composition)
		o.Fonts = appendNew(o.Fonts, l.Font)
		o.Surfaces = appendNew(o.Surfaces, l.Surface)
	}
	return o
}

func appendNew(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
