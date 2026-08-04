package namespaces

import (
	"path/filepath"
	"testing"
)

func TestExampleNamespaceConfig(t *testing.T) {
	config, err := LoadConfig(filepath.Join("..", "..", "config", "tag-namespaces.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Namespaces) != 1 || len(config.Namespaces[0].Tags) != 3 {
		t.Fatalf("unexpected namespace example: %#v", config)
	}
}
