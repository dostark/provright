package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCleanGoEnvironmentStripsHostCacheAndPinsDefaults(t *testing.T) {
	t.Setenv("GOCACHE", "/host/gocache")
	t.Setenv("CGO_ENABLED", "1")
	env := cleanGoEnvironment("linux", "amd64", "")
	for _, entry := range env {
		if strings.HasPrefix(entry, "GOCACHE=") {
			t.Fatalf("cleanGoEnvironment retained host GOCACHE: %s", entry)
		}
	}
	for _, want := range []string{"CGO_ENABLED=0", "GOWORK=off", "GOTOOLCHAIN=local", "GOOS=linux", "GOARCH=amd64"} {
		if !slices.Contains(env, want) {
			t.Errorf("cleanGoEnvironment missing %q", want)
		}
	}
}
