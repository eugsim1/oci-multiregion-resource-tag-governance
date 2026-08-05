package cli

import (
	"strings"
	"testing"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

func TestUpdateRequiresExactTargetAndOneTagInput(t *testing.T) {
	valid := resourceOptions{
		operation:       "update",
		targetFile:      "targets.txt",
		definedTagsFile: "tags.txt",
		dryRun:          true,
		parallelism:     8,
		maxResources:    100,
		conflictRetries: 3,
	}
	if err := validateResourceOptions(valid); err != nil {
		t.Fatal(err)
	}

	missingTargets := valid
	missingTargets.targetFile = ""
	if err := validateResourceOptions(missingTargets); err == nil || !strings.Contains(err.Error(), "--target-file") {
		t.Fatalf("expected target-file error, got %v", err)
	}

	bothTagInputs := valid
	bothTagInputs.tagFile = "manifest.yaml"
	if err := validateResourceOptions(bothTagInputs); err == nil {
		t.Fatal("expected mutually exclusive tag input error")
	}
}

func TestRollbackUsesOnlyRollbackDocument(t *testing.T) {
	valid := resourceOptions{
		operation:       "rollback",
		rollbackFile:    "rollback.json",
		dryRun:          true,
		parallelism:     8,
		maxResources:    100,
		conflictRetries: 3,
	}
	if err := validateResourceOptions(valid); err != nil {
		t.Fatal(err)
	}
	valid.targetFile = "targets.txt"
	if err := validateResourceOptions(valid); err == nil {
		t.Fatal("expected rollback target-file rejection")
	}
}

func TestTargetRegionsDeduplicates(t *testing.T) {
	regions := targetRegions([]model.ResourceTarget{
		{Region: "eu-frankfurt-1"},
		{Region: "eu-frankfurt-1"},
		{Region: "eu-amsterdam-1"},
	})
	if len(regions) != 2 {
		t.Fatalf("regions=%#v", regions)
	}
}
