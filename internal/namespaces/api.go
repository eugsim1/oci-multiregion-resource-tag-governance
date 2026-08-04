package namespaces

import (
	"context"
	"fmt"
	"strings"

	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/identity"
)

type API interface {
	List(ctx context.Context, names []string) ([]ExistingNamespace, error)
	CreateNamespace(ctx context.Context, compartmentOCID string, spec NamespaceSpec) (ExistingNamespace, error)
	UpdateNamespace(ctx context.Context, current ExistingNamespace, spec NamespaceSpec) error
	CreateTag(ctx context.Context, namespaceID string, spec TagSpec) error
	UpdateTag(ctx context.Context, namespaceID string, current ExistingTag, spec TagSpec) error
	CascadeDelete(ctx context.Context, namespaceID string) (string, error)
}

type OCIAPI struct {
	runtime *ociruntime.Runtime
}

func NewOCIAPI(runtime *ociruntime.Runtime) *OCIAPI {
	return &OCIAPI{runtime: runtime}
}

func (api *OCIAPI) List(ctx context.Context, names []string) ([]ExistingNamespace, error) {
	client := api.runtime.IdentityClient()
	wanted := map[string]struct{}{}
	for _, name := range names {
		wanted[strings.ToLower(name)] = struct{}{}
	}
	var namespaces []ExistingNamespace
	page := ""
	for {
		request := identity.ListTagNamespacesRequest{
			CompartmentId:          common.String(api.runtime.TenancyOCID()),
			IncludeSubcompartments: common.Bool(true),
			Limit:                  common.Int(1000),
		}
		if page != "" {
			request.Page = common.String(page)
		}
		response, err := client.ListTagNamespaces(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("list tag namespaces: %w", err)
		}
		for _, item := range response.Items {
			if _, selected := wanted[strings.ToLower(text(item.Name))]; !selected {
				continue
			}
			namespace := ExistingNamespace{
				ID:              text(item.Id),
				CompartmentOCID: text(item.CompartmentId),
				Name:            text(item.Name),
				Description:     text(item.Description),
				IsRetired:       boolean(item.IsRetired),
				LifecycleState:  string(item.LifecycleState),
			}
			tags, err := api.listTags(ctx, namespace.ID)
			if err != nil {
				return nil, fmt.Errorf("list tag definitions for %s: %w", namespace.Name, err)
			}
			namespace.Tags = tags
			namespaces = append(namespaces, cloneAndSortNamespace(namespace))
		}
		page = text(response.OpcNextPage)
		if page == "" {
			return namespaces, nil
		}
	}
}

func (api *OCIAPI) CreateNamespace(
	ctx context.Context,
	compartmentOCID string,
	spec NamespaceSpec,
) (ExistingNamespace, error) {
	response, err := api.runtime.IdentityClient().CreateTagNamespace(ctx, identity.CreateTagNamespaceRequest{
		CreateTagNamespaceDetails: identity.CreateTagNamespaceDetails{
			CompartmentId: common.String(compartmentOCID),
			Name:          common.String(spec.Name),
			Description:   common.String(spec.Description),
		},
	})
	if err != nil {
		return ExistingNamespace{}, fmt.Errorf("create tag namespace %s: %w", spec.Name, err)
	}
	return ExistingNamespace{
		ID:              text(response.Id),
		CompartmentOCID: text(response.CompartmentId),
		Name:            text(response.Name),
		Description:     text(response.Description),
		IsRetired:       boolean(response.IsRetired),
		LifecycleState:  string(response.LifecycleState),
	}, nil
}

func (api *OCIAPI) UpdateNamespace(ctx context.Context, current ExistingNamespace, spec NamespaceSpec) error {
	_, err := api.runtime.IdentityClient().UpdateTagNamespace(ctx, identity.UpdateTagNamespaceRequest{
		TagNamespaceId: common.String(current.ID),
		UpdateTagNamespaceDetails: identity.UpdateTagNamespaceDetails{
			Description: common.String(spec.Description),
			IsRetired:   common.Bool(false),
		},
	})
	if err != nil {
		return fmt.Errorf("update tag namespace %s: %w", current.Name, err)
	}
	return nil
}

func (api *OCIAPI) CreateTag(ctx context.Context, namespaceID string, spec TagSpec) error {
	_, err := api.runtime.IdentityClient().CreateTag(ctx, identity.CreateTagRequest{
		TagNamespaceId: common.String(namespaceID),
		CreateTagDetails: identity.CreateTagDetails{
			Name:           common.String(spec.Name),
			Description:    common.String(spec.Description),
			IsCostTracking: common.Bool(spec.IsCostTracking),
			Validator: identity.EnumTagDefinitionValidator{
				Values: append([]string(nil), spec.EnumValues...),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("create tag definition %s: %w", spec.Name, err)
	}
	return nil
}

func (api *OCIAPI) UpdateTag(
	ctx context.Context,
	namespaceID string,
	current ExistingTag,
	spec TagSpec,
) error {
	_, err := api.runtime.IdentityClient().UpdateTag(ctx, identity.UpdateTagRequest{
		TagNamespaceId: common.String(namespaceID),
		TagName:        common.String(current.Name),
		UpdateTagDetails: identity.UpdateTagDetails{
			Description:    common.String(spec.Description),
			IsRetired:      common.Bool(false),
			IsCostTracking: common.Bool(spec.IsCostTracking),
			Validator: identity.EnumTagDefinitionValidator{
				Values: append([]string(nil), spec.EnumValues...),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("update tag definition %s: %w", current.Name, err)
	}
	return nil
}

func (api *OCIAPI) CascadeDelete(ctx context.Context, namespaceID string) (string, error) {
	client := api.runtime.IdentityClient()
	_, err := client.UpdateTagNamespace(ctx, identity.UpdateTagNamespaceRequest{
		TagNamespaceId: common.String(namespaceID),
		UpdateTagNamespaceDetails: identity.UpdateTagNamespaceDetails{
			IsRetired: common.Bool(true),
		},
	})
	if err != nil {
		return "", fmt.Errorf("retire tag namespace %s: %w", namespaceID, err)
	}
	response, err := client.CascadeDeleteTagNamespace(ctx, identity.CascadeDeleteTagNamespaceRequest{
		TagNamespaceId: common.String(namespaceID),
	})
	if err != nil {
		return "", fmt.Errorf("cascade-delete tag namespace %s after retirement: %w", namespaceID, err)
	}
	return text(response.OpcWorkRequestId), nil
}

func (api *OCIAPI) listTags(ctx context.Context, namespaceID string) ([]ExistingTag, error) {
	client := api.runtime.IdentityClient()
	page := ""
	var result []ExistingTag
	for {
		request := identity.ListTagsRequest{
			TagNamespaceId: common.String(namespaceID),
			Limit:          common.Int(1000),
		}
		if page != "" {
			request.Page = common.String(page)
		}
		response, err := client.ListTags(ctx, request)
		if err != nil {
			return nil, err
		}
		for _, summary := range response.Items {
			name := text(summary.Name)
			detail, err := client.GetTag(ctx, identity.GetTagRequest{
				TagNamespaceId: common.String(namespaceID),
				TagName:        common.String(name),
			})
			if err != nil {
				return nil, fmt.Errorf("get tag %s: %w", name, err)
			}
			result = append(result, ExistingTag{
				Name:           name,
				Description:    text(detail.Description),
				EnumValues:     enumValues(detail.Validator),
				IsRetired:      boolean(detail.IsRetired),
				IsCostTracking: boolean(detail.IsCostTracking),
			})
		}
		page = text(response.OpcNextPage)
		if page == "" {
			return result, nil
		}
	}
}

func enumValues(validator identity.BaseTagDefinitionValidator) []string {
	switch value := validator.(type) {
	case identity.EnumTagDefinitionValidator:
		return append([]string(nil), value.Values...)
	case *identity.EnumTagDefinitionValidator:
		return append([]string(nil), value.Values...)
	default:
		return nil
	}
}

func text(input *string) string {
	if input == nil {
		return ""
	}
	return *input
}

func boolean(input *bool) bool {
	return input != nil && *input
}
