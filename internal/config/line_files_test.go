package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefinedTagUpdates(t *testing.T) {
	path := writeTestFile(t, "# selected tags\nResourceGovernance.Application=TenancyAdmin\nOwner.Team=Cloud=Platform\n")
	manifest, err := LoadDefinedTagUpdates(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := manifest.Set.Defined["ResourceGovernance"]["Application"]; got != "TenancyAdmin" {
		t.Fatalf("Application=%q", got)
	}
	if got := manifest.Set.Defined["Owner"]["Team"]; got != "Cloud=Platform" {
		t.Fatalf("Owner.Team=%q", got)
	}
}

func TestLoadDefinedTagUpdatesRejectsDuplicate(t *testing.T) {
	path := writeTestFile(t, "Governance.Application=one\ngovernance.application=two\n")
	if _, err := LoadDefinedTagUpdates(path); err == nil {
		t.Fatal("expected duplicate assignment error")
	}
}

func TestLoadTargetsPlainAndExplicit(t *testing.T) {
	path := writeTestFile(t, "# exact allow-list\nocid1.instance.oc1.eu-frankfurt-1.test1\neu-amsterdam-1,instance,ocid1.instance.oc1.eu-amsterdam-1.test2\n")
	targets, err := LoadTargets(path, []string{"instance"})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || targets[0].Region != "eu-amsterdam-1" || targets[1].Region != "eu-frankfurt-1" {
		t.Fatalf("unexpected targets: %#v", targets)
	}
}

func TestLoadTargetsMapsOKEClusterOCID(t *testing.T) {
	path := writeTestFile(t, "ocid1.cluster.oc1.eu-frankfurt-1.test\n")
	targets, err := LoadTargets(path, []string{"clusterscluster"})
	if err != nil {
		t.Fatal(err)
	}
	if targets[0].ResourceType != "clusterscluster" {
		t.Fatalf("resource type=%q", targets[0].ResourceType)
	}
}

func TestLoadTargetsRejectsWrongExecutable(t *testing.T) {
	path := writeTestFile(t, "ocid1.vcn.oc1.eu-frankfurt-1.test\n")
	if _, err := LoadTargets(path, []string{"instance"}); err == nil {
		t.Fatal("expected unsupported target type error")
	}
}

func TestLoadTargetsRejectsDuplicateOCID(t *testing.T) {
	path := writeTestFile(t, "ocid1.instance.oc1.eu-frankfurt-1.test\neu-frankfurt-1,ocid1.instance.oc1.eu-frankfurt-1.test\n")
	if _, err := LoadTargets(path, []string{"instance"}); err == nil {
		t.Fatal("expected duplicate OCID error")
	}
}
