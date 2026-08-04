package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	"gopkg.in/yaml.v3"
)

func LoadTagManifest(path string) (model.TagManifest, error) {
	var manifest model.TagManifest
	file, err := os.Open(path)
	if err != nil {
		return manifest, fmt.Errorf("open tag manifest %s: %w", path, err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("decode tag manifest %s: %w", path, err)
	}
	if manifest.Version != 1 {
		return manifest, fmt.Errorf("tag manifest version must be 1")
	}
	if err := validateTagSet(manifest.Set); err != nil {
		return manifest, err
	}
	for _, ref := range manifest.Delete.Defined {
		if _, _, err := SplitDefinedTagRef(ref); err != nil {
			return manifest, err
		}
	}
	for _, key := range manifest.Delete.Freeform {
		if strings.TrimSpace(key) == "" {
			return manifest, fmt.Errorf("free-form delete keys cannot be empty")
		}
	}
	return manifest, nil
}

func SplitDefinedTagRef(ref string) (string, string, error) {
	index := strings.LastIndex(strings.TrimSpace(ref), ".")
	if index < 1 || index == len(ref)-1 {
		return "", "", fmt.Errorf("invalid defined tag reference %q; expected Namespace.Key", ref)
	}
	return ref[:index], ref[index+1:], nil
}

func validateTagSet(set model.TagSet) error {
	for namespace, values := range set.Defined {
		if strings.TrimSpace(namespace) == "" {
			return fmt.Errorf("defined tag namespace cannot be empty")
		}
		for key := range values {
			if strings.TrimSpace(key) == "" {
				return fmt.Errorf("defined tag key cannot be empty in namespace %s", namespace)
			}
		}
	}
	for key := range set.Freeform {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("free-form tag key cannot be empty")
		}
	}
	return nil
}

func ValidateForOperation(manifest model.TagManifest, operation string) error {
	switch operation {
	case "update":
		if len(manifest.Set.Defined) == 0 && len(manifest.Set.Freeform) == 0 {
			return fmt.Errorf("update requires at least one tag under set")
		}
	case "delete":
		if len(manifest.Delete.Defined) == 0 && len(manifest.Delete.Freeform) == 0 {
			return fmt.Errorf("delete requires at least one tag under delete")
		}
	default:
		return fmt.Errorf("unsupported manifest operation %q", operation)
	}
	return nil
}
