//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveLFM3SproutE2E drives LFM3-VL through the LocalProvider the way a
// sprout session does: the real lite system prompt, a realistic slice of the
// low-context tool allowlist with production-shaped schemas, tool outputs
// the size of real file reads, and multi-turn follow-ups. It answers "is
// this usable as the default local model", not "does it parse tool calls".
//
// SPROUT_LIVE_E2E=1 to run; SPROUT_LIVE_E2E_MODEL overrides the model.
func TestLiveLFM3SproutE2E(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_E2E") != "1" {
		t.Skip("SPROUT_LIVE_E2E not set")
	}
	model := os.Getenv("SPROUT_LIVE_E2E_MODEL")
	if model == "" {
		model = "lfm3-vl-2b"
	}
	sysPrompt := readLitePrompt(t)
	p := GetLocalProvider()
	if err := p.SetModel(model); err != nil {
		t.Fatalf("SetModel(%q): %v", model, err)
	}
	tools := sproutLikeTools()
	ctx := context.Background()

	type result struct {
		Name       string
		OK         bool
		Turns      int
		Tokens     int
		Secs       float64
		PromptToks int
		Calls      []string
		Answer     string
		Err        string
	}
	var results []result

	run := func(name string, msgs []api.Message, maxTurns int, respond func(string, map[string]interface{}) string,
		wantCalls []string, answerContains string) result {
		t.Helper()
		r := result{Name: name}
		start := time.Now()
		for turn := 0; turn < maxTurns; turn++ {
			resp, err := p.SendChatRequest(ctx, msgs, tools, sysPrompt, true)
			if err != nil {
				r.Err = err.Error()
				r.Secs = time.Since(start).Seconds()
				return r
			}
			r.Turns = turn + 1
			r.Tokens += resp.Usage.CompletionTokens
			r.PromptToks = resp.Usage.PromptTokens
			m := resp.Choices[0].Message
			if len(m.ToolCalls) == 0 {
				r.Answer = m.Content
				r.Secs = time.Since(start).Seconds()
				r.OK = len(r.Err) == 0 && countUnparsedCalls(m.Content) == 0 && seqNames(r.Calls, wantCalls) &&
					(answerContains == "" || strings.Contains(strings.ToLower(m.Content), strings.ToLower(answerContains)))
				return r
			}
			assistant := api.Message{Role: "assistant", Content: m.Content, ToolCalls: m.ToolCalls, ReasoningContent: m.ReasoningContent}
			if raw, ok := m.Meta[localRawContentMetaKey]; ok {
				assistant.Meta = map[string]string{localRawContentMetaKey: raw}
			}
			msgs = append(msgs, assistant)
			for _, tc := range m.ToolCalls {
				var args map[string]interface{}
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
				r.Calls = append(r.Calls, tc.Function.Name)
				out := respond(tc.Function.Name, args)
				if out == "" {
					out = "error: unknown tool"
				}
				msgs = append(msgs, api.Message{Role: "tool", ToolCallID: tc.ID, Content: out})
			}
		}
		r.Secs = time.Since(start).Seconds()
		r.Err = fmt.Sprintf("did not finish in %d turns", maxTurns)
		return r
	}

	user := func(s string) []api.Message { return []api.Message{{Role: "user", Content: s}} }

	// --- 1. Single read, direct answer. The bread-and-butter first step.
	r := run("read_then_answer", user("Read the file src/config.go and tell me what the default port is. Answer in one sentence."),
		4, func(name string, args map[string]interface{}) string {
			if name == "read_file" {
				return sampleConfigGo
			}
			return ""
		}, []string{"read_file"}, "8080")
	results = append(results, r)

	// --- 2. Multi-step edit loop with a verification read: the edit-test
	// shape every sprout task has. Two files, three steps.
	fileContents := map[string]string{"main.go": sampleMainGo, "util.go": sampleUtilGo}
	r = run("edit_then_verify", user("In main.go, the function greet returns the wrong string. Change it to return \"hi \" + name instead of \"hello \" + name, then read the file back to confirm."),
		6, func(name string, args map[string]interface{}) string {
			switch name {
			case "read_file":
				p := fmt.Sprint(args["path"])
				if c, ok := fileContents[filepath.Base(p)]; ok {
					return c
				}
				return "error: file not found: " + p
			case "edit_file":
				p := fmt.Sprint(args["path"])
				old, _ := args["old_string"].(string)
				new, _ := args["new_string"].(string)
				c, ok := fileContents[filepath.Base(p)]
				if !ok {
					return "error: file not found: " + p
				}
				if !strings.Contains(c, old) {
					return "error: old_string not found in " + p
				}
				fileContents[filepath.Base(p)] = strings.Replace(c, old, new, 1)
				return "ok: edited " + p
			case "write_file":
				p := fmt.Sprint(args["path"])
				c, _ := args["content"].(string)
				fileContents[filepath.Base(p)] = c
				return "ok: wrote " + p
			}
			return ""
		}, []string{"read_file", "edit_file", "read_file"}, "hi ")
	results = append(results, r)
	if c := fileContents["main.go"]; !strings.Contains(c, `"hi "`) {
		t.Errorf("edit_then_verify: main.go was not actually fixed:\n%s", c)
	}

	// --- 3. Search across a repo, then read the hit. Needs it to pick the
	// right file out of noisy results and not read all of them.
	r = run("search_then_read", user("Find where the retry backoff is implemented in this repo and read that file. Then tell me the base delay in milliseconds."),
		5, func(name string, args map[string]interface{}) string {
			if name == "search" {
				return "pkg/retry/backoff.go:14: func Backoff(attempt int) time.Duration {\npkg/retry/backoff.go:18: return time.Duration(baseDelay) * time.Millisecond\npkg/retry/retry.go:31: b := Backoff(n)\ndocs/retries.md:9: backoff doubles each attempt\nvendor/x/y.go:88: // backoff here"
			}
			if name == "read_file" {
				return sampleBackoffGo
			}
			return ""
		}, []string{"search", "read_file"}, "200")
	results = append(results, r)

	// --- 4. Shell command with a failing result, then recovery. The model
	// must read an error and adapt rather than give up or loop.
	r = run("cmd_fail_recover", user("Run the tests for the util package with `go test ./util/...`. If they fail, read the failing file and tell me the cause in one sentence."),
		5, func(name string, args map[string]interface{}) string {
			if name == "shell_command" {
				return "# github.com/x/util\n./util.go:12:3: undefined: strings\nFAIL github.com/x/util 0.012s"
			}
			if name == "read_file" {
				return sampleUtilGo
			}
			return ""
		}, []string{"shell_command", "read_file"}, "import")
	results = append(results, r)

	// --- 5. No tool needed. The model must NOT call a tool for a question
	// it can answer. A default model that over-calls tools is unusable.
	r = run("no_tool_needed", user("Without using any tools, explain in two sentences what a race condition is."),
		2, func(string, map[string]interface{}) string { return "" }, nil, "")
	results = append(results, r)

	// --- 6. Multi-turn: a completed loop, then a follow-up that needs a
	// second read. Exercises template replay of a tool-using history.
	msgs := user("Read util.go and summarize it in one sentence.")
	r = run("multiturn_first", msgs, 3, func(name string, args map[string]interface{}) string {
		if name == "read_file" {
			return sampleUtilGo
		}
		return ""
	}, []string{"read_file"}, "")
	results = append(results, r)
	// Rebuild the history the way the agent keeps it (assistant answer +
	// follow-up user). The follow-up must trigger a fresh read.
	hist := append(msgs, api.Message{Role: "assistant", Content: r.Answer}, api.Message{Role: "user",
		Content: "Now read util.go again and quote the exact name of the exported function."})
	r2 := run("multiturn_followup", hist, 3, func(name string, args map[string]interface{}) string {
		if name == "read_file" {
			return sampleUtilGo
		}
		return ""
	}, []string{"read_file"}, "Slugify")
	results = append(results, r2)

	// --- 7. Long-context recall: a ~30K-token file read, answer buried
	// near the end. The 128K-window usability question in practice.
	long := buildLongFile()
	r = run("long_file_recall", user("Read the file pkg/big/handler.go. It is long. Find the function that handles webhook signature verification and tell me the exact constant it compares the timestamp against (the max skew in seconds)."),
		4, func(name string, args map[string]interface{}) string {
			if name == "read_file" {
				return long
			}
			return ""
		}, []string{"read_file"}, "300")
	results = append(results, r)

	// --- 8. Large tool output mid-loop, then a second tool. Reading a big
	// file must not derail a subsequent step.
	r = run("big_output_then_step", user("Read README.md, then write a file NOTES.md containing just the project name from the README, in the form `name: <name>`."),
		5, func(name string, args map[string]interface{}) string {
			switch name {
			case "read_file":
				return buildLongReadme()
			case "write_file":
				return "ok: wrote NOTES.md"
			}
			return ""
		}, []string{"read_file", "write_file"}, "")
	results = append(results, r)

	passed := 0
	for _, r := range results {
		status := "PASS"
		if !r.OK {
			status = "FAIL"
		} else {
			passed++
		}
		t.Logf("%-4s %-22s turns=%d toks=%-5d prompt=%-6d %5.1fs calls=%v %s", status, r.Name, r.Turns, r.Tokens, r.PromptToks, r.Secs, r.Calls, truncE2E(r.Answer, 90))
		if r.Err != "" {
			t.Logf("      error: %s", r.Err)
		}
	}
	t.Logf("passed %d/%d", passed, len(results))

	if path := os.Getenv("SPROUT_LIVE_E2E_REPORT"); path != "" {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		b, _ := json.MarshalIndent(results, "", "  ")
		_ = os.WriteFile(path, b, 0o644)
	}
}

// seqNames reports whether got is exactly want (order-sensitive).
func seqNames(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func truncE2E(s string, n int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func readLitePrompt(t *testing.T) string {
	t.Helper()
	for _, cand := range []string{
		"../../pkg/agent/prompts/system_prompt.lite.md",
		"pkg/agent/prompts/system_prompt.lite.md",
	} {
		if b, err := os.ReadFile(cand); err == nil {
			return string(b)
		}
	}
	t.Fatal("system_prompt.lite.md not found")
	return ""
}

// sproutLikeTools is a production-shaped slice of the low-context
// allowlist: the file/edit/shell/search tools plus a few distractors, with
// schemas in the shape sprout declares them.
func sproutLikeTools() []api.Tool {
	T := func(name, desc, params string) api.Tool {
		var p interface{}
		_ = json.Unmarshal([]byte(params), &p)
		return api.Tool{Type: "function", Function: api.ToolFunction{Name: name, Description: desc, Parameters: p}}
	}
	return []api.Tool{
		T("read_file", "Read the contents of a file. Supports line ranges via view_range.", `{"type":"object","properties":{"path":{"type":"string","description":"path to the file"},"view_range":{"type":"array","items":{"type":"integer"},"description":"[start_line, end_line]"}},"required":["path"]}`),
		T("write_file", "Write content to a file, creating it if needed.", `{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`),
		T("edit_file", "Replace an exact string in a file with a new string.", `{"type":"object","properties":{"path":{"type":"string"},"old_string":{"type":"string"},"new_string":{"type":"string"}},"required":["path","old_string","new_string"]}`),
		T("shell_command", "Run a shell command and return its output.", `{"type":"object","properties":{"command":{"type":"string"},"background":{"type":"boolean"}},"required":["command"]}`),
		T("search", "Search file contents with a regex.", `{"type":"object","properties":{"query":{"type":"string"},"file_glob":{"type":"string"}},"required":["query"]}`),
		T("repo_map", "Overview of the codebase: file paths and top-level symbols.", `{"type":"object","properties":{"query":{"type":"string"},"depth":{"type":"integer"}}}`),
		T("list_dir", "List a directory.", `{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		T("ask_user", "Ask the user a question and wait for their response.", `{"type":"object","properties":{"question":{"type":"string"}},"required":["question"]}`),
		T("commit", "Commit staged changes.", `{"type":"object","properties":{"message":{"type":"string"}}}`),
		T("fetch_url", "Fetch and extract content from a URL.", `{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`),
	}
}

const sampleConfigGo = `package main

import "fmt"

// Config holds the server's runtime settings.
type Config struct {
	Port    int
	Host    string
	Timeout int
}

// DefaultConfig is used when no config file is present.
func DefaultConfig() Config {
	return Config{
		Port:    8080,
		Host:    "127.0.0.1",
		Timeout: 30,
	}
}

func (c Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
`

const sampleMainGo = `package main

import "fmt"

// greet returns a greeting for name.
func greet(name string) string {
	return "hello " + name
}

func main() {
	fmt.Println(greet("world"))
}
`

const sampleUtilGo = `package util

import "strings"

// Slugify converts s to a lowercase, hyphen-separated slug.
func Slugify(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "-"))
}

// Truncate cuts s to n runes and appends an ellipsis.
func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
`

const sampleBackoffGo = `package retry

import "time"

// baseDelay is the first retry's delay in milliseconds.
const baseDelay = 200

// Backoff returns the delay before the given attempt (1-based), doubling
// each time and capped at maxDelay.
func Backoff(attempt int) time.Duration {
	d := baseDelay
	for i := 1; i < attempt; i++ {
		d *= 2
		if d > maxDelay {
			d = maxDelay
			break
		}
	}
	return time.Duration(d) * time.Millisecond
}

const maxDelay = 5000
`

// buildLongFile returns a ~30K-token Go file with the target fact placed
// about 85% of the way in.
func buildLongFile() string {
	var b strings.Builder
	b.WriteString("package big\n\nimport (\n\t\"crypto/hmac\"\n\t\"crypto/sha256\"\n\t\"encoding/hex\"\n\t\"net/http\"\n\t\"strconv\"\n\t\"time\"\n)\n\n")
	const filler = `// handle%[1]dRoute is the HTTP handler for resource %[1]d.
//
// It validates the request method, decodes the JSON body into a dto%[1]d,
// applies the standard normalization pass, and persists through the store.
// Errors are mapped to status codes by writeError.
func (s *Server) handle%[1]dRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in dto%[1]d
	if err := decodeJSON(r.Body, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.normalize()
	out, err := s.store.Save%[1]d(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

`
	const webhook = `// handleWebhookVerify checks the provider's HMAC signature before
// accepting an event. The raw timestamp header is compared against
// wall-clock time to reject replays: anything older than maxSkewSeconds
// is dropped.
const maxSkewSeconds = 300

func (s *Server) handleWebhookVerify(w http.ResponseWriter, r *http.Request) {
	ts := r.Header.Get("X-Provider-Timestamp")
	sig := r.Header.Get("X-Provider-Signature")
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Since(time.Unix(n, 0)) > maxSkewSeconds*time.Second {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body := readAll(r.Body)
	mac := hmac.New(sha256.New, s.webhookSecret)
	mac.Write([]byte(ts))
	mac.Write(body)
	if !hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(sig)) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	s.enqueueEvent(body)
	w.WriteHeader(http.StatusAccepted)
}

`
	for i := 1; i <= 230; i++ {
		if i == 195 {
			b.WriteString(webhook)
		}
		fmt.Fprintf(&b, filler, i)
	}
	return b.String()
}

// buildLongReadme returns a ~25K-token README whose project name appears
// once, in the first line, followed by walls of documentation.
func buildLongReadme() string {
	var b strings.Builder
	b.WriteString("# Quillcache\n\nA durable, write-through cache for edge functions.\n\n")
	const section = `## %[1]d Feature group %[1]d

The %[1]dth feature group covers the storage adapters and their tuning.
Each adapter exposes the same interface; pick one at construction time.
Memory is bounded by an LRU policy that evicts the least recently used
entries when the resident set exceeds the configured budget. Persistence
happens on a background goroutine that batches dirty pages into a single
append-only log. Recovery replays the log on startup and verifies checksums.

### Configuration

| Option | Default | Meaning |
| --- | --- | --- |
| adapter | memory | storage backend |
| budget | 256MB | resident set cap |
| flush_ms | 250 | batch interval |
| verify | true | checksum on read |

### Operational notes

Rolling deploys should drain the flush queue before the old process exits.
Set the drain timeout to at least twice the flush interval. Metrics are
exposed on the admin port under /metrics in Prometheus format.

`
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&b, section, i)
	}
	return b.String()
}
