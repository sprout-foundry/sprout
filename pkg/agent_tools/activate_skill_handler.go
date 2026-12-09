package tools

import (
	"context"
	"fmt"
	"time"
)

// activateSkillHandler activates a skill. When the caller wired the
// agent-context callback (env.ActivateSkill) it routes the activation
// through the same core the legacy handleActivateSkill uses — load the
// skill, add its ID to ActiveSkills, and fold its instructions into the
// system prompt — so every activate_skill call reaches the model the
// same way regardless of dispatch path. Standalone callers (no agent
// context) fall back to loading the body and echoing it back.
type activateSkillHandler struct{}

func (h *activateSkillHandler) Name() string { return "activate_skill" }

func (h *activateSkillHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "activate_skill",
		Description: "Activate a skill to load its instructions into the current session context. Use this when you need the skill's expertise for the current task.",
		Required:    []string{"skill_id"},
		Parameters: []ParameterDef{
			{Name: "skill_id", Type: "string", Required: true, Description: "The ID of the skill to activate (e.g., 'project-planning', 'browse-debugging')"},
		},
	}
}

func (h *activateSkillHandler) Validate(args map[string]any) error {
	_, err := extractString(args, "skill_id")
	return err
}

func (h *activateSkillHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {
	// Extract skill_id with fallback to "skill" (matching legacy handleActivateSkill)
	skillID, err := extractString(args, "skill_id")
	if err != nil {
		skillID, err = extractString(args, "skill")
		if err != nil {
			return ToolResult{Output: "skill_id is required", IsError: true}, nil
		}
	}

	// A persona that names its skills may activate only those (SP-175).
	if !skillAllowed(env.AllowedSkills, skillID) {
		return ToolResult{Output: fmt.Sprintf("skill '%s' is not available to this persona", skillID), IsError: true}, nil
	}

	// The agent-context path (load + set ActiveSkills + fold into system prompt)
	// — the legacy behavior — when the caller wired it. Fall back to a
	// load-and-echo below when no agent context is available.
	if env.ActivateSkill != nil {
		out, err := env.ActivateSkill(skillID)
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, nil
		}
		return ToolResult{Output: out}, nil
	}

	// Check if SkillLoader is available
	if env.SkillLoader == nil {
		return ToolResult{Output: "skill loading not available: SkillLoader is not configured", IsError: true}, nil
	}

	// Load the skill
	skillInfo, err := env.SkillLoader.LoadSkill(skillID)
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, nil
	}
	if skillInfo == nil {
		return ToolResult{Output: fmt.Sprintf("skill '%s' returned no data", skillID), IsError: true}, nil
	}

	return ToolResult{
		Output: fmt.Sprintf("Activated skill '%s' (%s).\n\nDescription: %s\n\nInstructions loaded into context.",
			skillInfo.Name, skillInfo.ID, skillInfo.Description),
	}, nil
}

func (h *activateSkillHandler) Aliases() []string      { return nil }
func (h *activateSkillHandler) Timeout() time.Duration { return 0 }
func (h *activateSkillHandler) MaxResultSize() int     { return 0 }
func (h *activateSkillHandler) SafeForParallel() bool  { return false }
func (h *activateSkillHandler) Interactive() bool      { return false }
