package agent

import (
	"sync"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// learnedImageBudget remembers the image budget a 413 forced on one client,
// so later requests of the session start under the endpoint's real body
// limit instead of re-uploading the full image mass and 413ing again on
// every iteration. It is keyed to the client: a provider switch starts over
// from bodyBudgetImageBytes.
type learnedImageBudget struct {
	mu     sync.Mutex
	client api.ClientInterface
	bytes  int
}

// imageBodyBudget is the pre-flight image budget for the current client.
func (sp *sproutProvider) imageBodyBudget() int {
	sp.imageBudget.mu.Lock()
	defer sp.imageBudget.mu.Unlock()
	if sp.imageBudget.client == sp.currentClient() && sp.imageBudget.bytes > 0 {
		return min(sp.imageBudget.bytes, bodyBudgetImageBytes)
	}
	return bodyBudgetImageBytes
}

// lowerImageBodyBudget records that the current client rejected a request
// whose images were then shed to imageBytes.
func (sp *sproutProvider) lowerImageBodyBudget(imageBytes int) {
	client := sp.currentClient()
	sp.imageBudget.mu.Lock()
	defer sp.imageBudget.mu.Unlock()
	if sp.imageBudget.client != client {
		sp.imageBudget.client, sp.imageBudget.bytes = client, imageBytes
		return
	}
	if sp.imageBudget.bytes <= 0 || imageBytes < sp.imageBudget.bytes {
		sp.imageBudget.bytes = imageBytes
	}
}

// shrinkFor413 applies one step of the 413 cascade to messages and, when
// images were shed, lowers the learned budget to what remains.
func (sp *sproutProvider) shrinkFor413(messages []api.Message, attempt int) ([]api.Message, bool) {
	keep := max(bodyBudgetKeepTail>>uint(attempt), 1)
	out, shed := api.ShrinkForBodyBudget(messages, keep)
	if shed {
		sp.lowerImageBodyBudget(api.MessagesBodyImageBytes(out))
	}
	return out, shed
}
