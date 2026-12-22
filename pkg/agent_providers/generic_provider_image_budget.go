package providers

import (
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// defaultRequestImageBudget bounds the images one request carries across the
// whole history. Without it every image ever read in a session is re-sent on
// every iteration, and a burst of reads buries the user's request under a run
// of image-only messages.
const defaultRequestImageBudget = 20

const imageBudgetDroppedNote = "\n[image no longer attached: older images are dropped to keep the request within its image budget; re-read the file if its pixels are needed]"

func (p *GenericProvider) requestImageBudget() int {
	budget := defaultRequestImageBudget
	if c := api.VisionCapabilitiesOrDefault(p.VisionCapabilities()).MaxImageCount; c > 0 && c < budget {
		budget = c
	}
	return budget
}

// applyRequestImageBudget drops the oldest user/tool images once the history
// exceeds the budget, returning a copy so persisted state is untouched.
// Assistant images are withheld from the wire anyway and are not counted.
//
// Drops happen in steps of budget/2 rather than one image at a time, so the
// drop boundary — and with it the provider's cached prompt prefix — only
// moves every budget/2 new images.
func (p *GenericProvider) applyRequestImageBudget(msgs []api.Message) []api.Message {
	if !p.SupportsVision() {
		return msgs
	}
	budget := p.requestImageBudget()
	total := 0
	for _, m := range msgs {
		if m.Role != "assistant" {
			total += len(m.Images)
		}
	}
	if total <= budget {
		return msgs
	}
	step := max(1, budget/2)
	drop := ((total - budget + step - 1) / step) * step

	out := make([]api.Message, len(msgs))
	copy(out, msgs)
	for i := range out {
		if drop == 0 {
			break
		}
		m := &out[i]
		if m.Role == "assistant" || len(m.Images) == 0 {
			continue
		}
		n := min(drop, len(m.Images))
		m.Images = m.Images[n:]
		m.Content += imageBudgetDroppedNote
		drop -= n
	}
	return out
}
