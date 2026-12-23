package agent

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A model switch whose save fails is reported as a failure, so it must not
// stay applied: the test provider cannot be persisted, which makes the save
// fail after the client has already accepted the new model.
func TestSetModelPersisted_FailedSaveKeepsPreviousModel(t *testing.T) {
	a := newTestAgent(t)
	before := a.GetModel()

	err := a.SetModelPersisted("some-other-model")
	require.Error(t, err)
	require.Equal(t, before, a.GetModel(), "a failed switch left the new model active")
}
