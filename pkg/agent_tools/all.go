package tools

// AllTools returns all available tool handlers for registration.
// This is the central registration point for the interface-based tool system.
//
// browse_url, check_app, run_automate, codegraph and search are registered
// conditionally via build-tagged registrars (reduced or nil on WASM).
//
// To register all tools with a registry:
//
//	registry := tools.NewToolRegistry()
//	for _, h := range tools.AllTools() {
//	    registry.Register(h)
//	}
func AllTools() []ToolHandler {
	tools := []ToolHandler{
		&readFileHandler{},
		&listDirHandler{},
		&fetchURLHandler{},
		&searchFilesHandler{},
		&repoMapHandler{},
		&rollbackChangesHandler{},
		&checkpointHandler{},
		&viewHistoryHandler{},
		&listSkillsHandler{},
		&writeFileHandler{},
		&writeStructuredFileHandler{},
		&editFileHandler{},
		&shellCommandHandler{},
		&manageMemoryHandler{},
		&manageSettingsHandler{},
		&todoWriteHandler{},
		&todoReadHandler{},
		&askUserHandler{},
		&patchStructuredFileHandler{},
		&commitHandler{},
		&gitHandler{},
		&activateSkillHandler{},
		// browse_url is registered via registerBrowseURLTool() (build-tagged)
		&webSearchHandler{},
		&listAutomateWorkflowsHandler{},
		&listChangesHandler{},
		&revertMyChangesHandler{},
		&recoverFileHandler{},
		&createPullRequestHandler{},
		&mcpRefreshHandler{},
		&runSubagentHandler{},
		&runParallelSubagentsHandler{},
		&reviewChangesHandler{},
		&checkSubagentHandler{},
		&stopSubagentHandler{},
		&requestClarificationHandler{},
		&respondClarificationHandler{},
		&registerPreviewPortHandler{},
		&deployStatusHandler{},
		&deployHandler{},
		&writePlanHandler{},
		&planAddScopeHandler{},
		&qaRecordHandler{},
		&drawMockupHandler{},
	}
	// Platform-specific tools (nil on WASM via build-tagged stubs).
	tools = append(tools, registerBrowseURLTool()...)
	tools = append(tools, registerBrowserProfileTool()...)
	tools = append(tools, registerCheckAppTool()...)
	tools = append(tools, registerRunAutomateTool()...)
	tools = append(tools, registerCodegraphTools()...)
	return append(tools, registerSearchTool()...)
}
