package agent

import (
	"strings"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/git"
)

// AttributeCommitMessage appends the Assisted-by trailer
// (commit_attribution, on by default) to a commit message sprout is about
// to create on this agent's behalf. The session's model — the agent's own
// pair when the session bound one, else the config-recorded conversation
// pair — is always listed; extra lists further tool+model pairs that
// contributed, such as the model that wrote the commit message.
// Duplicates collapse to one line. With the setting off
// the message is returned unchanged.
func (a *Agent) AttributeCommitMessage(message string, extra ...git.Assistant) string {
	if a == nil || !a.GetConfig().CommitAttributionEnabled() {
		return message
	}
	assistants := append([]git.Assistant{a.agentPair()}, extra...)
	return git.AppendAssistedBy(message, assistants...)
}

// attributeToolCommit is the commit tools' attribution hook: the session's
// model (agentPair), plus the commit-message model when the message was generated.
func (a *Agent) attributeToolCommit(message string, generated bool) string {
	if !generated {
		return a.AttributeCommitMessage(message)
	}
	provider, model := commitMessageModel(a)
	return a.AttributeCommitMessage(message, git.SproutAssistant(provider, model))
}

// attributeFromTranscript is the commit tools' attribution hook when the tool
// call carries a transcript provider/model — the pair recorded in the
// transcript of the session that did the work, which may not be this agent's
// own (a resumed session, a subagent, a post-mortem reader). The recorded
// pair names the agent's line; this agent's session pair is listed too when
// it differs, so a commit never loses the model that actually made the changes.
// When the transcript carries no usable pair, this session's pair applies.
func (a *Agent) attributeFromTranscript(transcriptProvider, transcriptModel string, message string, generated bool) string {
	if a == nil || !a.GetConfig().CommitAttributionEnabled() {
		return message
	}
	var extra []git.Assistant
	if generated {
		provider, model := commitMessageModel(a)
		extra = append(extra, git.SproutAssistant(provider, model))
	}
	recorded := git.SproutAssistant(transcriptProvider, transcriptModel)
	if !recorded.HasProviderModel() {
		return a.AttributeCommitMessage(message, extra...)
	}
	own := a.agentPair()
	if own.HasProviderModel() && (!strings.EqualFold(own.Provider, recorded.Provider) || !strings.EqualFold(own.Model, recorded.Model)) {
		extra = append(extra, own)
	}
	return git.AppendAssistedBy(message, append([]git.Assistant{recorded}, extra...)...)
}

// agentPair returns the Assistant naming the model that made the changes in
// this session. The agent's own pair is used when the session bound one;
// otherwise the config-recorded conversation pair names the session (the
// main conversation's last-used provider and its model), which is the one
// honest source a standalone/harness agent can fall back to. Never guesses:
// when the config records nothing usable, the zero Assistant is returned and
// the trailer is omitted.
func (a *Agent) agentPair() git.Assistant {
	if a == nil {
		return git.Assistant{}
	}
	if own := git.SproutAssistant(a.GetProvider(), a.GetModel()); own.HasProviderModel() {
		return own
	}
	if cm := a.GetConfigManager(); cm != nil {
		return conversationAssistant(cm.GetConfig())
	}
	return git.Assistant{}
}

// conversationAssistant builds the Assistant for the main conversation
// recorded in the config: the last-used provider and its configured model.
// The zero Assistant is returned when either is missing or unusable.
func conversationAssistant(cfg *configuration.Config) git.Assistant {
	if cfg == nil {
		return git.Assistant{}
	}
	provider := strings.TrimSpace(cfg.LastUsedProvider)
	if provider == "" {
		return git.Assistant{}
	}
	model := strings.TrimSpace(cfg.GetModelForProvider(provider))
	if model == "" {
		return git.Assistant{}
	}
	return git.SproutAssistant(provider, model)
}

// commitMessageModel reports the provider/model commit message generation
// uses, with the same precedence as commitMessageClient: the commit role
// first, then the conversation provider/model.
func commitMessageModel(a *Agent) (provider, model string) {
	if a == nil {
		return "", ""
	}
	cm := a.GetConfigManager()
	if cm == nil {
		return "", ""
	}
	if cfg := cm.GetConfig(); cfg != nil {
		if p, m := cfg.ResolveRole(configuration.RoleCommit); p != "" {
			return p, m
		}
	}
	p, err := cm.GetProvider()
	if err != nil {
		return "", ""
	}
	return string(p), cm.GetModelForProvider(p)
}
