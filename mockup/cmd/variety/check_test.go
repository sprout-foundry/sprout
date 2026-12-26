package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkHead = `<!doctype html><html><head><style>
body{margin:0;font:16px sans-serif}.box{padding:1rem 2rem}
.has-img>*{visibility:hidden}
</style></head><body>`

// Each page has one fault the checks name, at the window they are seen in.
func TestChecksFindEachFault(t *testing.T) {
	chrome, err := findChrome()
	if err != nil {
		if os.Getenv("SPROUT_REQUIRE_BROWSER") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	cases := []struct {
		name, body, kind string
	}{
		{"clean", `<div class="box"><h1>A quiet page</h1><p>Words with room around them.</p></div>`, ""},
		{"headline_low", `<div class="box"><div style="height:1400px;background:#ccc"></div><h1>Far down</h1></div>`, "headline_low"},
		{"masthead", `<header style="display:flex;flex-direction:column;align-items:center;padding:12px"><a href="#">Quick Vote</a>
			<nav style="display:flex;gap:24px"><a href="#">Results</a><a href="#">Vote</a></nav></header><div class="box"><h1>A centred name</h1></div>`, ""},
		{"sidebar", `<div style="display:grid;grid-template-columns:200px 1fr"><aside class="sidebar" style="display:flex;flex-direction:column;padding:1rem">
			<a href="#">Today</a><a href="#">Habits</a><a href="#">Progress</a></aside><main class="box"><h1>Today</h1><p>Three habits left.</p></main></div>`, ""},
		{"menu_rows", `<header style="display:flex;flex-direction:column;align-items:flex-start;padding:12px 2rem"><a href="#">Quick Vote</a>
			<nav style="display:flex;gap:24px"><a href="#">Results</a><a href="#">Vote</a></nav></header><div class="box"><h1>A wrapped menu</h1></div>`, "menu_rows"},
		{"too_wide", `<div class="box"><h1>Narrow</h1><div style="width:450px;height:20px;background:#abc"></div></div>`, "too_wide"},
		{"overlap", `<div class="box"><h1>Photos</h1><div style="display:grid;grid-template-columns:1fr 1fr;grid-template-rows:60px 60px">
			<div data-img="a" data-label="Photo of a lake" style="grid-column:span 2;height:110px"></div><div data-img="b" data-label="Photo of a hill" style="height:60px"></div></div></div>`, "overlap"},
		{"edge", `<p style="margin:0">Words that touch the side of the window</p>`, "edge"},
		{"covered", `<div class="box" style="position:relative"><h2>A covered heading</h2>
			<div style="position:absolute;inset:0;background:#345"></div></div>`, "covered"},
		{"grid_holes", `<div class="box"><h1>Tiles</h1><div class="mosaic" style="display:grid;grid-template-columns:repeat(3,100px);grid-auto-rows:80px;gap:4px">
			<div style="grid-row:span 2;background:#abc"></div><div style="background:#abc"></div><div style="background:#abc"></div><div style="background:#abc"></div></div></div>`, "grid_holes"},
		{"flat_picture", `<div class="box"><h1>Pictures</h1><div style="display:flex;align-items:flex-start"><div data-img="a" data-label="Photo of a lake"></div></div></div>`, "flat_picture"},
		{"hidden_by_picture", `<div class="box"><h1>Pictures</h1><div data-img="b" data-label="Photo of a field" style="height:200px"><p>Words inside the slot</p></div></div>`, "hidden_by_picture"},
		{"bar_chart", `<div class="box"><h1>Visits</h1><div style="display:flex;height:120px;gap:4px">
			<div style="flex:1;display:flex;flex-direction:column;justify-content:flex-end"><span style="display:block;height:60%;background:#345"></span><small>Mon</small></div>
			<div style="flex:1;display:flex;flex-direction:column;justify-content:flex-end"><span style="display:block;height:0%;background:#345"></span><small>Tue</small></div></div></div>`, ""},
		{"no_size", `<div class="box"><h1>Visits</h1><div style="display:flex;align-items:flex-end;height:120px;gap:4px">
			<div style="flex:1;display:flex;flex-direction:column"><span class="fill" style="width:100%;height:60%;background:#345"></span><small>Mon</small></div></div></div>`, "no_size"},
		{"no_size_value", `<div class="box"><h1>Paid in</h1><div class="mini-bars"><div><div class="bar" style="--v:45%"></div><span>Sep</span></div></div></div>`, "no_size"},
		{"tab_without_panel", `<div class="box"><h1>Week</h1><div data-tabs><button data-tab="a">A</button><button data-tab="b">B</button></div>
			<div><p>A's week</p></div><div data-panel="b" hidden><p>B's week</p></div></div>`, "tab_without_panel"},
		{"tabs", `<div class="box"><h1>Week</h1><div data-tabs><button data-tab="a">A</button><button data-tab="b">B</button></div>
			<div data-panel="a"><p>A's week</p></div><div data-panel="b" hidden><p>B's week</p></div></div>`, ""},
		{"unknown_token", `<style>.pad{padding:var(--space-4)}</style><div class="box pad"><h1>Spaced</h1><p>Words.</p></div>`, "unknown_token"},
		{"screen_low", `<div class="box"><h1>Home</h1><div style="height:1200px"></div></div>
			<section data-screen="home"><p class="box">Home screen</p></section><section data-screen="app"><p class="box">App screen</p></section>`, "screen_low"},
	}
	dir := t.TempDir()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, c.name+".html")
			if err := os.WriteFile(path, []byte(checkHead+c.body+`</body></html>`), 0o644); err != nil {
				t.Fatal(err)
			}
			faults, err := checkPage(context.Background(), chrome, path)
			if err != nil {
				t.Fatal(err)
			}
			var kinds []string
			for _, f := range faults {
				kinds = append(kinds, strings.TrimSuffix(f.Kind, "+pictures"))
			}
			if c.kind == "" {
				if len(faults) > 0 {
					t.Fatalf("a clean page has faults: %+v", faults)
				}
				return
			}
			for i, k := range kinds {
				if k == c.kind {
					if c.kind == "hidden_by_picture" && !strings.Contains(faults[i].Text, "Words inside the slot") {
						t.Fatalf("the hidden words are not named: %s", faults[i].Text)
					}
					return
				}
			}
			t.Fatalf("want a %s fault, got %+v", c.kind, faults)
		})
	}
}
