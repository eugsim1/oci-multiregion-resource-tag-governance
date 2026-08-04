package config

import (
	"path/filepath"
	"testing"
)

func TestExampleTagManifest(t *testing.T) {
	manifest, err := LoadTagManifest(filepath.Join("..", "..", "config", "tag-operation.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateForOperation(manifest, "update"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateForOperation(manifest, "delete"); err != nil {
		t.Fatal(err)
	}
}
