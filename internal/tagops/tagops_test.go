package tagops

import (
	"testing"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

func TestUpdatePreservesUnrelatedTags(t *testing.T) {
	beforeDefined := model.DefinedTags{
		"Existing":   {"Keep": "yes"},
		"Governance": {"Environment": "Shared"},
	}
	beforeFreeform := map[string]string{"keep": "yes"}
	afterDefined, afterFreeform, changed := Update(beforeDefined, beforeFreeform, model.TagSet{
		Defined:  map[string]map[string]string{"Governance": {"Environment": "Production"}},
		Freeform: map[string]string{"owner": "finops"},
	})
	if !changed || afterDefined["Existing"]["Keep"] != "yes" || afterFreeform["keep"] != "yes" {
		t.Fatalf("unrelated tags were not preserved: %#v %#v", afterDefined, afterFreeform)
	}
	if beforeDefined["Governance"]["Environment"] != "Shared" {
		t.Fatal("input map was mutated")
	}
}

func TestDeleteRemovesOnlySelectedTags(t *testing.T) {
	before := model.DefinedTags{"Governance": {"Environment": "Shared", "Application": "CRM"}}
	after, freeform, changed := Delete(before, map[string]string{"keep": "x", "remove": "y"}, model.TagDelete{
		Defined:  []string{"Governance.Environment"},
		Freeform: []string{"remove"},
	})
	if !changed || after["Governance"]["Application"] != "CRM" || len(after["Governance"]) != 1 {
		t.Fatalf("unexpected defined tags: %#v", after)
	}
	if freeform["keep"] != "x" || len(freeform) != 1 {
		t.Fatalf("unexpected free-form tags: %#v", freeform)
	}
}
