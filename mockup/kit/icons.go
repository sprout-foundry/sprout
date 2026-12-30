package kit

import (
	"regexp"
	"sort"
	"strings"
)

var (
	builtIconRefRe = regexp.MustCompile("#i-(?:\\$\\{|[\"'`]\\s*\\+)")
	quotedNameRe   = regexp.MustCompile("[\"'`]([a-z0-9-]+)[\"'`]")
)

// IconsUsed lists the known icons a document references. A reference the
// page builds as it runs ("#i-" joined to a name from its data) names no icon
// itself, so then every known icon named in a quoted string counts as well.
func IconsUsed(doc string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if _, ok := icons[name]; ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, m := range iconRefRe.FindAllStringSubmatch(doc, -1) {
		add(m[1])
	}
	if builtIconRefRe.MatchString(doc) {
		for _, m := range quotedNameRe.FindAllStringSubmatch(doc, -1) {
			add(m[1])
		}
	}
	return out
}

// UnknownIcons lists the icons a document references that the kit does not
// have (they draw nothing), each with the kit's icons closest to it by name.
func UnknownIcons(doc string) map[string][]string {
	out := map[string][]string{}
	for _, m := range iconRefRe.FindAllStringSubmatch(doc, -1) {
		name := m[1]
		if _, ok := icons[name]; ok {
			continue
		}
		if _, seen := out[name]; !seen {
			out[name] = nearIcons(name, 4)
		}
	}
	return out
}

// nearIcons are up to n kit icons whose names share a word or a stem of at
// least three letters with name.
func nearIcons(name string, n int) []string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' })
	var out []string
	for _, known := range iconNamesSorted() {
		for _, w := range words {
			if len(w) >= 3 && (strings.Contains(known, w) || strings.Contains(w, strings.Split(known, "-")[0]) && len(strings.Split(known, "-")[0]) >= 3) {
				out = append(out, known)
				break
			}
		}
		if len(out) == n {
			break
		}
	}
	return out
}

func iconNamesSorted() []string {
	names := make([]string, 0, len(icons))
	for n := range icons {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
