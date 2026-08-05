package manager

import (
	"context"
	"reflect"
	"testing"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

type fakeAdapter struct {
	states  map[string]model.ResourceState
	updates []model.ResourceState
}

func (*fakeAdapter) Kind() string            { return "compute" }
func (*fakeAdapter) ResourceTypes() []string { return []string{"instance"} }
func (adapter *fakeAdapter) Get(_ context.Context, target model.ResourceTarget) (model.ResourceState, error) {
	return adapter.states[target.OCID], nil
}
func (adapter *fakeAdapter) Update(
	_ context.Context,
	state model.ResourceState,
	defined model.DefinedTags,
	freeform map[string]string,
) error {
	state.DefinedTags = defined
	state.FreeformTags = freeform
	adapter.updates = append(adapter.updates, state)
	return nil
}

func TestApplyUpdatePreservesUnselectedTags(t *testing.T) {
	state := model.ResourceState{
		OCID: "ocid1.instance.test", Region: "eu-frankfurt-1", ResourceType: "instance",
		DefinedTags: model.DefinedTags{
			"ResourceGovernance": {"Environment": "Non-Production"},
			"Oracle-Tags":        {"CreatedBy": "user@example.com"},
		},
		FreeformTags: map[string]string{"Owner": "platform"},
	}
	adapter := &fakeAdapter{states: map[string]model.ResourceState{state.OCID: state}}
	changes, err := Apply(context.Background(), adapter, []model.ResourceState{state}, ApplyOptions{
		Operation: "update", Parallelism: 1, ConflictRetries: 1,
		Manifest: model.TagManifest{Set: model.TagSet{
			Defined:  map[string]map[string]string{"ResourceGovernance": {"Environment": "Production"}},
			Freeform: map[string]string{"ManagedBy": "test"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(adapter.updates) != 1 || changes[0].Status != "updated" {
		t.Fatalf("unexpected result: updates=%d status=%s", len(adapter.updates), changes[0].Status)
	}
	got := adapter.updates[0]
	if got.DefinedTags["Oracle-Tags"]["CreatedBy"] != "user@example.com" || got.FreeformTags["Owner"] != "platform" {
		t.Fatalf("unselected tags were not preserved: %#v %#v", got.DefinedTags, got.FreeformTags)
	}
	if got.DefinedTags["ResourceGovernance"]["Environment"] != "Production" || got.FreeformTags["ManagedBy"] != "test" {
		t.Fatalf("selected tags were not applied: %#v %#v", got.DefinedTags, got.FreeformTags)
	}
}

func TestRollbackRestoresExactMaps(t *testing.T) {
	current := model.ResourceState{
		OCID: "ocid1.instance.test", Region: "eu-frankfurt-1", ResourceType: "instance",
		DefinedTags:  model.DefinedTags{"Changed": {"Key": "new"}},
		FreeformTags: map[string]string{"New": "value"},
	}
	target := current
	target.DefinedTags = model.DefinedTags{"Original": {"Key": "old"}}
	target.FreeformTags = map[string]string{"Owner": "before"}
	adapter := &fakeAdapter{states: map[string]model.ResourceState{current.OCID: current}}
	changes, err := Apply(context.Background(), adapter, []model.ResourceState{current}, ApplyOptions{
		Operation: "rollback", Parallelism: 1, ConflictRetries: 1,
		RollbackTargets: map[string]model.ResourceState{
			stateKey(current.Region, current.ResourceType, current.OCID): target,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if changes[0].Status != "updated" || len(adapter.updates) != 1 {
		t.Fatalf("rollback was not executed: %#v", changes)
	}
	if !reflect.DeepEqual(adapter.updates[0].DefinedTags, target.DefinedTags) ||
		!reflect.DeepEqual(adapter.updates[0].FreeformTags, target.FreeformTags) {
		t.Fatalf("rollback was not exact: got %#v %#v", adapter.updates[0].DefinedTags, adapter.updates[0].FreeformTags)
	}
}

func TestLoadStatesRejectsTerminalResource(t *testing.T) {
	state := model.ResourceState{
		OCID: "ocid1.instance.test", Region: "eu-frankfurt-1", ResourceType: "instance",
		LifecycleState: "TERMINATED",
	}
	adapter := &fakeAdapter{states: map[string]model.ResourceState{state.OCID: state}}
	states, failures := LoadStates(context.Background(), adapter, []model.ResourceTarget{{
		OCID: state.OCID, Region: state.Region, ResourceType: state.ResourceType,
	}}, "update", true, 1)
	if len(states) != 0 || len(failures) != 1 || failures[0].Status != "failed-preflight" {
		t.Fatalf("terminal preflight result: states=%#v failures=%#v", states, failures)
	}
}

func TestTargetsFromRollbackUsesExactResourcesWithoutCompartmentScope(t *testing.T) {
	document := model.RollbackDocument{Resources: []model.ResourceState{{
		OCID:            "ocid1.instance.oc1.eu-frankfurt-1.test",
		Region:          "eu-frankfurt-1",
		ResourceType:    "instance",
		CompartmentOCID: "ocid1.compartment.oc1..test",
	}}}
	targets, states, err := TargetsFromRollback(document, &fakeAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || len(states) != 1 || targets[0].OCID != document.Resources[0].OCID {
		t.Fatalf("unexpected rollback targets: %#v %#v", targets, states)
	}
}
