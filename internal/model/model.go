package model

import "time"

type DefinedTags map[string]map[string]interface{}

type TagSet struct {
	Defined  map[string]map[string]string `yaml:"defined" json:"defined"`
	Freeform map[string]string            `yaml:"freeform" json:"freeform"`
}

type TagDelete struct {
	Defined  []string `yaml:"defined" json:"defined"`
	Freeform []string `yaml:"freeform" json:"freeform"`
}

type TagManifest struct {
	Version int       `yaml:"version" json:"version"`
	Set     TagSet    `yaml:"set" json:"set"`
	Delete  TagDelete `yaml:"delete" json:"delete"`
}

type ResourceTarget struct {
	OCID            string
	Region          string
	ResourceType    string
	DisplayName     string
	CompartmentOCID string
	LifecycleState  string
}

type ResourceState struct {
	OCID            string            `json:"ocid"`
	Region          string            `json:"region"`
	ResourceType    string            `json:"resource_type"`
	DisplayName     string            `json:"display_name"`
	CompartmentOCID string            `json:"compartment_ocid"`
	LifecycleState  string            `json:"lifecycle_state"`
	ETag            string            `json:"-"`
	DefinedTags     DefinedTags       `json:"defined_tags"`
	FreeformTags    map[string]string `json:"freeform_tags"`
}

type RollbackDocument struct {
	Version               int             `json:"version"`
	CreatedAt             time.Time       `json:"created_at"`
	ResourceKind          string          `json:"resource_kind"`
	TenancyOCID           string          `json:"tenancy_ocid"`
	TargetFile            string          `json:"target_file,omitempty"`
	MasterCompartmentOCID string          `json:"master_compartment_ocid,omitempty"`
	ScopeCompartmentOCIDs []string        `json:"scope_compartment_ocids,omitempty"`
	Regions               []string        `json:"regions"`
	Resources             []ResourceState `json:"resources"`
}

type Change struct {
	TimestampUTC    time.Time         `json:"timestamp_utc"`
	Operation       string            `json:"operation"`
	DryRun          bool              `json:"dry_run"`
	ResourceType    string            `json:"resource_type"`
	OCID            string            `json:"ocid"`
	DisplayName     string            `json:"display_name"`
	Region          string            `json:"region"`
	CompartmentOCID string            `json:"compartment_ocid"`
	Status          string            `json:"status"`
	Error           string            `json:"error,omitempty"`
	BeforeDefined   DefinedTags       `json:"before_defined_tags"`
	BeforeFreeform  map[string]string `json:"before_freeform_tags"`
	AfterDefined    DefinedTags       `json:"after_defined_tags"`
	AfterFreeform   map[string]string `json:"after_freeform_tags"`
}

type RunSummary struct {
	Version               int            `json:"version"`
	StartedAt             time.Time      `json:"started_at"`
	CompletedAt           time.Time      `json:"completed_at"`
	ResourceKind          string         `json:"resource_kind"`
	Operation             string         `json:"operation"`
	DryRun                bool           `json:"dry_run"`
	TenancyOCID           string         `json:"tenancy_ocid"`
	TargetFile            string         `json:"target_file,omitempty"`
	MasterCompartmentOCID string         `json:"master_compartment_ocid,omitempty"`
	ScopeCompartmentOCIDs []string       `json:"scope_compartment_ocids,omitempty"`
	Regions               []string       `json:"regions"`
	Counts                map[string]int `json:"counts"`
	CSVReport             string         `json:"csv_report"`
	RollbackFile          string         `json:"rollback_file"`
}
