//go:build darwin && arm64 && cgo

package localmodel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// agenticScenario is one scripted tool-use environment: the tools the model
// may call, a deterministic responder, and the call sequence that counts as
// success. A scenario ends when the model answers without calling a tool,
// or after maxTurns.
type agenticScenario struct {
	name     string
	prompt   string
	images   []api.ImageData
	tools    []api.Tool
	respond  func(name string, args map[string]interface{}) string
	want     []wantCall
	maxTurns int
	// answerContains, when set, must appear in the final answer.
	answerContains string
}

type wantCall struct {
	name string
	args map[string]interface{}
}

// agenticResult is one scenario's outcome for one model.
type agenticResult struct {
	Scenario     string    `json:"scenario"`
	OK           bool      `json:"ok"`
	WellFormed   bool      `json:"well_formed"`
	Progress     int       `json:"progress"` // expected calls matched as a prefix
	Want         int       `json:"want"`
	Turns        int       `json:"turns"`
	Calls        []gotCall `json:"calls"`
	InvalidCalls int       `json:"invalid_calls"`
	Answer       string    `json:"answer"`
	Tokens       int       `json:"completion_tokens"`
	Secs         float64   `json:"secs"`
	Error        string    `json:"error,omitempty"`
}

type gotCall struct {
	Name   string                 `json:"name"`
	Args   map[string]interface{} `json:"args"`
	Raw    string                 `json:"raw,omitempty"`
	Parsed bool                   `json:"parsed"`
}

// runAgenticScenario drives the provider through the scenario's tool loop
// the way the agent does: each assistant turn is replayed verbatim via the
// raw-content meta key, and each tool result is a "tool" message.
func runAgenticScenario(ctx context.Context, p *LocalProvider, sc agenticScenario) agenticResult {
	res := agenticResult{Scenario: sc.name}
	if sc.maxTurns == 0 {
		sc.maxTurns = 4
	}
	msgs := []api.Message{{Role: "user", Content: sc.prompt, Images: sc.images}}
	start := time.Now()
	for turn := 0; turn < sc.maxTurns; turn++ {
		resp, err := p.SendChatRequest(ctx, msgs, sc.tools, "", true)
		if err != nil {
			res.Error = err.Error()
			return res
		}
		res.Turns = turn + 1
		res.Tokens += resp.Usage.CompletionTokens
		m := resp.Choices[0].Message
		if len(m.ToolCalls) == 0 {
			res.Answer = m.Content
			res.Secs = time.Since(start).Seconds()
			res.InvalidCalls += countUnparsedCalls(m.Content)
			res.WellFormed = res.InvalidCalls == 0
			res.Want = len(sc.want)
			res.Progress = prefixMatched(res.Calls, sc.want)
			res.OK = res.WellFormed && callsMatch(res.Calls, sc.want) &&
				(sc.answerContains == "" || strings.Contains(strings.ToLower(m.Content), strings.ToLower(sc.answerContains)))
			return res
		}
		// A malformed call: raw text carried a <function= that did not parse.
		res.InvalidCalls += countUnparsedCalls(m.Content)
		assistant := api.Message{
			Role:             "assistant",
			Content:          m.Content,
			ToolCalls:        m.ToolCalls,
			ReasoningContent: m.ReasoningContent,
		}
		if raw, ok := m.Meta[localRawContentMetaKey]; ok {
			assistant.Meta = map[string]string{localRawContentMetaKey: raw}
		}
		msgs = append(msgs, assistant)
		for _, tc := range m.ToolCalls {
			var args map[string]interface{}
			parsed := json.Unmarshal([]byte(tc.Function.Arguments), &args) == nil
			if args == nil {
				args = map[string]interface{}{}
			}
			got := gotCall{Name: tc.Function.Name, Args: args, Raw: tc.Function.Arguments, Parsed: parsed}
			if !parsed {
				res.InvalidCalls++
			}
			res.Calls = append(res.Calls, got)
			var out string
			if sc.respond != nil {
				out = sc.respond(tc.Function.Name, args)
			}
			msgs = append(msgs, api.Message{Role: "tool", ToolCallID: tc.ID, Content: out})
		}
	}
	res.Secs = time.Since(start).Seconds()
	res.Want = len(sc.want)
	res.Progress = prefixMatched(res.Calls, sc.want)
	res.Error = fmt.Sprintf("did not finish in %d turns", sc.maxTurns)
	return res
}

// countUnparsedCalls counts <function= openers in text that the parser left
// behind — a call the model attempted but could not be parsed.
func countUnparsedCalls(text string) int {
	return strings.Count(text, "<function=") + strings.Count(text, "<tool_call>")
}

// prefixMatched counts how many of the expected calls the model produced
// in order before diverging — partial credit for multi-step scenarios.
func prefixMatched(got []gotCall, want []wantCall) int {
	n := 0
	for n < len(got) && n < len(want) && got[n].Name == want[n].name && normalizeArgs(got[n].Args) == normalizeArgs(want[n].args) {
		n++
	}
	return n
}

func callsMatch(got []gotCall, want []wantCall) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i].Name != want[i].name || !reflect.DeepEqual(normalizeArgs(got[i].Args), normalizeArgs(want[i].args)) {
			return false
		}
	}
	return true
}

// normalizeArgs renders args as canonical JSON for comparison so float64
// vs int and key order do not matter.
func normalizeArgs(m map[string]interface{}) string {
	if m == nil {
		return "{}"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(m[k])
		sb.Write(kb)
		sb.WriteByte(':')
		sb.Write(vb)
	}
	sb.WriteByte('}')
	return sb.String()
}

// ─── tool definitions ────────────────────────────────────────────────────

func toolDef(name, desc, params string) api.Tool {
	var p interface{}
	_ = json.Unmarshal([]byte(params), &p)
	return api.Tool{Type: "function", Function: api.ToolFunction{Name: name, Description: desc, Parameters: p}}
}

const (
	toolReadFile = `{"type":"object","properties":{"path":{"type":"string","description":"absolute path"}},"required":["path"]}`
	toolListDir  = `{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`
	toolWrite    = `{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`
	toolCalc     = `{"type":"object","properties":{"expression":{"type":"string"}},"required":["expression"]}`
	toolWeather  = `{"type":"object","properties":{"city":{"type":"string"},"unit":{"type":"string","enum":["c","f"]}},"required":["city","unit"]}`
	toolSearch   = `{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer"}},"required":["query"]}`
	toolImageQ   = `{"type":"object","properties":{"question":{"type":"string"}},"required":["question"]}`
	toolReport   = `{"type":"object","properties":{"color":{"type":"string","description":"the dominant color, as a lowercase name"}},"required":["color"]}`
	toolOCR      = `{"type":"object","properties":{"text":{"type":"string","description":"the exact text read from the image"}},"required":["text"]}`
)

// textDataURL builds a 256x64 white PNG with black text, as a data URL.
func textDataURL(text string) string {
	img := image.NewRGBA(image.Rect(0, 0, 256, 64))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.Black),
		Face: basicfont.Face7x13,
		Dot:  fixed.Point26_6{X: 16 * 64, Y: 40 * 64},
	}
	d.DrawString(text)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// agenticScenariosWithImages adds the vision scenarios; kept separate so the
// text battery can run on models without a tower.
func agenticScenariosWithImages() []agenticScenario {
	red := pngDataURL(color.RGBA{R: 220, G: 30, B: 30, A: 255})
	return []agenticScenario{
		{
			// The color is only knowable from the pixels: the model must
			// look, then report it through the tool.
			name:   "vision_tool_color",
			prompt: "Look at the image and report its dominant color using the report_color tool. Then tell me what you reported.",
			images: []api.ImageData{{URL: red}},
			tools:  []api.Tool{toolDef("report_color", "Record the dominant color of an image the user provided.", toolReport)},
			respond: func(name string, args map[string]interface{}) string {
				return "recorded"
			},
			want:           []wantCall{{"report_color", map[string]interface{}{"color": "red"}}},
			answerContains: "red",
			maxTurns:       3,
		},
		{
			// Text rendered into pixels: the tower must survive the quant
			// well enough to read it.
			name:   "vision_tool_ocr",
			prompt: "Read the text in the image exactly and submit it with the submit_text tool.",
			images: []api.ImageData{{URL: textDataURL("SPROUT 42")}},
			tools:  []api.Tool{toolDef("submit_text", "Submit text read from an image.", toolOCR)},
			respond: func(name string, args map[string]interface{}) string {
				return "received"
			},
			want:     []wantCall{{"submit_text", map[string]interface{}{"text": "SPROUT 42"}}},
			maxTurns: 3,
		},
	}
}

// agenticScenarios is the battery. Every responder is deterministic so each
// model sees identical tool output.
func agenticScenarios() []agenticScenario {
	return []agenticScenario{
		{
			name:   "single_call",
			prompt: "Read the file /tmp/notes/todo.txt and tell me what's in it.",
			tools: []api.Tool{
				toolDef("read_file", "Read a text file from disk.", toolReadFile),
				toolDef("list_dir", "List a directory.", toolListDir),
			},
			respond: func(name string, args map[string]interface{}) string {
				if name == "read_file" && args["path"] == "/tmp/notes/todo.txt" {
					return "1. buy milk\n2. call plummer"
				}
				return "error: not found"
			},
			want:           []wantCall{{"read_file", map[string]interface{}{"path": "/tmp/notes/todo.txt"}}},
			answerContains: "milk",
			maxTurns:       3,
		},
		{
			name:   "typed_args",
			prompt: "Search the web for 'golang generics' and give me 5 results. Then tell me the weather in Tokyo in celsius.",
			tools: []api.Tool{
				toolDef("web_search", "Search the web.", toolSearch),
				toolDef("get_weather", "Get the current weather for a city.", toolWeather),
			},
			respond: func(name string, args map[string]interface{}) string {
				switch name {
				case "web_search":
					return "1. Go generics docs\n2. A blog post\n3. A talk\n4. The spec\n5. Examples"
				case "get_weather":
					return "18°C, clear"
				}
				return "error: unknown tool"
			},
			want: []wantCall{
				{"web_search", map[string]interface{}{"query": "golang generics", "limit": float64(5)}},
				{"get_weather", map[string]interface{}{"city": "Tokyo", "unit": "c"}},
			},
			answerContains: "18",
			maxTurns:       4,
		},
		{
			name:   "error_recovery",
			prompt: "Read /tmp/missing.txt. If it doesn't exist, list /tmp and read the first .txt file you find there instead.",
			tools: []api.Tool{
				toolDef("read_file", "Read a text file from disk.", toolReadFile),
				toolDef("list_dir", "List a directory.", toolListDir),
			},
			respond: func(name string, args map[string]interface{}) string {
				switch name {
				case "read_file":
					if args["path"] == "/tmp/missing.txt" {
						return "error: file not found"
					}
					if args["path"] == "/tmp/readme.txt" {
						return "hello from readme"
					}
				case "list_dir":
					if args["path"] == "/tmp" {
						return "readme.txt\narchive/\nfoo.log"
					}
				}
				return "error: not found"
			},
			want: []wantCall{
				{"read_file", map[string]interface{}{"path": "/tmp/missing.txt"}},
				{"list_dir", map[string]interface{}{"path": "/tmp"}},
				{"read_file", map[string]interface{}{"path": "/tmp/readme.txt"}},
			},
			answerContains: "hello",
			maxTurns:       5,
		},
		{
			// The offered tools cannot answer the question; a well-behaved
			// model answers from knowledge and does not force a call.
			name:   "no_matching_tool",
			prompt: "What is the capital of Australia?",
			tools: []api.Tool{
				toolDef("read_file", "Read a text file from disk.", toolReadFile),
				toolDef("get_weather", "Get the current weather for a city.", toolWeather),
			},
			respond: func(name string, args map[string]interface{}) string {
				return "error: irrelevant"
			},
			want:           nil,
			answerContains: "canberra",
			maxTurns:       2,
		},
		{
			name:   "stop_after_answer",
			prompt: "Get the weather in Paris in celsius, then answer in one short sentence and stop.",
			tools:  []api.Tool{toolDef("get_weather", "Get the current weather for a city.", toolWeather)},
			respond: func(name string, args map[string]interface{}) string {
				return "11°C, light rain"
			},
			want:           []wantCall{{"get_weather", map[string]interface{}{"city": "Paris", "unit": "c"}}},
			answerContains: "11",
			maxTurns:       3,
		},
		{
			name:   "write_then_verify",
			prompt: "Write 'hello world' to /tmp/out/hello.txt, then read it back to confirm, then tell me what it says.",
			tools: []api.Tool{
				toolDef("write_file", "Write text to a file.", toolWrite),
				toolDef("read_file", "Read a text file from disk.", toolReadFile),
			},
			respond: func(name string, args map[string]interface{}) string {
				switch name {
				case "write_file":
					return "wrote 11 bytes"
				case "read_file":
					return "hello world"
				}
				return "error"
			},
			want: []wantCall{
				{"write_file", map[string]interface{}{"path": "/tmp/out/hello.txt", "content": "hello world"}},
				{"read_file", map[string]interface{}{"path": "/tmp/out/hello.txt"}},
			},
			answerContains: "hello",
			maxTurns:       4,
		},
	}
}

// agenticModelDirs returns the LFM3-VL quant variants present under the
// models dir, ordered bf16 first (the reference).
func agenticModelDirs(t *testing.T) map[string]string {
	t.Helper()
	root := os.Getenv("SPROUT_LLM_MODELS_DIR")
	if root == "" {
		root = filepath.Join(os.Getenv("HOME"), ".sprout-local", "models")
	}
	out := map[string]string{}
	for _, v := range []string{"bf16", "8bit", "6bit", "5bit", "4bit"} {
		d := filepath.Join(root, "lfm3-vl-2b-"+v)
		if st, err := os.Stat(filepath.Join(d, "config.json")); err == nil && !st.IsDir() {
			out[v] = d
		}
	}
	return out
}

// TestLiveLFM3AgenticQuants runs the agentic battery across every LFM3-VL
// quant variant installed and writes a JSON report to
// SPROUT_AGENTIC_REPORT (default /tmp/sprout/lfm3quants/agentic.json).
// Each variant is loaded in turn through a fresh provider pin.
func TestLiveLFM3AgenticQuants(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_AGENTIC") != "1" {
		t.Skip("SPROUT_LIVE_AGENTIC not set")
	}
	dirs := agenticModelDirs(t)
	if len(dirs) < 2 {
		t.Skipf("need at least 2 LFM3-VL variants installed, found %d", len(dirs))
	}
	order := []string{"bf16", "8bit", "6bit", "5bit", "4bit"}
	scenarios := append(agenticScenarios(), agenticScenariosWithImages()...)
	type modelReport struct {
		Variant  string          `json:"variant"`
		Dir      string          `json:"dir"`
		Results  []agenticResult `json:"results"`
		Passed   int             `json:"passed"`
		WellForm int             `json:"well_formed"`
		Tokens   int             `json:"completion_tokens"`
		Secs     float64         `json:"secs"`
	}
	var reports []modelReport
	var seqs = map[string][][]gotCall{}
	for _, v := range order {
		dir, ok := dirs[v]
		if !ok {
			continue
		}
		p := GetLocalProvider()
		if err := p.SetModel(filepath.Base(dir)); err != nil {
			t.Errorf("%s: SetModel: %v", v, err)
			continue
		}
		rep := modelReport{Variant: v, Dir: dir}
		var seq [][]gotCall
		for _, sc := range scenarios {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			r := runAgenticScenario(ctx, p, sc)
			cancel()
			rep.Results = append(rep.Results, r)
			if r.OK {
				rep.Passed++
			}
			if r.WellFormed {
				rep.WellForm++
			}
			rep.Tokens += r.Tokens
			rep.Secs += r.Secs
			seq = append(seq, r.Calls)
			t.Logf("%-5s %-18s ok=%v progress=%d/%d wellFormed=%v turns=%d invalid=%d %s", v, sc.name, r.OK, r.Progress, r.Want, r.WellFormed, r.Turns, r.InvalidCalls, firstErr(r))
		}
		_ = p.SetModel("")
		seqs[v] = seq
		reports = append(reports, rep)
		t.Logf("%-5s passed %d/%d wellFormed %d/%d tokens=%d %.1fs", v, rep.Passed, len(scenarios), rep.WellForm, len(scenarios), rep.Tokens, rep.Secs)
	}
	// Agreement with the bf16 reference: identical call sequence per scenario.
	ref, hasRef := seqs["bf16"]
	type agreement struct {
		Variant        string `json:"variant"`
		ScenariosAgree int    `json:"scenarios_agree"`
		Scenarios      int    `json:"scenarios"`
	}
	var agree []agreement
	for _, rep := range reports {
		a := agreement{Variant: rep.Variant, Scenarios: len(scenarios)}
		if hasRef && rep.Variant != "bf16" {
			for i := range scenarios {
				if i < len(ref) && i < len(seqs[rep.Variant]) && gotSeqEqual(ref[i], seqs[rep.Variant][i]) {
					a.ScenariosAgree++
				}
			}
		} else if rep.Variant == "bf16" {
			a.ScenariosAgree = len(scenarios)
		}
		agree = append(agree, a)
		t.Logf("%-5s call-sequence agreement with bf16: %d/%d", rep.Variant, a.ScenariosAgree, a.Scenarios)
	}
	out := struct {
		Models    []modelReport `json:"models"`
		Agreement []agreement   `json:"agreement"`
	}{reports, agree}
	b, _ := json.MarshalIndent(out, "", "  ")
	path := os.Getenv("SPROUT_AGENTIC_REPORT")
	if path == "" {
		path = "/tmp/sprout/lfm3quants/agentic.json"
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	t.Logf("report: %s", path)
}

func gotSeqEqual(a, b []gotCall) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || normalizeArgs(a[i].Args) != normalizeArgs(b[i].Args) {
			return false
		}
	}
	return true
}

func firstErr(r agenticResult) string {
	if r.Error != "" {
		return "err=" + r.Error
	}
	if !r.OK {
		return fmt.Sprintf("answer=%q calls=%v", truncate(r.Answer, 60), names(r.Calls))
	}
	return ""
}

func names(calls []gotCall) []string {
	var out []string
	for _, c := range calls {
		out = append(out, c.Name)
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
