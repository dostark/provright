package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestREADMELinksDiagnosticsDoc(t *testing.T) {
	t.Parallel()
	readme := readOnboardingFile(t, readmeDocPath)
	found := false
	for _, match := range markdownLinkRE.FindAllStringSubmatch(readme, -1) {
		target := strings.TrimSpace(match[1])
		if strings.HasPrefix(target, "<") && strings.HasSuffix(target, ">") {
			target = target[1 : len(target)-1]
		}
		filePart, _, _ := strings.Cut(target, "#")
		if filePart != diagnosticsDocPath {
			continue
		}
		found = true
		break
	}
	if !found {
		t.Errorf("%s does not link %s", readmeDocPath, diagnosticsDocPath)
	}
	targetPath := filepath.Join(repoRootForGate(t), filepath.FromSlash(diagnosticsDocPath))
	info, err := os.Stat(targetPath)
	if err != nil {
		t.Fatalf("README link target %s does not exist: %v", diagnosticsDocPath, err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("README link target %s is not a regular file", diagnosticsDocPath)
	}
}
