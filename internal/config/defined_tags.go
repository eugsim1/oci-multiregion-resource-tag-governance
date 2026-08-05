package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

// LoadDefinedTagUpdates reads Namespace.Key=Value assignments, one per line.
// Empty lines and lines whose first non-space character is # are ignored.
func LoadDefinedTagUpdates(path string) (model.TagManifest, error) {
	manifest := model.TagManifest{
		Version: 1,
		Set: model.TagSet{
			Defined: map[string]map[string]string{},
		},
	}
	file, err := os.Open(path)
	if err != nil {
		return manifest, fmt.Errorf("open defined-tag file %s: %w", path, err)
	}
	defer file.Close()

	seen := map[string]struct{}{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		assignment := strings.SplitN(line, "=", 2)
		if len(assignment) != 2 {
			return manifest, fmt.Errorf("defined-tag file %s line %d: expected Namespace.Key=Value", path, lineNumber)
		}
		ref := strings.TrimSpace(assignment[0])
		value := strings.TrimSpace(assignment[1])
		namespace, key, err := SplitDefinedTagRef(ref)
		if err != nil {
			return manifest, fmt.Errorf("defined-tag file %s line %d: %w", path, lineNumber, err)
		}
		identity := strings.ToLower(namespace) + "." + strings.ToLower(key)
		if _, duplicate := seen[identity]; duplicate {
			return manifest, fmt.Errorf("defined-tag file %s line %d: duplicate assignment for %s.%s", path, lineNumber, namespace, key)
		}
		seen[identity] = struct{}{}
		if manifest.Set.Defined[namespace] == nil {
			manifest.Set.Defined[namespace] = map[string]string{}
		}
		manifest.Set.Defined[namespace][key] = value
	}
	if err := scanner.Err(); err != nil {
		return manifest, fmt.Errorf("read defined-tag file %s: %w", path, err)
	}
	if len(seen) == 0 {
		return manifest, fmt.Errorf("defined-tag file %s contains no assignments", path)
	}
	return manifest, nil
}
