package namespaces

import (
	"context"
	"testing"
)

type fakeAPI struct {
	existing []ExistingNamespace
	created  int
	updated  int
	deleted  int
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
func (api *fakeAPI) CascadeDelete(context.Context, string) (string, error) {
	api.deleted++
	return "work-request", nil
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
	if api.created != 0 || api.updated != 0 || api.deleted != 0 {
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
