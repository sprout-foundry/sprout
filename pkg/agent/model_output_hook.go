package agent

// SetModelOutputHook registers fn to run whenever the model produces
// output: every streamed reasoning or text chunk, and every completed model
// response (a reply that is only tool calls streams no chunk at all). The
// CLI records its time-to-first-token from the first call of a turn, so fn
// must be cheap and tolerate repeated calls. Pass nil to clear.
func (a *Agent) SetModelOutputHook(fn func()) {
	if fn == nil {
		a.modelOutputHook.Store(nil)
		return
	}
	a.modelOutputHook.Store(&fn)
}

func (a *Agent) noteModelOutput() {
	if a == nil {
		return
	}
	if fn := a.modelOutputHook.Load(); fn != nil {
		(*fn)()
	}
}
