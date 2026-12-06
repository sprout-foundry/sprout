package acp

import (
	"context"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/agent"
)

func TestStopReasonForTermination(t *testing.T) {
	cases := map[string]string{
		agent.RunTerminationCompleted:           StopReasonEndTurn,
		agent.RunTerminationMaxIterations:       StopReasonMaxTurnRequests,
		agent.RunTerminationInterrupted:         StopReasonEndTurn,
		agent.RunTerminationFleetBudgetExceeded: StopReasonMaxTokens,
		agent.RunTerminationStalled:             StopReasonEndTurn,
		"":                                      StopReasonEndTurn,
		"some_future_reason":                    StopReasonEndTurn,
	}
	for reason, want := range cases {
		t.Run(reason, func(t *testing.T) {
			if got := stopReasonForTermination(reason); got != want {
				t.Errorf("stopReasonForTermination(%q) = %q, want %q", reason, got, want)
			}
		})
	}
}

func TestPromptResultCarriesLimitStopReasons(t *testing.T) {
	for _, stopReason := range []string{StopReasonMaxTokens, StopReasonMaxTurnRequests} {
		t.Run(stopReason, func(t *testing.T) {
			runner := &fakeRunner{}
			runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
				return stopReason, nil
			}
			c := startServerWithRunner(t, runner)
			defer c.stop()

			sessionID := c.openSession()
			resp := c.request(MethodSessionPrompt, promptParams(sessionID, "work"))
			if result := resultOf(t, resp); result["stopReason"] != stopReason {
				t.Errorf("stopReason = %v, want %q", result["stopReason"], stopReason)
			}
		})
	}
}
