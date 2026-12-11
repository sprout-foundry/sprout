package configuration

import "fmt"

// ShowWelcomeMessage displays a comprehensive welcome message for new users
func ShowWelcomeMessage() {
	fmt.Println("[>>] Welcome to sprout - AI-powered code assistance!")
	fmt.Println()
	fmt.Println("[i] Get started with the web-based code editor:")
	fmt.Println("   • Run 'sprout agent -d' to launch at http://localhost:56000")
	fmt.Println("   • Full code editor with AI integration built in")
	fmt.Println("   • Friendly setup experience for providers and models")
	fmt.Println("   • The recommended way to explore sprout's capabilities")
	fmt.Println()
	fmt.Println("   sprout helps you write code faster using AI language models.")
	fmt.Println("   Requires models with tool-calling support for code editing.")
	fmt.Println("   Get started with low-cost AI models - no lock-in, maximum flexibility.")
	fmt.Println()
	fmt.Println("[i] Recommended for beginners:")
	fmt.Println("   • OpenRouter - Access to 100+ AI models through one API")
	fmt.Println("   • Tool-calling models are required for sprout to function properly")
	fmt.Println("   • Pay-as-you-go pricing starting from $0.0001 per request")
	fmt.Println("   • Great model: qwen/qwen3-coder-30b-a3b-instruct (excellent for coding)")
	fmt.Println()
	fmt.Println("[link] Get started: https://openrouter.ai/keys")
	fmt.Println()
}

// ShowNextSteps displays helpful next steps after successful setup
func ShowNextSteps(provider, configDir string) {
	if provider == "editor" {
		fmt.Println("You're in editor-only mode. AI-powered features are not available.")
		fmt.Println()
		fmt.Println("To enable AI features:")
		fmt.Println("  • Run 'sprout keys set <provider>' to add an API key")
		fmt.Println("  • Or run 'sprout agent -d' and add a provider in the web UI's settings")
		fmt.Println()
		return
	}

	fmt.Println("Next steps:")
	fmt.Println("  • Run 'sprout agent -d' to start the web-based code editor (recommended)")
	fmt.Println("  • Run 'sprout' to start the interactive CLI mode")
	fmt.Println("  • Run 'sprout agent \"your task here\"' for direct commands")

	// Add specific recommendations based on provider
	if provider == "openrouter" {
		fmt.Println()
		fmt.Println("$ Cost-effective tool-calling models:")
		fmt.Println("  • qwen/qwen3-coder-30b-a3b-instruct - Excellent for coding tasks")
		fmt.Println("  • openai/gpt-5-mini - Good performance, low cost")
		fmt.Println("  • Note: Avoid models without tool-calling support - they won't work with sprout")
		fmt.Println()
		fmt.Println("[read] Usage examples:")
		fmt.Println("  sprout agent -m \"qwen/qwen3-coder-30b-a3b-instruct\" \"Add error handling\"")
		fmt.Println("  sprout agent -p openrouter \"Explain this code\"")
	}

	fmt.Println()
	fmt.Println("  • Use --provider and --model flags to try different options")
	fmt.Printf("  • Config stored in: %s\n", configDir)
	fmt.Println()
}
