package cmd

// `sprout git-credential-helper` is git's credential helper for the platform's
// git host: git runs it (through the entry `sprout git-credential-helper
// install` writes) and it answers the request with the token `sprout login
// --git` minted, so a clone or push asks for no password. `install` and
// `uninstall` manage that entry.

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

var gitCredentialInstallHost string

func init() {
	helperCmd := &cobra.Command{
		Use:   "git-credential-helper",
		Short: "Answer git's credential request for the platform's git host",
		Long: "Answer git's credential request for the platform's git host with the token " +
			"`sprout login --git` minted. Git runs this itself once `sprout git-credential-helper install` " +
			"has pointed its credential.helper at sprout for that host; you do not run it by hand. " +
			"The entry is scoped to the platform's git host, so every other host's credentials stay " +
			"with whatever helper you already use.",
		// git runs a credential helper with the operation as its argument
		// (`get`, `store`, `erase`).
		Args: cobra.MaximumNArgs(1),
		RunE: runGitCredentialHelper,
	}
	install := &cobra.Command{
		Use:   "install",
		Short: "Point git's credential helper at sprout for the platform's git host",
		Args:  cobra.NoArgs,
		RunE:  runGitCredentialInstall,
	}
	install.Flags().StringVar(&gitCredentialInstallHost, "host", "", "the git host to answer for (default: the host `sprout login --git` signed in to)")
	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the git credential helper entry sprout installed",
		Args:  cobra.NoArgs,
		RunE:  runGitCredentialUninstall,
	}
	uninstall.Flags().StringVar(&gitCredentialInstallHost, "host", "", "the git host to stop answering for (default: the host `sprout login --git` signed in to)")
	helperCmd.AddCommand(install, uninstall)
	rootCmd.AddCommand(helperCmd)
}

// runGitCredentialHelper is what git runs: read the request, answer it.
func runGitCredentialHelper(cmd *cobra.Command, args []string) error {
	// Only `get` needs an answer; `store` and `erase` ask this machine to keep
	// or forget a credential, which the platform's token already covers.
	if len(args) == 0 || args[0] != "get" {
		return nil
	}
	req := platformauth.ParseCredentialRequest(cmd.InOrStdin())
	username, password, ok := platformauth.AnswerGitCredential(req)
	if !ok {
		// No answer: git falls back to its own prompt (or another helper).
		return nil
	}
	platformauth.WriteCredentialAnswer(cmd.OutOrStdout(), username, password)
	return nil
}

// gitCredentialHost resolves the host to manage: the flag, else the host the
// git sign-in is for.
func gitCredentialHost() (string, error) {
	if gitCredentialInstallHost != "" {
		return gitCredentialInstallHost, nil
	}
	cred, _, ok := platformauth.LoadGitCredential()
	if !ok {
		return "", fmt.Errorf("this machine has no git sign-in: run `sprout login --git` first, or pass --host")
	}
	return cred.Host, nil
}

func runGitCredentialInstall(cmd *cobra.Command, _ []string) error {
	host, err := gitCredentialHost()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locating this sprout binary: %w", err)
	}
	path, err := platformauth.InstallGitCredentialHelper(host, self)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "git now asks sprout for the password on %s (in %s).\n", host, path)
	return nil
}

func runGitCredentialUninstall(cmd *cobra.Command, _ []string) error {
	host, err := gitCredentialHost()
	if err != nil {
		return err
	}
	path, removed := platformauth.RemoveGitCredentialHelper(host)
	if !removed {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "sprout had no git credential helper entry for %s (in %s).\n", host, path)
		return nil
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Removed sprout's git credential helper entry for %s (in %s).\n", host, path)
	return nil
}
