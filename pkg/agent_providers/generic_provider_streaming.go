package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/logging"
)

// SendChatRequestStream sends a streaming chat request
func (p *GenericProvider) SendChatRequestStream(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool, callback api.StreamCallback) (*api.ChatResponse, error) {
	resp, err := p.sendChatRequestStreamImpl(ctx, messages, tools, reasoning, disableThinking, callback)
	return p.reconcileVisionCapability(messages, resp, err, func(msgs []api.Message) (*api.ChatResponse, error) {
		return p.sendChatRequestStreamImpl(ctx, msgs, tools, reasoning, disableThinking, callback)
	})
}

// sendChatRequestStreamImpl is the plain streaming path;
// SendChatRequestStream wraps it with vision-capability verification.
func (p *GenericProvider) sendChatRequestStreamImpl(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool, callback api.StreamCallback) (chatResp *api.ChatResponse, err error) {
	// Snapshot model under lock for all logging calls below — prevents races
	// with SetModel or the background warmModelsCache goroutine.
	p.mu.RLock()
	currentModel := p.model
	p.mu.RUnlock()

	// The audit event records the wire facts of this call (digests, byte
	// counts, tokens, outcome) — never the request or response content. The
	// deferred emit runs on every return path, so a call that fails over or
	// errors still produces exactly one event. For a streamed response the
	// digest covers the raw SSE bytes the server sent.
	var (
		auditSentBody []byte
		auditRespBody []byte
		auditFailover bool
	)
	defer func() {
		p.emitCallAudit(ctx, messages, currentModel, auditSentBody, auditRespBody, chatResp, err, auditFailover, true)
	}()

	requestBody, err := p.buildChatRequest(messages, tools, reasoning, disableThinking, true)
	if err != nil {
		return nil, agenterrors.Wrap(err, "failed to build chat request")
	}
	requestBody = p.withChatID(ctx, requestBody)

	req, sentBody, err := p.buildHTTPRequestCtx(ctx, requestBody, true)
	if err != nil {
		// Log request on build error — use the actual sent body (post-redaction)
		logging.LogRequestPayloadOnError(sentBody, p.config.Name, currentModel, true, "build_http_request", err)
		return nil, agenterrors.Wrap(err, "failed to build HTTP request")
	}
	auditSentBody = sentBody

	// Read streamingClient under lock, then release before the network call.
	p.mu.RLock()
	client := p.streamingClient
	p.mu.RUnlock()

	resp, diag, err := p.executeChatRequest(client, req, sentBody, false)
	if err != nil {
		// For local providers, attempt to auto-start the server and retry once.
		if recovered := p.tryLocalServerRecovery(); recovered {
			auditFailover = true
			req2, sentBody2, err2 := p.buildHTTPRequestCtx(ctx, requestBody, true)
			if err2 == nil {
				p.mu.RLock()
				c2 := p.streamingClient
				p.mu.RUnlock()
				if resp2, err3 := c2.Do(req2); err3 == nil {
					resp = resp2
					err = nil
					auditSentBody = sentBody2
				}
			}
		}
		if err != nil {
			// Log request on HTTP error — use the actual sent body (post-redaction)
			logging.LogRequestPayloadOnError(sentBody, p.config.Name, currentModel, true, "http_request_failed", err)
			return nil, p.networkErrorWithConnDiag("HTTP request failed", err, diag)
		}
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		auditRespBody = body

		// Log response details for non-200 responses to help diagnose
		// provider-specific errors (e.g. ZAI returning empty-body 400s).
		_ = body // already logged by formatProviderHTTPError below

		// A server that refuses stream_options is asked again without it;
		// one that refuses max_tokens, with max_completion_tokens.
		retryBody, retryResp, retried, retryErr := p.tryWithoutStreamOptionsRetry(sentBody, true, resp.StatusCode, body)
		if !retried {
			retryBody, retryResp, retried, retryErr = p.tryMaxCompletionTokensRetry(sentBody, true, body)
		}
		if retried {
			auditFailover = true
			requestBody = retryBody
			if retryErr != nil {
				logging.LogRequestPayloadOnError(requestBody, p.config.Name, currentModel, true,
					"retry_max_completion_tokens_build", retryErr)
				return nil, agenterrors.NewNetwork("failed retry with max_completion_tokens", retryErr)
			}
			defer retryResp.Body.Close()
			if retryResp.StatusCode != http.StatusOK {
				retryErrBody, _ := io.ReadAll(retryResp.Body)
				auditRespBody = retryErrBody
				formattedErr := formatProviderHTTPError(retryResp.StatusCode, retryResp.Header, retryErrBody)
				logging.LogRequestPayloadOnError(requestBody, p.config.Name, currentModel, true,
					fmt.Sprintf("api_error_%d", retryResp.StatusCode), formattedErr)
				return nil, formattedErr
			}

			captured := &bytes.Buffer{}
			response, err := p.handleStreamingResponse(ctx, withTeeBody(retryResp, captured), callback)
			auditRespBody = captured.Bytes()
			if err != nil {
				logging.LogRequestPayloadOnError(requestBody, p.config.Name, currentModel, true, "streaming_response", err)
				return nil, p.networkErrorWithConnDiag("chat request failed", err, diag)
			}
			api.RecoverInlineToolCalls(response, tools)
			p.fillMissingUsage(messages, tools, response)
			return response, nil
		}

		// Log request on API error — use the actual sent body (post-redaction)
		formattedErr := formatProviderHTTPError(resp.StatusCode, resp.Header, body)
		logging.LogRequestPayloadOnError(sentBody, p.config.Name, currentModel, true,
			fmt.Sprintf("api_error_%d", resp.StatusCode), formattedErr)
		return nil, formattedErr
	}
	defer resp.Body.Close()

	captured := &bytes.Buffer{}
	response, err := p.handleStreamingResponse(ctx, withTeeBody(resp, captured), callback)
	auditRespBody = captured.Bytes()
	if err != nil {
		// Log request on streaming error — use the actual sent body (post-redaction)
		logging.LogRequestPayloadOnError(sentBody, p.config.Name, currentModel, true, "streaming_response", err)
		// Carry the connection facts: a mid-stream reset on a REUSED
		// connection is a stale-pool artifact, while the same reset on a
		// freshly dialed one is a real network fault. Without this detail
		// both look identical in the retry log.
		return nil, p.networkErrorWithConnDiag("chat request failed (streaming)", err, diag)
	}

	// Success - don't log the request
	api.RecoverInlineToolCalls(response, tools)
	p.fillMissingUsage(messages, tools, response)
	return response, nil
}

// withTeeBody returns resp with its body wrapped so every byte read from the
// stream is also copied into captured. The audit digest is computed from those
// bytes after the stream is drained. The original body is still closed by the
// caller (the wrapper delegates Close).
func withTeeBody(resp *http.Response, captured *bytes.Buffer) *http.Response {
	resp.Body = &teeReadCloser{r: io.TeeReader(resp.Body, captured), c: resp.Body}
	return resp
}

// teeReadCloser tees reads into a buffer while preserving the original Close.
type teeReadCloser struct {
	r io.Reader
	c io.Closer
}

func (t *teeReadCloser) Read(p []byte) (int, error) { return t.r.Read(p) }
func (t *teeReadCloser) Close() error               { return t.c.Close() }

// inStreamError turns an error the server sent mid-stream into the error the
// agent would have seen had the server answered with a failing status, so a
// rate limit is retried as one and the provider's message reaches the user.
// A transient failure (the upstream model failed or stalled partway, shared
// capacity is busy) is a network error, which the agent retries; anything
// else (credits, data policy, configuration) fails the call.
func (p *GenericProvider) inStreamError(e api.StreamError) error {
	msg := e.Message
	if msg == "" {
		msg = "provider reported an error (" + e.Code + ")"
	}
	switch e.Code {
	case "rate_limited", "429":
		return agenterrors.NewRateLimitError(msg, nil, p.config.Name)
	case "upstream_error", "stream_stalled", "shared_compute_busy":
		return agenterrors.NewNetwork(msg, nil)
	}
	return agenterrors.NewProviderError(msg, nil, p.config.Name, "")
}

// handleStreamingResponse processes the streaming response
func (p *GenericProvider) handleStreamingResponse(ctx context.Context, resp *http.Response, callback api.StreamCallback) (*api.ChatResponse, error) {
	// Some providers answer a streaming request with a single plain JSON
	// body instead of an SSE event stream — observed with zai coding-plan
	// endpoints (status 200, Content-Type: application/json, zero `data:`
	// lines). The SSE loop would find nothing to parse and silently yield
	// an empty response. Detect via Content-Type BEFORE reading the body:
	// peeking the stream would block a slow/hung provider forever and
	// defeat the first-token deadline. A JSON content type means the whole
	// body is one complete chat.completion — decode and deliver it through
	// the same callback contract a stream would use (reasoning before
	// content, matching natural stream order).
	{
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(ct, "application/json") {
			body, readErr := io.ReadAll(resp.Body)
			if readErr != nil {
				return nil, agenterrors.NewNetwork("failed to read non-streamed JSON response body", readErr)
			}
			decoded, decodeErr := decodeChatResponseWithCost(bytes.NewReader(body))
			if decodeErr != nil {
				return nil, decodeErr
			}
			if len(decoded.Choices) > 0 {
				// The api.ChatResponse's message type carries only
				// reasoning_content; vLLM 0.25+ (and other OpenAI-compatible
				// servers) answer with the newer `reasoning` field instead.
				// Probe the raw body and fill it in when reasoning_content is
				// absent — the same priority the streaming builder uses.
				var raw struct {
					Choices []struct {
						Message struct {
							Reasoning        string `json:"reasoning"`
							ReasoningContent string `json:"reasoning_content"`
						} `json:"message"`
					} `json:"choices"`
				}
				if json.Unmarshal(body, &raw) == nil && len(raw.Choices) > 0 {
					msg := raw.Choices[0].Message
					rc := msg.ReasoningContent
					if rc == "" {
						rc = msg.Reasoning
					}
					if rc != "" && decoded.Choices[0].Message.ReasoningContent == "" {
						decoded.Choices[0].Message.ReasoningContent = rc
					}
				}
			}
			if callback != nil && len(decoded.Choices) > 0 {
				choice := decoded.Choices[0]
				if rc := choice.Message.ReasoningContent; rc != "" {
					callback(rc, "reasoning")
				}
				if c := choice.Message.Content; c != "" {
					callback(c, "assistant_text")
				}
			}
			if decoded.Model == "" {
				p.mu.RLock()
				decoded.Model = p.model
				p.mu.RUnlock()
			}
			return decoded, nil
		}
	}

	// Process streaming response using shared builder to support tool_calls
	reader := bufio.NewReader(resp.Body)
	builder := api.NewStreamingResponseBuilder(callback)

	// Two-phase deadline: before the first chunk the stream may legitimately
	// sit silent for minutes while the model prefills a large prompt (slow or
	// locally-hosted models), so that window gets the first-chunk deadline.
	// After the first chunk, a silent gap means a stalled stream and gets the
	// much shorter inter-chunk idle deadline.
	firstChunkDeadline := p.config.GetFirstChunkTimeout()
	idleChunkDeadline := p.config.GetIdleChunkTimeout()

	// readLine reads one line with context + idle-deadline awareness.
	// The underlying bufio.Reader.ReadString blocks until a newline arrives,
	// which on a network stall (proxy idle hole, NAT timeout) can hang until
	// the 900s HTTP timeout. We bound each chunk read with an idle deadline
	// and honor ctx cancellation by closing the response body, which unblocks
	// the reader goroutine.
	type readResult struct {
		line string
		err  error
	}

	gotFirstChunk := false
	for {
		deadline := idleChunkDeadline
		if !gotFirstChunk {
			deadline = firstChunkDeadline
		}

		lineCh := make(chan readResult, 1)
		go func() {
			line, err := reader.ReadString('\n')
			lineCh <- readResult{line, err}
		}()

		var res readResult
		select {
		case <-ctx.Done():
			// Cancellation: close the body to unblock the reader goroutine,
			// then return a cancellation error.
			resp.Body.Close()
			return nil, agenterrors.NewNetwork("streaming response cancelled", ctx.Err())
		case <-time.After(deadline):
			// Deadline: no chunk arrived in the allowed window. Close the body
			// and surface a transient error so seed's retry logic can retry.
			resp.Body.Close()
			if !gotFirstChunk {
				return nil, agenterrors.NewNetwork(
					fmt.Sprintf("streaming response first-token timeout (no chunk within %s)", deadline), nil)
			}
			return nil, agenterrors.NewNetwork(
				fmt.Sprintf("streaming response idle timeout (no chunk for %s)", deadline), nil)
		case res = <-lineCh:
			// Got a line (or EOF/error) — fall through to process it below.
		}

		line, err := res.line, res.err
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, agenterrors.NewNetwork("failed to read streaming response", err)
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var data string
		if strings.HasPrefix(line, "data: ") {
			data = strings.TrimPrefix(line, "data: ")
		} else if strings.HasPrefix(line, "data:") {
			data = strings.TrimPrefix(line, "data:")
			data = strings.TrimSpace(data)
		} else {
			continue
		}
		if data == "[DONE]" {
			break
		}

		if streamErr, ok := api.ParseSSEError(data); ok {
			resp.Body.Close()
			return nil, p.inStreamError(streamErr)
		}

		if chunk, err := api.ParseSSEData(data); err == nil && chunk != nil {
			gotFirstChunk = true
			if err := builder.ProcessChunk(chunk); err != nil {
				resp.Body.Close()
				return nil, err
			}
		}
	}

	// Finalize response from builder
	respObj := builder.GetResponse()
	if respObj == nil {
		// Fallback empty response
		respObj = &api.ChatResponse{Choices: []api.Choice{{}}}
	}
	if respObj.Model == "" {
		p.mu.RLock()
		respObj.Model = p.model
		p.mu.RUnlock()
	}

	// If the provider didn't send a finish_reason but we received content and the stream
	// ended normally (not due to error), default to "stop" to prevent false incompleteness detection
	// This handles providers like DeepInfra that don't always send finish_reason in streaming mode
	if len(respObj.Choices) > 0 {
		choice := &respObj.Choices[0]
		if choice.FinishReason == "" && choice.Message.Content != "" {
			// Stream ended normally with content but no explicit finish_reason
			// Default to "stop" since the provider completed the response
			choice.FinishReason = "stop"
		}
	}

	return respObj, nil
}
