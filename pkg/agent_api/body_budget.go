package api

// TrimMessagesForBodyBudget shrinks a conversation whose text body keeps
// drawing HTTP 413s. It keeps every leading system message and the most
// recent keepTail messages, discarding the oldest in between. The cut moves
// forward to a user-message boundary so a tool sequence is never split.
//
// When the tail holds no user message (one long tool-driven turn), the cut
// instead moves forward past any tool results to the next assistant
// message, and the latest user message before it is kept: the model must
// still see what it was asked to do.
//
// The input slice is not modified; when nothing needs dropping the input is
// returned unchanged, keeping the wire prefix stable. keepTail <= 0 keeps
// only the system messages.
func TrimMessagesForBodyBudget(messages []Message, keepTail int) []Message {
	start := 0
	for start < len(messages) && messages[start].Role == "system" {
		start++
	}
	rest := messages[start:]
	if keepTail < 0 {
		keepTail = 0
	}
	if len(rest) <= keepTail {
		return messages
	}

	cut := len(rest) - keepTail
	userCut := cut
	for userCut < len(rest) && rest[userCut].Role != "user" {
		userCut++
	}

	out := make([]Message, 0, start+keepTail+1)
	out = append(out, messages[:start]...)
	if userCut < len(rest) {
		return append(out, rest[userCut:]...)
	}

	toolCut := cut
	for toolCut < len(rest) && rest[toolCut].Role == "tool" {
		toolCut++
	}
	if toolCut == len(rest) {
		// The tail is all tool results: start at the assistant that made them.
		for toolCut = cut; toolCut > 0 && rest[toolCut].Role == "tool"; toolCut-- {
		}
	}
	cut = toolCut
	for i := cut - 1; i >= 0; i-- {
		if rest[i].Role == "user" {
			out = append(out, rest[i])
			break
		}
	}
	return append(out, rest[cut:]...)
}

// ShrinkForBodyBudget is one step of the HTTP 413 cascade. An
// image-dominated request sheds half its image bytes (newest kept) — images
// can be re-read, and trimming text there would cut the user's request out
// of a turn that is mostly tool-result images. Otherwise it trims the oldest
// text history to keepTail, falling back to the image shed once the text is
// at its floor. shedImages reports whether images were dropped.
func ShrinkForBodyBudget(messages []Message, keepTail int) (out []Message, shedImages bool) {
	imgBytes := MessagesBodyImageBytes(messages)
	if imgBytes > 0 && imgBytes >= messagesTextBytes(messages) {
		return TrimImageBudget(messages, imgBytes/2), true
	}
	trimmed := TrimMessagesForBodyBudget(messages, keepTail)
	if len(trimmed) == len(messages) && imgBytes > 0 {
		return TrimImageBudget(messages, imgBytes/2), true
	}
	return trimmed, false
}

func messagesTextBytes(messages []Message) int {
	n := 0
	for i := range messages {
		n += len(messages[i].Content) + len(messages[i].ReasoningContent)
		for _, tc := range messages[i].ToolCalls {
			n += len(tc.Function.Arguments)
		}
	}
	return n
}
