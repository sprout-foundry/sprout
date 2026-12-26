package kit

import (
	"math/rand/v2"
	"strings"
)

// Offer is what one draw may choose from instead of the whole catalogue:
// a few palettes, and a few whole looks, so two ideas do not settle on the
// same favourites. Either left empty lists the catalogue's own in full.
type Offer struct {
	Palettes []Palette
	Looks    []LookOption
	// Unfit are compositions for other kinds of idea (UnfitCompositions),
	// left out of the catalogue.
	Unfit map[string]bool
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
	if fit := IdeaCompositions(tokens); len(fit) > 0 {
		var fitting []string
		for _, k := range pool {
			if hasAny(kits[k].Compositions, fit) {
				fitting = append(fitting, k)
			}
		}
		if len(fitting) > 0 {
			pool = fitting
		}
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

// KitKinds is the "for …" part of one kit's description: the words that
// name what the kit is for. The charter names a kit by it.
func KitKinds(name string) string {
	about := strings.ToLower(kits[name].About)
	if i := strings.LastIndex(about, " for "); i >= 0 {
		about = about[i+len(" for "):]
	}
	return strings.TrimSuffix(strings.TrimSpace(about), ".")
}

// kitMatch counts the brief's words that name what a kit is for (the "for
// florists, family apps, …" end of its description), compared by stem so
// "family" matches "families".
func kitMatch(name string, tokens []string) int {
	return matches(stems(KitKinds(name)), tokens)
}

// lookMatch counts the words of the asked-for look ("cosy and warm") that
// the kit's whole description uses.
func lookMatch(name string, look []string) int {
	return matches(stems(strings.ToLower(kits[name].About)), look)
}

func matches(stems map[string]bool, words []string) int {
	n := 0
	for _, w := range words {
		if st := stem(strings.ToLower(w)); len(st) >= 4 && stems[st] {
			n++
		}
	}
	return n
}

func stems(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return (r < 'a' || r > 'z') && r != '\'' }) {
		out[stem(w)] = true
	}
	return out
}

// stem folds a plural to its singular: "families" and "family", "classes"
// and "class", "cakes" and "cake".
func stem(w string) string {
	w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "'")
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		return strings.TrimSuffix(w, "ies") + "y"
	case len(w) > 4 && (strings.HasSuffix(w, "sses") || strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "zes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes")):
		return strings.TrimSuffix(w, "es")
	case len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return strings.TrimSuffix(w, "s")
	}
	return w
}

// IdeaCompositions are the compositions with ForIdea words that the brief
// uses.
func IdeaCompositions(tokens []string) map[string]bool {
	out := map[string]bool{}
	for _, c := range comps {
		words := map[string]bool{}
		for _, w := range c.ForIdea {
			words[stem(w)] = true
		}
		for _, t := range tokens {
			if words[stem(strings.ToLower(t))] {
				out[c.ID] = true
				break
			}
		}
	}
	return out
}

// fitting is compositions without the offer's unfit ones.
func (o Offer) fitting(compositions []string) []string {
	if len(o.Unfit) == 0 {
		return compositions
	}
	var out []string
	for _, c := range compositions {
		if !o.Unfit[c] {
			out = append(out, c)
		}
	}
	return out
}

// UnfitCompositions are the compositions with ForIdea words that the brief
// does not use: a draw never offers them.
func UnfitCompositions(tokens []string) map[string]bool {
	fit := IdeaCompositions(tokens)
	out := map[string]bool{}
	for _, c := range comps {
		if len(c.ForIdea) > 0 && !fit[c.ID] {
			out[c.ID] = true
		}
	}
	return out
}

func hasAny(items []string, set map[string]bool) bool {
	for _, v := range items {
		if set[v] {
			return true
		}
	}
	return false
}

// noArtFor is the composition skip set: the art panel is never offered,
// and recent picks are left out when the kit has others.
func noArtFor(recent map[string]bool) map[string]bool {
	skip := map[string]bool{"art": true}
	for v := range recent {
		skip[v] = true
	}
	return skip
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
	return LookOptionsFor(kitIDs, nil, recent, rng)
}

// LookOptionsFor is LookOptions for a brief of these words: a kit with a
// composition the brief names (IdeaCompositions) is offered with it, and
// a composition with ForIdea words the brief does not use is never offered.
func LookOptionsFor(kitIDs, tokens []string, recent map[string]bool, rng *rand.Rand) []LookOption {
	fit := IdeaCompositions(tokens)
	never := UnfitCompositions(tokens)
	never["art"] = true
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
	// skip is sticky unless it would empty the pool, in which case the
	// item is offered anyway. The art panel and compositions for other
	// kinds of idea are never offered, even as a fallback.
	pick := func(kind string, items []string, skip map[string]bool) string {
		var pool []string
		for _, v := range items {
			if kind == "c:" && never[v] {
				continue
			}
			if !skip[v] {
				pool = append(pool, v)
			}
		}
		if len(pool) == 0 {
			for _, v := range items {
				if kind == "c:" && never[v] {
					continue
				}
				pool = append(pool, v)
			}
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
	if recent == nil {
		recent = map[string]bool{}
	}
	out := make([]LookOption, 0, len(kitIDs))
	for _, k := range kitIDs {
		comps := kits[k].Compositions
		skip := noArtFor(recent)
		if hasAny(comps, fit) {
			var fitting []string
			for _, v := range comps {
				if fit[v] {
					fitting = append(fitting, v)
				}
			}
			comps, skip = fitting, nil
		}
		o := LookOption{
			Kit:         k,
			Composition: pick("c:", comps, skip),
			Font:        pick("f:", kits[k].Fonts, recent),
		}
		// A kit whose composition cannot be filled is dropped from the
		// offer rather than emitted with one.
		if o.Composition == "" || o.Font == "" {
			continue
		}
		if rng.IntN(3) > 0 {
			o.Surface = pick("s:", kits[k].Surfaces, recent)
		}
		out = append(out, o)
	}
	return out
}
