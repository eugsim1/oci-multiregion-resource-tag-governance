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

func TestExampleTagDeletionConfig(t *testing.T) {
	config, err := LoadDeleteTagsConfig(filepath.Join("..", "..", "config", "tag-definitions-delete.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Namespaces) != 1 || len(config.Namespaces[0].Tags) != 1 {
		t.Fatalf("unexpected tag deletion example: %#v", config)
	}
}

func TestTagDeletionConfigRequiresExactlyOneNamespace(t *testing.T) {
	config := DeleteTagsConfig{Version: 1, Namespaces: []DeleteTagsNamespaceSpec{
		{Name: "One", Tags: []string{"A"}},
		{Name: "Two", Tags: []string{"B"}},
	}}
	if err := config.Validate(); err == nil {
		t.Fatal("expected multiple namespaces to be rejected")
	}
}

func TestTagDeletionConfigRejectsCaseOnlyDuplicateTags(t *testing.T) {
	config := DeleteTagsConfig{Version: 1, Namespaces: []DeleteTagsNamespaceSpec{{
		Name: "ResourceGovernance", Tags: []string{"Environment", "environment"},
	}}}
	if err := config.Validate(); err == nil {
		t.Fatal("expected case-only duplicate tags to be rejected")
	}
}
