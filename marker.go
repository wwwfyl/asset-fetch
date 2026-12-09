package main

import (
	"os"
	"path/filepath"
	"strings"
)

func markerPath(assetPath string) string {
	return filepath.Join(filepath.Dir(assetPath), "."+filepath.Base(assetPath)+".afetch")
}

func readMarker(assetPath string) string {
	b, err := os.ReadFile(markerPath(assetPath))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func writeMarker(assetPath, tag string) error {
	return os.WriteFile(markerPath(assetPath), []byte(tag+"\n"), 0o644)
}
