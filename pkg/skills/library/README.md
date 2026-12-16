# Skills

Skills are instruction bundles that can be loaded into agent context to provide domain expertise.

A good skill contains knowledge that models **cannot infer from training data** — tool-specific gotchas, project-specific conventions, or non-obvious workflow patterns.

## Available Skills

| Skill | When to Use |
|-------|-------------|
| `project-planning` | Starting a new project or onboarding to an existing repo |
| `browse-debugging` | Multi-step interactive browser debugging with `browse_url` |
| `browse-profile` | Signed-in, persistent headed browser sessions via named profiles (`browser_profile`) — sign in once, drive the live account, close |
| `qa-review` | Systematic QA pass over a running app — golden paths, evidence-backed findings, replayable plan checks |
| `self-help` | User asks "how do I...", wants to configure settings, or needs help understanding Sprout |
| `design-system` | Any design work in sprout's `design/` tree — brief → tokens → wireframes → flows → screens, validate between each |
| `static-site` | Working in an Astro static-site starter project — layout, adding a page/component/test, Astro patterns and pitfalls. Auto-activates when `.sprout/starter.json` names the `static-site` starter |
| `web-app` | Working in a React + Vite + React Router starter project — layout, adding a route/component with state/test, router and hooks patterns and pitfalls. Auto-activates when `.sprout/starter.json` names the `web-app` starter |
| `web-app-data` | Working in a React + Vite + Hono-on-Workers + D1 (Drizzle) starter project — where the API, schema and migrations live, adding a table end to end, local vs deployed bindings, the two-config vitest split, and pitfalls. Auto-activates when `.sprout/starter.json` names the `web-app-data` starter |

## Creating Custom Skills

Skills live in `pkg/agent/skills/<skill-id>/SKILL.md`. Create your own for project-specific conventions.

### Structure

```markdown
---
name: my-skill
description: When and why to use this skill. Shown in list_skills output.
---

# Skill Title

Concise instructions for the agent. Focus on:
- Tool-specific behaviors not obvious from the schema
- Project-specific patterns that override general conventions
- Common pitfalls discovered through usage
```

### Example: Project-Specific Skill

```markdown
---
name: myproject-conventions
description: Conventions specific to the myproject codebase.
---

# MyProject Conventions

## API Patterns
- All endpoints return `Result<T, ApiError>`
- Use `Uuid` for all IDs, never integers
- Pagination via cursor, not offset

## Common Mistakes
- Don't use `unwrap()` in handlers - use `?`
- Don't skip auth middleware even on public routes
```

## Tips

1. **Keep skills small** — Focus on what's NOT in training data. If a model already knows it, it's not a skill.
2. **Be specific** — Project-specific patterns > generic best practices
3. **Tool gotchas** — Non-obvious tool behaviors (quirks, ordering requirements, side effects) are the highest-value content
