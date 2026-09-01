package namespaces

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Version    int             `yaml:"version" json:"version"`
	Namespaces []NamespaceSpec `yaml:"tag_namespaces" json:"tag_namespaces"`
}

// DeleteTagsConfig is intentionally separate from Config so a normal desired-state
// namespace file cannot accidentally be interpreted as a destructive deletion list.
type DeleteTagsConfig struct {
	Version    int                       `yaml:"version" json:"version"`
	Namespaces []DeleteTagsNamespaceSpec `yaml:"tag_namespaces" json:"tag_namespaces"`
}

type DeleteTagsNamespaceSpec struct {
	Name string   `yaml:"name" json:"name"`
	Tags []string `yaml:"tags" json:"tags"`
}

type NamespaceSpec struct {
	Name            string    `yaml:"name" json:"name"`
	Description     string    `yaml:"description" json:"description"`
	CompartmentOCID string    `yaml:"compartment_ocid,omitempty" json:"compartment_ocid,omitempty"`
	Tags            []TagSpec `yaml:"tags" json:"tags"`
}

type TagSpec struct {
	Name           string   `yaml:"name" json:"name"`
	Description    string   `yaml:"description" json:"description"`
	EnumValues     []string `yaml:"enum_values" json:"enum_values"`
	IsCostTracking bool     `yaml:"is_cost_tracking,omitempty" json:"is_cost_tracking,omitempty"`
}

type ExistingNamespace struct {
	ID              string        `json:"id"`
	CompartmentOCID string        `json:"compartment_ocid"`
	Name            string        `json:"name"`
	Description     string        `json:"description"`
	IsRetired       bool          `json:"is_retired"`
	LifecycleState  string        `json:"lifecycle_state"`
	Tags            []ExistingTag `json:"tags,omitempty"`
}

type ExistingTag struct {
	ID             string   `json:"id,omitempty"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	EnumValues     []string `json:"enum_values"`
	IsRetired      bool     `json:"is_retired"`
	IsCostTracking bool     `json:"is_cost_tracking"`
	LifecycleState string   `json:"lifecycle_state,omitempty"`
}

type Change struct {
	TimestampUTC time.Time          `json:"timestamp_utc"`
	Operation    string             `json:"operation"`
	DryRun       bool               `json:"dry_run"`
	Resource     string             `json:"resource"`
	TargetTags   []string           `json:"target_tags,omitempty"`
	Status       string             `json:"status"`
	WorkRequest  string             `json:"work_request_ocid,omitempty"`
	Error        string             `json:"error,omitempty"`
	Before       *ExistingNamespace `json:"before,omitempty"`
	After        *ExistingNamespace `json:"after,omitempty"`
}

func LoadConfig(path string) (Config, error) {
	var config Config
	file, err := os.Open(path)
	if err != nil {
		return config, fmt.Errorf("open namespace file %s: %w", path, err)
	}
	defer file.Close()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("decode namespace file %s: %w", path, err)
	}
	if err := config.Validate(); err != nil {
		return config, err
	}
	return config, nil
}

func LoadDeleteTagsConfig(path string) (DeleteTagsConfig, error) {
	var config DeleteTagsConfig
	file, err := os.Open(path)
	if err != nil {
		return config, fmt.Errorf("open tag deletion file %s: %w", path, err)
	}
	defer file.Close()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("decode tag deletion file %s: %w", path, err)
	}
	if err := config.Validate(); err != nil {
		return config, err
	}
	return config, nil
}

func (config Config) Validate() error {
	if config.Version != 1 {
		return fmt.Errorf("namespace file version must be 1")
	}
	if len(config.Namespaces) == 0 {
		return fmt.Errorf("at least one tag namespace is required")
	}
	namespaces := map[string]struct{}{}
	for _, namespace := range config.Namespaces {
		if strings.TrimSpace(namespace.Name) == "" || strings.TrimSpace(namespace.Description) == "" {
			return fmt.Errorf("each namespace requires name and description")
		}
		key := strings.ToLower(namespace.Name)
		if _, found := namespaces[key]; found {
			return fmt.Errorf("duplicate namespace %q", namespace.Name)
		}
		namespaces[key] = struct{}{}
		if len(namespace.Tags) == 0 {
			return fmt.Errorf("namespace %s requires at least one tag definition", namespace.Name)
		}
		tags := map[string]struct{}{}
		for _, tag := range namespace.Tags {
			if strings.TrimSpace(tag.Name) == "" || strings.TrimSpace(tag.Description) == "" {
				return fmt.Errorf("each tag in namespace %s requires name and description", namespace.Name)
			}
			tagKey := strings.ToLower(tag.Name)
			if _, found := tags[tagKey]; found {
				return fmt.Errorf("duplicate tag %s.%s", namespace.Name, tag.Name)
			}
			tags[tagKey] = struct{}{}
			if len(tag.EnumValues) == 0 {
				return fmt.Errorf("tag %s.%s requires at least one enum value", namespace.Name, tag.Name)
			}
			values := map[string]struct{}{}
			for _, value := range tag.EnumValues {
				if strings.TrimSpace(value) == "" {
					return fmt.Errorf("tag %s.%s has an empty enum value", namespace.Name, tag.Name)
				}
				if _, found := values[value]; found {
					return fmt.Errorf("tag %s.%s has duplicate enum value %q", namespace.Name, tag.Name, value)
				}
				values[value] = struct{}{}
			}
		}
	}
	return nil
}

func (config DeleteTagsConfig) Validate() error {
	if config.Version != 1 {
		return fmt.Errorf("tag deletion file version must be 1")
	}
	if len(config.Namespaces) != 1 {
		return fmt.Errorf("tag deletion file must select exactly one namespace per run")
	}
	namespace := config.Namespaces[0]
	if strings.TrimSpace(namespace.Name) == "" {
		return fmt.Errorf("tag deletion namespace requires a name")
	}
	if len(namespace.Tags) == 0 {
		return fmt.Errorf("tag deletion namespace %s requires at least one tag name", namespace.Name)
	}
	tags := map[string]struct{}{}
	for _, tag := range namespace.Tags {
		if strings.TrimSpace(tag) == "" {
			return fmt.Errorf("tag deletion namespace %s contains an empty tag name", namespace.Name)
		}
		key := strings.ToLower(tag)
		if _, found := tags[key]; found {
			return fmt.Errorf("duplicate tag deletion target %s.%s", namespace.Name, tag)
		}
		tags[key] = struct{}{}
	}
	return nil
}

func cloneAndSortNamespace(input ExistingNamespace) ExistingNamespace {
	result := input
	result.Tags = append([]ExistingTag(nil), input.Tags...)
	for index := range result.Tags {
		result.Tags[index].EnumValues = append([]string(nil), result.Tags[index].EnumValues...)
		sort.Strings(result.Tags[index].EnumValues)
	}
	sort.Slice(result.Tags, func(i, j int) bool { return result.Tags[i].Name < result.Tags[j].Name })
	return result
}
