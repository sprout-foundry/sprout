// Package tools: file-change event publication shared by the file-mutation
// handlers (write_file / edit_file / write_structured_file /
// patch_structured_file). The legacy handlers in pkg/agent published a
// file_changed event after a successful write so the WebUI activity feed
// (and the ACP diff updates) surfaces the change; the interface-based
// handlers must do the same, so this helper is the single choke point.
// Content is deliberately NOT sent: the event factory keeps only the
// length, and shipping whole bodies would waste bus bandwidth and leak
// file contents to any event listener.
package tools

import (
	"github.com/sprout-foundry/sprout/pkg/events"
)

// publishFileChanged publishes a file_changed event for a successful write.
// action is the event's action vocabulary ("write", "edit", "created", ...).
// A missing PublishEvent func means no agent is wired — publish nothing
// (the event feed is a UI nicety, never a reason to fail the write).
func publishFileChanged(env ToolEnv, path, action string, content string) {
	funcs := env.ResolveToolFuncs()
	if funcs == nil || funcs.PublishEvent == nil {
		return
	}
	payload := events.FileChangedEvent(path, action, content)
	funcs.PublishEvent(events.EventTypeFileChanged, payload)
}
