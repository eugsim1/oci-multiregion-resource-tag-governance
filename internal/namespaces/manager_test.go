package namespaces

import (
	"context"
	"testing"
)

type fakeAPI struct {
	existing       []ExistingNamespace
	created        int
	updated        int
	deleted        int
	deletedTags    int
	deletedTagList []ExistingTag
}

func (api *fakeAPI) List(context.Context, []string) ([]ExistingNamespace, error) {
	return api.existing, nil
}
func (api *fakeAPI) CreateNamespace(context.Context, string, NamespaceSpec) (ExistingNamespace, error) {
	api.created++
	return ExistingNamespace{ID: "namespace-id"}, nil
}
func (api *fakeAPI) UpdateNamespace(context.Context, ExistingNamespace, NamespaceSpec) error {
	api.updated++
	return nil
}
func (api *fakeAPI) CreateTag(context.Context, string, TagSpec) error {
	api.created++
	return nil
}
func (api *fakeAPI) UpdateTag(context.Context, string, ExistingTag, TagSpec) error {
	api.updated++
	return nil
}
func (api *fakeAPI) DeleteTags(_ context.Context, _ string, tags []ExistingTag) (string, error) {
	api.deletedTags++
	api.deletedTagList = append([]ExistingTag(nil), tags...)
	return "tag-work-request", nil
}
func (api *fakeAPI) CascadeDelete(context.Context, string) (string, error) {
	api.deleted++
	return "work-request", nil
}

func TestDryRunDeleteTagsPreservesUnselectedDefinitions(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{existingNamespaceForDeletion()}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("Environment"), ApplyOptions{
		Operation: "delete-tags", DryRun: true, TenancyOCID: "tenancy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Status != "planned-delete-tags" {
		t.Fatalf("unexpected changes: %#v", changes)
	}
	if api.deletedTags != 0 {
		t.Fatalf("dry-run invoked tag deletion: %#v", api)
	}
	if len(changes[0].After.Tags) != 2 {
		t.Fatalf("predicted state lost an unselected tag: %#v", changes[0].After)
	}
	for _, tag := range changes[0].After.Tags {
		if tag.Name == "Owner" && tag.LifecycleState != "ACTIVE" {
			t.Fatalf("unselected tag was changed: %#v", tag)
		}
	}
}

func TestDeleteTagsValidatesConfigBeforeUse(t *testing.T) {
	api := &fakeAPI{}
	if _, err := ApplyTagDeletions(context.Background(), api, DeleteTagsConfig{}, ApplyOptions{DryRun: true}); err == nil {
		t.Fatal("expected invalid deletion config to fail")
	}
}

func TestExecuteDeleteTagsUsesOneBulkRequest(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{existingNamespaceForDeletion()}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("Environment", "Owner"), ApplyOptions{
		Operation: "delete-tags", DryRun: false, TenancyOCID: "tenancy", AllowTagDelete: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Status != "tag-deletion-requested" || changes[0].WorkRequest != "tag-work-request" {
		t.Fatalf("unexpected changes: %#v", changes)
	}
	if api.deletedTags != 1 || len(api.deletedTagList) != 2 {
		t.Fatalf("expected one bulk deletion containing two tags: %#v", api)
	}
}

func TestDeleteTagsRequiresExplicitAllowFlag(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{existingNamespaceForDeletion()}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("Environment"), ApplyOptions{
		Operation: "delete-tags", DryRun: false, TenancyOCID: "tenancy",
	})
	if err == nil || len(changes) != 1 || changes[0].Status != "failed" {
		t.Fatalf("expected guarded failure, got changes=%#v err=%v", changes, err)
	}
	if api.deletedTags != 0 {
		t.Fatalf("guarded failure invoked deletion: %#v", api)
	}
}

func TestDeleteTagsIsUnchangedWhenAllTargetsAreAbsent(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{existingNamespaceForDeletion()}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("AlreadyDeleted"), ApplyOptions{
		Operation: "delete-tags", DryRun: false, TenancyOCID: "tenancy", AllowTagDelete: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Status != "unchanged" || api.deletedTags != 0 {
		t.Fatalf("unexpected idempotent result: changes=%#v api=%#v", changes, api)
	}
}

func TestDeleteTagsRejectsMixedPresentAndMissingTargets(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{existingNamespaceForDeletion()}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("Environment", "Typo"), ApplyOptions{
		Operation: "delete-tags", DryRun: true, TenancyOCID: "tenancy",
	})
	if err == nil || len(changes) != 1 || changes[0].Status != "failed" || api.deletedTags != 0 {
		t.Fatalf("expected preflight failure, got changes=%#v api=%#v err=%v", changes, api, err)
	}
}

func TestDeleteTagsRejectsConcurrentDeletion(t *testing.T) {
	namespace := existingNamespaceForDeletion()
	namespace.Tags[1].LifecycleState = "DELETING"
	api := &fakeAPI{existing: []ExistingNamespace{namespace}}
	changes, err := ApplyTagDeletions(context.Background(), api, testDeleteTagsConfig("Environment"), ApplyOptions{
		Operation: "delete-tags", DryRun: true, TenancyOCID: "tenancy",
	})
	if err == nil || len(changes) != 1 || changes[0].Status != "failed" || api.deletedTags != 0 {
		t.Fatalf("expected concurrent-deletion failure, got changes=%#v api=%#v err=%v", changes, api, err)
	}
}

func existingNamespaceForDeletion() ExistingNamespace {
	return ExistingNamespace{
		ID: "namespace-id", CompartmentOCID: "tenancy", Name: "ResourceGovernance",
		Description: "governance", LifecycleState: "ACTIVE",
		Tags: []ExistingTag{
			{ID: "tag-environment", Name: "Environment", Description: "environment", LifecycleState: "ACTIVE"},
			{ID: "tag-owner", Name: "Owner", Description: "owner", LifecycleState: "ACTIVE"},
		},
	}
}

func testDeleteTagsConfig(tags ...string) DeleteTagsConfig {
	return DeleteTagsConfig{Version: 1, Namespaces: []DeleteTagsNamespaceSpec{{
		Name: "ResourceGovernance", Tags: tags,
	}}}
}

func TestDryRunCreateDoesNotWrite(t *testing.T) {
	api := &fakeAPI{}
	changes, err := Apply(context.Background(), api, testConfig(), ApplyOptions{
		Operation: "create", DryRun: true, TenancyOCID: "tenancy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Status != "planned-create" {
		t.Fatalf("unexpected changes: %#v", changes)
	}
	if api.created != 0 || api.updated != 0 || api.deleted != 0 || api.deletedTags != 0 {
		t.Fatalf("dry-run invoked mutation methods: %#v", api)
	}
}

func TestUpdatePreservesUnspecifiedTagDefinitions(t *testing.T) {
	api := &fakeAPI{existing: []ExistingNamespace{{
		ID: "namespace-id", CompartmentOCID: "tenancy", Name: "ResourceGovernance",
		Description: "old", LifecycleState: "ACTIVE",
		Tags: []ExistingTag{
			{Name: "Environment", Description: "old", EnumValues: []string{"Development"}},
			{Name: "Unmanaged", Description: "must remain", EnumValues: []string{"Value"}},
		},
	}}}
	changes, err := Apply(context.Background(), api, testConfig(), ApplyOptions{
		Operation: "update", DryRun: true, TenancyOCID: "tenancy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if changes[0].Status != "planned-update" {
		t.Fatalf("unexpected status: %s", changes[0].Status)
	}
	found := false
	for _, tag := range changes[0].After.Tags {
		if tag.Name == "Unmanaged" && tag.Description == "must remain" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unspecified tag definition missing from predicted after state: %#v", changes[0].After)
	}
}

func testConfig() Config {
	return Config{Version: 1, Namespaces: []NamespaceSpec{{
		Name: "ResourceGovernance", Description: "desired",
		Tags: []TagSpec{{Name: "Environment", Description: "environment", EnumValues: []string{"Production"}}},
	}}}
}
