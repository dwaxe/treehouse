package configpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelectionAndChildEnvironment(t *testing.T) {
	previous := Flag
	t.Cleanup(func() { Flag = previous })
	Flag = ""
	t.Setenv(EnvVar, "")
	if Selected() != "" || ChildEnv() != nil {
		t.Fatal("unset selector must preserve default loading and child environment")
	}
	t.Setenv(EnvVar, "environment.toml")
	if Selected() != "environment.toml" {
		t.Fatal("environment selector was ignored")
	}
	Flag = "flag.toml"
	if Selected() != Flag {
		t.Fatal("flag must override environment")
	}
	abs, err := filepath.Abs(Flag)
	if err != nil {
		t.Fatal(err)
	}
	if env := ChildEnv(); len(env) != 1 || env[0] != EnvVar+"="+abs {
		t.Fatalf("child selector = %q; want absolute flag path %s", env, abs)
	}
	if os.Getenv(EnvVar) != "environment.toml" {
		t.Fatal("selection changed the parent environment")
	}
}
