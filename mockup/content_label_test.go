package mockup

import "testing"

func TestTextLabel_NamesFactsByWhatTheySay(t *testing.T) {
	cases := []struct{ text, class, want string }{
		{"£3.40", "", "Price"},
		{"From £38", "", "Price"},
		{"10 pts", "", "Price"},
		{"7:30 pm", "", "Time"},
		{"Tuesday 6:30pm", "", "Time"},
		{"Saturday, 14 June", "", "Date"},
		{"07700 900 412", "", "Phone"},
		{"hello@rosascakes.co.uk", "", "Email"},
		{"Rosa's Cakes", "nav-brand", "Name"},
		{"Made in Bristol", "eyebrow", "Small label"},
		{"We bake one cake at a time.", "lead", "Intro"},
		{"We bake one cake at a time, every Saturday in June.", "", ""},
	}
	for _, c := range cases {
		if got := textLabel(c.text, c.class); got != c.want {
			t.Errorf("textLabel(%q, %q) = %q, want %q", c.text, c.class, got, c.want)
		}
	}
	if !interactiveTag("button", "") || !interactiveTag("a", "") || interactiveTag("a", "nav-brand") {
		t.Error("buttons and links keep their own labels; the brand is named")
	}
}

func TestKeyed_MarksWhereItsOwnLabelsBelong(t *testing.T) {
	doc := `<html><body><nav><a class="nav-brand" href="/">Rosa's Cakes</a></nav>
<h1>Cakes for Saturday</h1>
<p class="day">Sat</p>
<p data-label="Opening hours">Tue to Sat, 9 to 5</p>
<p>07700 900 412</p>
<a class="btn" href="/order">Order a cake</a>
<input placeholder="Your name"><input data-label="Your email" placeholder="you@example.test">
</body></html>`
	_, c := Keyed(doc, nil)
	want := map[string]string{
		"Rosa's Cakes": "fact", "Cakes for Saturday": "words", "Sat": "words",
		"Tue to Sat, 9 to 5": "", "07700 900 412": "fact", "Order a cake": "action",
		"Your name": "action", "you@example.test": "",
	}
	for _, f := range c.Fields {
		if w, ok := want[f.Text]; ok && f.Part != w {
			t.Errorf("%q (%s) part = %q, want %q", f.Text, f.Label, f.Part, w)
		}
		delete(want, f.Text)
	}
	for text := range want {
		t.Errorf("no field for %q", text)
	}
}
