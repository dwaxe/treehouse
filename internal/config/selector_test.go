package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kunchenguid/treehouse/v3/internal/configpath"
)

func TestConfigSelectorLoadsOnlySelectedFile(t *testing.T) {
	home, repo, dir := t.TempDir(), t.TempDir(), t.TempDir()
	setUserHome(t, home)
	global := filepath.Join(home, ".config", "treehouse", "config.toml")
	if err := os.MkdirAll(filepath.Dir(global), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		global:                                "max_trees = 5\n[hooks]\npost_create = ['dashboard-setup']\n",
		filepath.Join(repo, "treehouse.toml"): "this is not valid TOML",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	selected := filepath.Join(dir, "dotfiles.toml")
	if err := os.WriteFile(selected, []byte("max_trees = 3\ninclude_file = 'empty.include'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(configpath.EnvVar, selected)
	for _, load := range []func() (Config, error){
		func() (Config, error) { return Load(repo) }, LoadGlobal,
	} {
		cfg, err := load()
		if err != nil {
			t.Fatal(err)
		}
		want := DefaultConfig()
		want.MaxTrees = 3
		want.IncludeFile = filepath.Join(dir, "empty.include")
		if !reflect.DeepEqual(cfg, want) {
			t.Fatalf("selected config = %+v; want %+v", cfg, want)
		}
	}
	// Changing selection must decode fresh defaults, without cached fields.
	other := filepath.Join(dir, "other.toml")
	if err := os.WriteFile(other, []byte("max_trees = 1\n[hooks]\npost_create = ['other-setup']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(configpath.EnvVar, other)
	cfg, err := LoadGlobal()
	if err != nil || cfg.MaxTrees != 1 || cfg.IncludeFile != "" || !reflect.DeepEqual(cfg.Hooks.PostCreate, []string{"other-setup"}) {
		t.Fatalf("second selected config = %+v, %v", cfg, err)
	}
	t.Setenv(configpath.EnvVar, "")
	cfg, err = LoadGlobal()
	if err != nil || cfg.MaxTrees != 5 || !reflect.DeepEqual(cfg.Hooks.PostCreate, []string{"dashboard-setup"}) {
		t.Fatalf("default config after selection = %+v, %v", cfg, err)
	}
}

func TestConfigSelectorRejectsUnreadableOrInvalidFile(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.toml")
	if err := os.WriteFile(invalid, []byte("max_trees = ["), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "missing.toml"), invalid, dir} {
		t.Setenv(configpath.EnvVar, path)
		if _, err := Load(dir); err == nil {
			t.Fatalf("Load accepted %s", path)
		}
		if _, err := LoadGlobal(); err == nil {
			t.Fatalf("LoadGlobal accepted %s", path)
		}
	}
}
