package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigSelectorIndependentPools(t *testing.T) {
	dashboardRepo, homeDir := setupTestRepo(t)
	dotfilesRepo := setupTestRepoWithHome(t, homeDir, "dotfiles")
	write := func(path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, repo := range []string{dashboardRepo, dotfilesRepo} {
		write(filepath.Join(repo, ".gitignore"), "*.seed\n")
		write(filepath.Join(repo, ".worktreeinclude"), "repo.seed\n")
		write(filepath.Join(repo, "treehouse.toml"), "max_trees = 1\n[hooks]\npost_create = [\"exit 82\"]\n")
		for _, name := range []string{"repo.seed", "dashboard.seed", "override.seed"} {
			write(filepath.Join(repo, name), name+"\n")
		}
		gitCmd(t, repo, "add", ".gitignore", ".worktreeinclude", "treehouse.toml")
		gitCmd(t, repo, "commit", "-m", "configure conflicting repo defaults")
		gitCmd(t, repo, "push", "origin", "main")
	}
	// Either selected config must replace the global config and repo settings.
	write(filepath.Join(homeDir, ".config", "treehouse", "config.toml"),
		"max_trees = 1\n[hooks]\npost_create = [\"exit 81\"]\npre_destroy = [\"exit 81\"]\n")
	configDir := filepath.Join(homeDir, "pool configs")
	dashboardConfig := filepath.Join(configDir, "dashboard.toml")
	dotfilesConfig := filepath.Join(configDir, "dotfiles.toml")
	dashboardRoot := filepath.Join(homeDir, "dashboard-pool")
	dotfilesRoot := filepath.Join(homeDir, "dotfiles-pool")
	const dashboardHook = "dashboard-selector-setup"
	write(filepath.Join(configDir, "dashboard.include"), "dashboard.seed\n")
	write(filepath.Join(configDir, "empty.include"), "")
	write(dashboardConfig, fmt.Sprintf("max_trees = 5\nroot = %q\ninclude_file = \"dashboard.include\"\n[hooks]\npost_create = [\"echo %s\"]\n", dashboardRoot, dashboardHook))
	write(dotfilesConfig, fmt.Sprintf("max_trees = 3\nroot = %q\ninclude_file = \"empty.include\"\n", dotfilesRoot))

	acquire := func(repo string, env []string, args []string, root string, wantHook bool) leaseJSONResult {
		t.Helper()
		stdout, stderr, code := runTreehouse(t, repo, homeDir, env, args...)
		var lease leaseJSONResult
		if code != 0 || json.Unmarshal([]byte(stdout), &lease) != nil || lease.LeaseID == "" || lease.Path == "" {
			t.Fatalf("selected get failed: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
		}
		if !strings.HasPrefix(lease.Path, filepath.Join(root, ".treehouse")+string(filepath.Separator)) {
			t.Fatalf("lease %s escaped selected root %s", lease.Path, root)
		}
		if got := strings.Contains(stderr, dashboardHook); got != wantHook {
			t.Fatalf("dashboard hook ran=%t, want %t: %s", got, wantHook, stderr)
		}
		return lease
	}
	assertSeed := func(path, name string, want bool) {
		t.Helper()
		contents, err := os.ReadFile(filepath.Join(path, name))
		if want {
			if err != nil || string(contents) != name+"\n" {
				t.Fatalf("selected seed %s: contents=%q err=%v", name, contents, err)
			}
		} else if !os.IsNotExist(err) {
			t.Fatalf("excluded seed %s exists in %s: %v", name, path, err)
		}
	}
	var dotfilesLeases []leaseJSONResult
	// Interleave calls under one HOME. The flag must beat a different valid env config.
	for i := 0; i < 5; i++ {
		lease := acquire(dashboardRepo, []string{"TREEHOUSE_CONFIG=" + dotfilesConfig},
			[]string{"get", "--config", dashboardConfig, "--lease", "--json"}, dashboardRoot, true)
		assertSeed(lease.Path, "dashboard.seed", true)
		assertSeed(lease.Path, "repo.seed", false)
		if i < 3 {
			lease = acquire(dotfilesRepo, []string{"TREEHOUSE_CONFIG=" + dotfilesConfig},
				[]string{"get", "--lease", "--json"}, dotfilesRoot, false)
			dotfilesLeases = append(dotfilesLeases, lease)
			assertSeed(lease.Path, "dashboard.seed", false)
			assertSeed(lease.Path, "repo.seed", false)
		}
	}
	for _, tc := range []struct {
		repo, path string
		cap        int
	}{
		{dashboardRepo, dashboardConfig, 5},
		{dotfilesRepo, dotfilesConfig, 3},
	} {
		stdout, stderr, code := runTreehouse(t, tc.repo, homeDir, nil,
			"--config", tc.path, "get", "--lease", "--json")
		if code == 0 || stdout != "" || !strings.Contains(stderr, fmt.Sprintf("max_trees = %d", tc.cap)) {
			t.Fatalf("selected cap %d not enforced: exit=%d stdout=%q stderr=%s", tc.cap, code, stdout, stderr)
		}
	}
	status := func(repo, path string) []statusJSONResult {
		t.Helper()
		stdout, stderr, code := runTreehouse(t, repo, homeDir,
			[]string{"TREEHOUSE_CONFIG=" + filepath.Join(configDir, "missing.toml")},
			"status", "--config", path, "--json")
		var slots []statusJSONResult
		if code != 0 || json.Unmarshal([]byte(stdout), &slots) != nil {
			t.Fatalf("selected status failed: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
		}
		return slots
	}
	if got := len(status(dashboardRepo, dashboardConfig)); got != 5 {
		t.Fatalf("dashboard pool has %d slots, want 5", got)
	}
	if got := len(status(dotfilesRepo, dotfilesConfig)); got != 3 {
		t.Fatalf("dotfiles pool has %d slots, want 3", got)
	}
	firstDotfiles := dotfilesLeases[0]
	dotfilesEnv := []string{"TREEHOUSE_CONFIG=" + dotfilesConfig}
	stdout, stderr, code := runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv,
		"enter", "--print-path", "1")
	if code != 0 || strings.TrimSpace(stdout) != firstDotfiles.Path {
		t.Fatalf("enter selected wrong pool: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	if _, stderr, code := runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv,
		"return", firstDotfiles.Path, "--if-lease-id", firstDotfiles.LeaseID); code != 0 {
		t.Fatalf("selected return failed: %s", stderr)
	}

	// An explicit include flag replaces the selected config's empty manifest.
	override := filepath.Join(configDir, "override.include")
	write(override, "override.seed\n")
	lease := acquire(dotfilesRepo, dotfilesEnv,
		[]string{"get", "--lease", "--json", "--include-file", override}, dotfilesRoot, false)
	if lease.Path != firstDotfiles.Path {
		t.Fatalf("selected get did not reuse returned slot: got %s, want %s", lease.Path, firstDotfiles.Path)
	}
	assertSeed(lease.Path, "override.seed", true)
	assertSeed(lease.Path, "dashboard.seed", false)
	assertSeed(lease.Path, "repo.seed", false)
	if _, stderr, code := runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv, "return", lease.Path); code != 0 {
		t.Fatalf("selected return after include override failed: %s", stderr)
	}
	stdout, stderr, code = runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv, "lease", "1", "--json")
	if code != 0 || json.Unmarshal([]byte(stdout), &lease) != nil || lease.LeaseID == "" || lease.Path != firstDotfiles.Path {
		t.Fatalf("lease selected wrong pool: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	if _, stderr, code := runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv, "return", lease.Path); code != 0 {
		t.Fatalf("return after state-only lease failed: %s", stderr)
	}
	stdout, stderr, code = runTreehouseFromDir(t, dotfilesRepo, homeDir, homeDir, dotfilesEnv,
		"prune", "--global")
	if code != 0 || !strings.Contains(stdout, "would prune 1") || !strings.Contains(stdout, "across 1 pool") {
		t.Fatalf("global prune did not select dotfiles root: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	if _, stderr, code := runTreehouse(t, dotfilesRepo, homeDir, dotfilesEnv,
		"destroy", firstDotfiles.Path, "--yes"); code != 0 {
		t.Fatalf("selected destroy inherited another pool's hook: %s", stderr)
	}
	if _, err := os.Stat(firstDotfiles.Path); !os.IsNotExist(err) {
		t.Fatalf("selected destroy did not remove target: %v", err)
	}
	if got := len(status(dotfilesRepo, dotfilesConfig)); got != 2 {
		t.Fatalf("dotfiles pool has %d slots after destroy, want 2", got)
	}
	for _, slot := range status(dashboardRepo, dashboardConfig) {
		if slot.LeaseID == "" {
			t.Fatalf("dotfiles commands changed dashboard lease: %+v", slot)
		}
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".treehouse")); !os.IsNotExist(err) {
		t.Fatalf("selected commands touched default pool: %v", err)
	}
}

func TestConfigSelectorReadFailuresDoNotFallBack(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)
	configDir := filepath.Join(homeDir, ".config", "treehouse")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("max_trees = 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(homeDir, "invalid.toml")
	if err := os.WriteFile(invalid, []byte("max_trees = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(homeDir, "missing.toml"), invalid, homeDir} {
		for _, viaFlag := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/flag=%t", filepath.Base(path), viaFlag), func(t *testing.T) {
				for _, args := range [][]string{{"get", "--lease", "--json"}, {"status", "--json"}, {"prune", "--global"}} {
					env := []string{"TREEHOUSE_CONFIG=" + path}
					if viaFlag {
						env = nil
						args = append([]string{"--config", path}, args...)
					}
					stdout, stderr, code := runTreehouse(t, repoDir, homeDir, env, args...)
					if code == 0 || stdout != "" || !strings.Contains(stderr, filepath.Base(path)) {
						t.Fatalf("unreadable selected config fell back: args=%v exit=%d stdout=%q stderr=%s", args, code, stdout, stderr)
					}
				}
			})
		}
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".treehouse")); !os.IsNotExist(err) {
		t.Fatalf("failed config read changed default pool: %v", err)
	}
}
