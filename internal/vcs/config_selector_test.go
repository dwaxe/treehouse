package vcs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kunchenguid/treehouse/v3/internal/configpath"
)

func TestConfigSelectorVCSDoesNotInheritLegacyFiles(t *testing.T) {
	home := isolateUserConfig(t)
	repo := fakeJJOnlyRepo(t)
	writeVCSKey(t, userConfigPath(home), "jj")
	writeVCSKey(t, filepath.Join(repo, "treehouse.toml"), "jj")
	previousFlag := configpath.Flag
	configpath.Flag = ""
	t.Cleanup(func() { configpath.Flag = previousFlag })
	t.Setenv(configpath.EnvVar, "")
	if got := backendFor(repo).Name(); got != "jj" {
		t.Fatalf("legacy config backend = %q; want jj", got)
	}

	selected := filepath.Join(t.TempDir(), "dotfiles.toml")
	if err := os.WriteFile(selected, []byte("max_trees = 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, selector := range []string{"environment", "flag"} {
		t.Run(selector, func(t *testing.T) {
			configpath.Flag = ""
			t.Setenv(configpath.EnvVar, "")
			if selector == "flag" {
				configpath.Flag = selected
			} else {
				t.Setenv(configpath.EnvVar, selected)
			}
			if got := backendFor(repo).Name(); got != "git" {
				t.Fatalf("selected config without vcs inherited legacy backend %q; want git", got)
			}
		})
	}
}

func TestConfigSelectorVCSFlagBeatsEnvironment(t *testing.T) {
	home := isolateUserConfig(t)
	repo := fakeJJOnlyRepo(t)
	writeVCSKey(t, userConfigPath(home), "git")
	writeVCSKey(t, filepath.Join(repo, "treehouse.toml"), "git")
	previousFlag := configpath.Flag
	configpath.Flag = ""
	t.Cleanup(func() { configpath.Flag = previousFlag })
	envConfig := filepath.Join(t.TempDir(), "environment.toml")
	flagConfig := filepath.Join(t.TempDir(), "flag.toml")
	writeVCSKey(t, envConfig, "jj")
	writeVCSKey(t, flagConfig, "git")
	t.Setenv(configpath.EnvVar, envConfig)
	if got := backendFor(repo).Name(); got != "jj" {
		t.Fatalf("environment-selected backend = %q; want jj", got)
	}
	configpath.Flag = flagConfig
	if got := backendFor(repo).Name(); got != "git" {
		t.Fatalf("flag-selected backend = %q; want git", got)
	}
	configpath.Flag = ""
	if got := backendFor(repo).Name(); got != "jj" {
		t.Fatalf("backend after clearing flag = %q; want jj", got)
	}
	t.Setenv(configpath.EnvVar, "")
	if got := backendFor(repo).Name(); got != "git" {
		t.Fatalf("backend after clearing selector = %q; want legacy git", got)
	}
}
