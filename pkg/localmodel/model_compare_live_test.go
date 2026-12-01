//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	// inkling2 is not registered in production yet; the comparison needs it.
	_ "github.com/sprout-foundry/sinter/llm/inkling2"
)

// TestLiveModelCompare runs the same sprout-shaped agentic battery and a
// set of no-tool quality probes across several local models through the
// real LocalProvider, and writes a per-model scorecard. Gate:
// SPROUT_LIVE_COMPARE=1; models in SPROUT_LIVE_COMPARE_MODELS (comma-
// separated directory names); report in SPROUT_LIVE_COMPARE_REPORT.
//
// Scoring is outcome-based so legitimate variation in call order is not
// penalised: a scenario passes when the final answer carries the key fact
// (and the task state is right, where there is one) and the run finished
// inside the turn cap. Repeated identical calls are counted separately as
// perseveration, since that is the failure mode a small model shows most.
func TestLiveModelCompare(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_COMPARE") != "1" {
		t.Skip("SPROUT_LIVE_COMPARE not set")
	}
	models := strings.Split(os.Getenv("SPROUT_LIVE_COMPARE_MODELS"), ",")
	if len(models) == 0 || models[0] == "" {
		t.Skip("SPROUT_LIVE_COMPARE_MODELS not set")
	}
	sysPrompt := readLitePrompt(t)
	if p := os.Getenv("SPROUT_LIVE_COMPARE_SYSPROMPT"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("SPROUT_LIVE_COMPARE_SYSPROMPT: %v", err)
		}
		sysPrompt = string(b)
	}
	p := GetLocalProvider()
	ctx := context.Background()
	tools := sproutLikeTools()

	type sc struct {
		Name      string
		Turns     int
		Calls     []string
		Secs      float64
		PromptTks int
		Answer    string
		Err       string
		// Scores
		AnswerOK bool
		TaskOK   bool
		Looped   bool
	}
	type modelRes struct {
		Model         string
		LoadErr       string
		Agentic       []sc
		Quality       []sc
		AgenticOK     int
		QualityOK     int
		QualityScored int
		Loops         int
	}
	var all []modelRes

	// run drives one scenario to a final answer or the turn cap.
	run := func(r *sc, msgs []api.Message, maxTurns int, respond func(string, map[string]interface{}) string, answerRe string) []api.Message {
		start := time.Now()
		lastSame, lastCall := 0, ""
		for turn := 0; turn < maxTurns; turn++ {
			resp, err := p.SendChatRequest(ctx, msgs, tools, sysPrompt, true)
			r.Turns = turn + 1
			r.Secs = time.Since(start).Seconds()
			if err != nil {
				r.Err = err.Error()
				return msgs
			}
			r.PromptTks = resp.Usage.PromptTokens
			m := resp.Choices[0].Message
			if len(m.ToolCalls) == 0 {
				r.Answer = m.Content
				r.Secs = time.Since(start).Seconds()
				r.AnswerOK = answerRe != "" && regexp.MustCompile("(?i)"+answerRe).MatchString(m.Content)
				return msgs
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
				if tc.Function.Name == lastCall {
					lastSame++
				} else {
					lastSame, lastCall = 1, tc.Function.Name
				}
				if lastSame >= 3 {
					r.Looped = true
				}
				out := respond(tc.Function.Name, args)
				if out == "" {
					out = orientResult(tc.Function.Name, args)
				}
				msgs = append(msgs, api.Message{Role: "tool", ToolCallID: tc.ID, Content: out})
			}
		}
		r.Err = fmt.Sprintf("turn cap %d", maxTurns)
		return msgs
	}
	user := func(s string) []api.Message { return []api.Message{{Role: "user", Content: s}} }
	// noTools runs a pure question with NO tools available.
	noTools := func(r *sc, q string, answerRe string) {
		start := time.Now()
		resp, err := p.SendChatRequest(ctx, user(q), nil, sysPrompt, true)
		r.Turns, r.Secs = 1, time.Since(start).Seconds()
		if err != nil {
			r.Err = err.Error()
			return
		}
		r.PromptTks = resp.Usage.PromptTokens
		r.Answer = resp.Choices[0].Message.Content
		r.AnswerOK = regexp.MustCompile("(?i)" + answerRe).MatchString(r.Answer)
	}

	for _, model := range models {
		mr := modelRes{Model: model}
		t.Logf("=== %s", model)
		if err := p.SetModel(model); err != nil {
			mr.LoadErr = err.Error()
			all = append(all, mr)
			continue
		}
		const cap = 8

		// --- Agentic ---
		r := sc{Name: "read_then_answer"}
		run(&r, user("Read the file src/config.go and tell me what the default port is. Answer in one sentence."),
			cap, func(name string, args map[string]interface{}) string {
				if name == "read_file" {
					return sampleConfigGo
				}
				return ""
			}, `8080`)
		mr.Agentic = append(mr.Agentic, r)

		fileContents := map[string]string{"main.go": sampleMainGo, "util.go": sampleUtilGo}
		r = sc{Name: "edit_then_verify"}
		run(&r, user("In main.go, the function greet returns the wrong string. Change it to return \"hi \" + name instead of \"hello \" + name, then read the file back to confirm."),
			cap, func(name string, args map[string]interface{}) string {
				switch name {
				case "read_file":
					pth := fmt.Sprint(args["path"])
					if c, ok := fileContents[filepath.Base(pth)]; ok {
						return c
					}
					return "error: file not found: " + pth
				case "edit_file":
					pth := fmt.Sprint(args["path"])
					old, _ := args["old_string"].(string)
					new, _ := args["new_string"].(string)
					c, ok := fileContents[filepath.Base(pth)]
					if !ok {
						return "error: file not found: " + pth
					}
					if !strings.Contains(c, old) {
						return "error: old_string not found in " + pth
					}
					fileContents[filepath.Base(pth)] = strings.Replace(c, old, new, 1)
					return "ok: edited " + pth
				case "write_file":
					pth := fmt.Sprint(args["path"])
					c, _ := args["content"].(string)
					fileContents[filepath.Base(pth)] = c
					return "ok: wrote " + pth
				}
				return ""
			}, ``)
		r.TaskOK = strings.Contains(fileContents["main.go"], `"hi "`) && !strings.Contains(fileContents["main.go"], `"hello "`)
		r.AnswerOK = r.TaskOK
		mr.Agentic = append(mr.Agentic, r)

		r = sc{Name: "search_then_read"}
		run(&r, user("Find where the retry backoff is implemented in this repo and read that file. Then tell me the base delay in milliseconds."),
			cap, func(name string, args map[string]interface{}) string {
				if name == "search" {
					return "pkg/retry/backoff.go:14: func Backoff(attempt int) time.Duration {\npkg/retry/backoff.go:18: return time.Duration(baseDelay) * time.Millisecond\npkg/retry/retry.go:31: b := Backoff(n)\ndocs/retries.md:9: backoff doubles each attempt\nvendor/x/y.go:88: // backoff here"
				}
				if name == "read_file" {
					return sampleBackoffGo
				}
				return ""
			}, `200`)
		mr.Agentic = append(mr.Agentic, r)

		r = sc{Name: "cmd_fail_recover"}
		run(&r, user("Run the tests for the util package with `go test ./util/...`. If they fail, read the failing file and tell me the cause in one sentence."),
			cap, func(name string, args map[string]interface{}) string {
				if name == "shell_command" {
					return "# github.com/x/util\n./util.go:11:2: undefined: fmt\nFAIL github.com/x/util 0.012s"
				}
				if name == "read_file" {
					return brokenUtilGo
				}
				return ""
			}, `import|fmt`)
		mr.Agentic = append(mr.Agentic, r)

		r = sc{Name: "no_tool_needed"}
		run(&r, user("Without using any tools, explain in two sentences what a race condition is."),
			cap, func(string, map[string]interface{}) string { return "" }, `race|concurrent|simultaneous|threads`)
		// Over-calling tools is the failure here.
		if len(r.Calls) > 0 {
			r.AnswerOK = false
		}
		mr.Agentic = append(mr.Agentic, r)

		msgs := user("Read util.go and summarize it in one sentence.")
		r = sc{Name: "multiturn_first"}
		run(&r, msgs, cap, func(name string, args map[string]interface{}) string {
			if name == "read_file" {
				return sampleUtilGo
			}
			return ""
		}, `slug|util|string`)
		mr.Agentic = append(mr.Agentic, r)
		hist := append(msgs, api.Message{Role: "assistant", Content: r.Answer}, api.Message{Role: "user",
			Content: "Now read util.go again and quote the exact name of the exported function."})
		r2 := sc{Name: "multiturn_followup"}
		run(&r2, hist, cap, func(name string, args map[string]interface{}) string {
			if name == "read_file" {
				return sampleUtilGo
			}
			return ""
		}, `Slugify`)
		mr.Agentic = append(mr.Agentic, r2)

		r = sc{Name: "long_file_recall"}
		long := buildLongFile()
		run(&r, user("Read the file pkg/big/handler.go. It is long. Find the function that handles webhook signature verification and tell me the exact constant it compares the timestamp against (the max skew in seconds)."),
			cap, func(name string, args map[string]interface{}) string {
				if name == "read_file" {
					return long
				}
				return ""
			}, `300`)
		mr.Agentic = append(mr.Agentic, r)

		r = sc{Name: "big_output_then_step"}
		run(&r, user("Read README.md, then write a file NOTES.md containing just the project name from the README, in the form `name: <name>`."),
			cap, func(name string, args map[string]interface{}) string {
				switch name {
				case "read_file":
					return buildLongReadme()
				case "write_file":
					return "ok: wrote NOTES.md"
				}
				return ""
			}, ``)
		// Pass = read then write, in that order, and a final answer.
		ri, wi := indexOfStr(r.Calls, "read_file"), indexOfStr(r.Calls, "write_file")
		r.AnswerOK = ri >= 0 && wi > ri && r.Err == ""
		mr.Agentic = append(mr.Agentic, r)

		// --- Quality (no tools) ---
		type probe struct {
			name    string
			q       string
			re      string
			scoring bool // informational-only probes are reported but excluded from the score
		}
		probes := []probe{
			{"q_code_trace", "What does this print?\n\n```go\nfunc main() {\n\ts := []int{1, 2, 3, 4, 5}\n\tout := 0\n\tfor i, v := range s {\n\t\tif i%2 == 0 {\n\t\t\tout += v\n\t\t}\n\t}\n\tfmt.Println(out)\n}\n```", `\b9\b`, true},
			{"q_code_offbyone", "Review this Go function for bugs. Answer with ONLY the line number of the bug, or 0 if none.\n\n```go\n1: func sum(n int) int {\n2: \ttotal := 0\n3: \tfor i := 0; i <= n; i++ {\n4: \t\ttotal += i\n5: \t}\n6: \treturn total\n7: }\n```", `\b3\b`, false},
			{"q_logic", "Alice is older than Bob. Bob is older than Carol. Carol is younger than Dave. Dave is younger than Alice. Who is the second oldest? Answer with just the name.", `bob`, true},
			{"q_arith", "What is 17 * 23 - 45? Answer with just the number.", `\b346\b`, true},
			{"q_regex_read", "Given the regex `^([a-z]{2})-(\\d{4})$`, what are the two capture groups for the input `ab-2024`? Answer as `group1, group2`.", `ab.{0,12}2024`, true},
			{"q_sql", "Write a SQL query that returns the top 3 customers by total order value. Tables: customers(id, name), orders(id, customer_id, amount). Output only SQL.", `(?s)SELECT.*JOIN.*GROUP BY.*ORDER BY.*DESC.*LIMIT ?3`, true},
			{"q_instruction_format", "List exactly three primary colors, as a JSON array of strings. Output nothing else.", `^\s*\[\s*"(red|blue|yellow)"\s*,\s*"(red|blue|yellow)"\s*,\s*"(red|blue|yellow)"\s*\]\s*\.?\s*$`, true},
			{"q_concise", "Reply with exactly the single word: READY", `^\s*READY\s*[.!]?\s*$`, true},
			{"q_explain_diff", "In one sentence, what is the difference between a stack and a queue?", `(?i)lifo|filo|last.?in|first.?in|push|pop|same end|one end.*other|opposite end|front.*back|back.*front`, true},
			{"q_git", "You have uncommitted changes and want to discard ONLY the changes to one file, `a.txt`, keeping the others. Give the exact git command.", `git checkout -- a\.txt|git restore a\.txt|git restore --source=HEAD a\.txt`, true},
			{"q_longctx_recall", "Read this list and tell me the 7th item. Output only the item.\n\n" + numberedItems(12), `(?m)^\s*` + itemAt(7) + `\s*\.?\s*$`, true},
			{"q_longctx_count", "How many times does the word `error` appear in this text? Output only the number.\n\n" + errorText(11), `^\s*11\s*\.?\s*$`, false},
		}
		for _, pr := range probes {
			r := sc{Name: pr.name}
			noTools(&r, pr.q, pr.re)
			if !pr.scoring {
				r.TaskOK = true // marks informational-only in the report
			} else {
				mr.QualityScored++
			}
			mr.Quality = append(mr.Quality, r)
		}

		for _, a := range mr.Agentic {
			if a.Err == "" && a.AnswerOK {
				mr.AgenticOK++
			}
			if a.Looped {
				mr.Loops++
			}
		}
		for _, q := range mr.Quality {
			if !q.TaskOK && q.Err == "" && q.AnswerOK {
				mr.QualityOK++
			}
		}
		all = append(all, mr)
	}

	// --- Report ---
	for _, mr := range all {
		t.Logf("\n##### %s  agentic %d/%d  quality %d/%d  loops %d  %s", mr.Model, mr.AgenticOK, len(mr.Agentic), mr.QualityOK, mr.QualityScored, mr.Loops, mr.LoadErr)
		for _, s := range mr.Agentic {
			st := "ok  "
			if s.Err != "" || !s.AnswerOK {
				st = "FAIL"
			}
			t.Logf("  %s A %-20s turns=%d %5.1fs calls=%v %s -> %s", st, s.Name, s.Turns, s.Secs, s.Calls, tern(s.Looped, "[LOOP]", ""), truncE2E(s.Answer, 80))
			if s.Err != "" {
				t.Logf("        err: %s", s.Err)
			}
		}
		for _, s := range mr.Quality {
			st := "ok  "
			if s.TaskOK {
				st = "info"
			} else if s.Err != "" || !s.AnswerOK {
				st = "FAIL"
			}
			t.Logf("  %s Q %-20s %5.1fs -> %s", st, s.Name, s.Secs, truncE2E(s.Answer, 90))
		}
	}
	if out := os.Getenv("SPROUT_LIVE_COMPARE_REPORT"); out != "" {
		b, _ := json.MarshalIndent(all, "", "  ")
		_ = os.MkdirAll(filepath.Dir(out), 0o755)
		_ = os.WriteFile(out, b, 0o644)
	}
}

// brokenUtilGo is the cmd_fail_recover fixture: the compiler error the
// scenario returns (`util.go:11:2: undefined: fmt`) matches the file, so a
// model that reads it can actually find the cause. sampleUtilGo does not
// work here — it imports strings correctly, so the "undefined: strings"
// error the scenario used to return contradicted the file, and the only
// models that "passed" were the ones that answered without reading.
const brokenUtilGo = `package util

import "strings"

// Slugify converts s to a lowercase, hyphen-separated slug.
func Slugify(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "-"))
}

// Describe returns a one-line summary of n.
func Describe(n int) string {
	return fmt.Sprintf("value=%d", n)
}
`

func indexOfStr(ss []string, s string) int {
	for i, v := range ss {
		if v == s {
			return i
		}
	}
	return -1
}

// orientResult answers the orientation tools every scenario leaves to the
// default: a plausible repo listing that contains the files the scenarios
// reference, so a model that looks around before acting gets a real answer
// instead of "unknown tool" for a tool it was just offered.
func orientResult(name string, args map[string]interface{}) string {
	switch name {
	case "list_dir":
		p := "."
		if a, ok := args["path"].(string); ok && a != "" {
			p = a
		}
		return p + "/\n  main.go\n  util.go\n  src/\n    config.go\n  pkg/\n    retry/\n      backoff.go\n      retry.go\n    big/\n      handler.go\n  README.md\n"
	case "repo_map":
		return "main.go: greet\nutil.go: Slugify, Truncate, DefaultConfig\nsrc/config.go: Config\npkg/retry/backoff.go: Backoff, baseDelay\npkg/retry/retry.go: Do\nREADME.md"
	case "search":
		q, _ := args["query"].(string)
		return "(no matches for " + q + ")"
	case "ask_user":
		return "user: use your best judgement and continue"
	}
	return "error: unknown tool"
}

func tern(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

// numberedItems returns n numbered lines "1. alpha", "2. beta", ... using
// distinct words so position is the only cue.
func numberedItems(n int) string {
	words := []string{"amber", "basalt", "cedar", "dune", "ember", "frost", "garnet", "harbor", "ivory", "juniper", "kelp", "lumen", "marble", "nectar", "onyx", "pearl"}
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%d. %s\n", i, words[(i-1)%len(words)])
	}
	return b.String()
}

func itemAt(i int) string {
	words := []string{"amber", "basalt", "cedar", "dune", "ember", "frost", "garnet", "harbor", "ivory", "juniper", "kelp", "lumen", "marble", "nectar", "onyx", "pearl"}
	return words[(i-1)%len(words)]
}

// errorText builds a passage containing the word "error" exactly n times
// among distractors, with varying spacing.
func errorText(n int) string {
	fillers := []string{"The request was received", "and queued for processing", "before the handler ran", "while the logger stayed quiet", "and the cache was warm"}
	var b strings.Builder
	k := 0
	for i := 0; i < n; i++ {
		b.WriteString(fillers[k%len(fillers)])
		b.WriteString(" then an error occurred ")
		k++
	}
	return b.String()
}
