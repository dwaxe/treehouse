package cmd

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/kunchenguid/treehouse/v3/internal/config"
	"github.com/kunchenguid/treehouse/v3/internal/configpath"
	"github.com/kunchenguid/treehouse/v3/internal/updater"
	"github.com/spf13/cobra"
)

var version = "dev"

var spawnBackgroundCheck = updater.SpawnBackgroundCheck

// rootFlag holds the value of the persistent --root flag. It overrides both the
// TREEHOUSE_ROOT environment variable and the configured root; see
// config.ResolveRoot for the full precedence.
var rootFlag string

func SetVersion(v string) {
	version = v
	rootCmd.Version = v
}

var rootCmd = &cobra.Command{
	Use:   "treehouse",
	Short: "Manage a pool of git worktrees for parallel AI agent workflows",
	Long: `Treehouse maintains a pool of reusable, pre-warmed git worktrees
so that multiple AI coding agents can work on the same repo in parallel.`,
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return getRunE(cmd, args)
	},
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// Skip update check for dev builds, Nix store installs (upgraded
		// through Nix, not `treehouse update`), the update command itself,
		// or when explicitly suppressed via env var.
		if version == "dev" || os.Getenv("TREEHOUSE_NO_UPDATE_CHECK") == "1" || runningFromNixStore() {
			return
		}
		if cmd.Name() == "update" {
			return
		}

		// Show cached update notice from a previous check
		if result := updater.ReadCache(version); result != nil && result.UpdateAvailable {
			yellow := color.New(color.FgYellow)
			yellow.Fprintf(os.Stderr, "A new version of treehouse is available: %s → %s\n", version, result.LatestVersion)
			yellow.Fprintln(os.Stderr, "Run \"treehouse update\" to update")
			fmt.Fprintln(os.Stderr)
		}

		// Spawn background check if cache is stale
		if updater.IsCacheStale(version) {
			_ = spawnBackgroundCheck(version)
		}
	},
}

func init() {
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("config") && configpath.Flag == "" {
			return fmt.Errorf("--config requires a non-empty path")
		}
		if configpath.Selected() != "" {
			// Validate path-based recovery operations too: they can otherwise
			// return a worktree without loading repository config.
			if _, err := config.LoadGlobal(); err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
		}
		rootCmd.PersistentPreRun(cmd, args)
		return nil
	}
	rootCmd.SetVersionTemplate(`{{.Version}}` + "\n")
	rootCmd.PersistentFlags().StringVar(&configpath.Flag, "config", "",
		"Pool config file, overriding TREEHOUSE_CONFIG and default config files")
	rootCmd.PersistentFlags().StringVar(&rootFlag, "root", "",
		"Worktree root directory, overriding TREEHOUSE_ROOT and config; relative paths (e.g. \".\" for an in-project pool) resolve from the repo root")
}

func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}
