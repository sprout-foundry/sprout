//go:build !js

package webcontent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/go-rod/rod/lib/proto"
)

func TestNewTabURLsFromTargetInfos(t *testing.T) {
	mainID := proto.TargetTargetID("main-1")

	t.Run("keeps only page-type popups of the main page, in order, deduped", func(t *testing.T) {
		targets := []*proto.TargetTargetInfo{
			{TargetID: "main-1", Type: proto.TargetTargetInfoTypePage, URL: "https://app.example.com/", OpenerID: "other"},
			{TargetID: "popup-1", Type: proto.TargetTargetInfoTypePage, URL: "https://app.example.com/preview", OpenerID: mainID},
			{TargetID: "popup-2", Type: proto.TargetTargetInfoTypePage, URL: "https://example.com/docs", OpenerID: mainID},
			{TargetID: "popup-dup", Type: proto.TargetTargetInfoTypePage, URL: "https://app.example.com/preview", OpenerID: mainID},
			{TargetID: "popup-blank", Type: proto.TargetTargetInfoTypePage, URL: "   ", OpenerID: mainID},
			{TargetID: "worker", Type: proto.TargetTargetInfoTypeSharedWorker, URL: "https://app.example.com/worker", OpenerID: mainID},
			{TargetID: "other-opener", Type: proto.TargetTargetInfoTypePage, URL: "https://example.com/else", OpenerID: "other-main"},
			nil,
		}

		assert.Equal(t, []string{"https://app.example.com/preview", "https://example.com/docs"},
			newTabURLsFromTargetInfos(targets, mainID))
	})

	t.Run("returns nil when there are no popups", func(t *testing.T) {
		targets := []*proto.TargetTargetInfo{
			{TargetID: "main-1", Type: proto.TargetTargetInfoTypePage, URL: "https://app.example.com/", OpenerID: ""},
		}
		assert.Empty(t, newTabURLsFromTargetInfos(targets, mainID))
	})

	t.Run("handles empty target list", func(t *testing.T) {
		assert.Empty(t, newTabURLsFromTargetInfos(nil, mainID))
	})
}
