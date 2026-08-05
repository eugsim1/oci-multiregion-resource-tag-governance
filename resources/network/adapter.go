package network

import (
	"context"
	"fmt"
	"strings"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
)

type Adapter struct {
	runtime *ociruntime.Runtime
}

func New(runtime *ociruntime.Runtime) *Adapter {
	return &Adapter{runtime: runtime}
}

func (*Adapter) Kind() string { return "network" }

func (*Adapter) ResourceTypes() []string {
	return []string{"vcn", "subnet", "securitylist", "networksecuritygroup"}
}

func (a *Adapter) Get(ctx context.Context, target model.ResourceTarget) (model.ResourceState, error) {
	client, err := a.runtime.NetworkClient(target.Region)
	if err != nil {
		return model.ResourceState{}, err
	}
	switch strings.ToLower(target.ResourceType) {
	case "vcn":
		response, err := client.GetVcn(ctx, core.GetVcnRequest{VcnId: common.String(target.OCID)})
		if err != nil {
			return model.ResourceState{}, fmt.Errorf("get VCN %s: %w", target.OCID, err)
		}
		return state(target, response.Id, response.DisplayName, response.CompartmentId,
			string(response.LifecycleState), response.Etag, response.DefinedTags, response.FreeformTags), nil
	case "subnet":
		response, err := client.GetSubnet(ctx, core.GetSubnetRequest{SubnetId: common.String(target.OCID)})
		if err != nil {
			return model.ResourceState{}, fmt.Errorf("get subnet %s: %w", target.OCID, err)
		}
		return state(target, response.Id, response.DisplayName, response.CompartmentId,
			string(response.LifecycleState), response.Etag, response.DefinedTags, response.FreeformTags), nil
	case "securitylist":
		response, err := client.GetSecurityList(ctx, core.GetSecurityListRequest{SecurityListId: common.String(target.OCID)})
		if err != nil {
			return model.ResourceState{}, fmt.Errorf("get security list %s: %w", target.OCID, err)
		}
		return state(target, response.Id, response.DisplayName, response.CompartmentId,
			string(response.LifecycleState), response.Etag, response.DefinedTags, response.FreeformTags), nil
	case "networksecuritygroup":
		response, err := client.GetNetworkSecurityGroup(ctx, core.GetNetworkSecurityGroupRequest{
			NetworkSecurityGroupId: common.String(target.OCID),
		})
		if err != nil {
			return model.ResourceState{}, fmt.Errorf("get NSG %s: %w", target.OCID, err)
		}
		return state(target, response.Id, response.DisplayName, response.CompartmentId,
			string(response.LifecycleState), response.Etag, response.DefinedTags, response.FreeformTags), nil
	default:
		return model.ResourceState{}, fmt.Errorf("unsupported network resource type %q", target.ResourceType)
	}
}

func (a *Adapter) Update(
	ctx context.Context,
	resource model.ResourceState,
	defined model.DefinedTags,
	freeform map[string]string,
) error {
	client, err := a.runtime.NetworkClient(resource.Region)
	if err != nil {
		return err
	}
	ifMatch := pointerIfNotEmpty(resource.ETag)
	switch strings.ToLower(resource.ResourceType) {
	case "vcn":
		_, err = client.UpdateVcn(ctx, core.UpdateVcnRequest{
			VcnId: common.String(resource.OCID),
			UpdateVcnDetails: core.UpdateVcnDetails{
				DefinedTags:  map[string]map[string]interface{}(defined),
				FreeformTags: freeform,
			},
			IfMatch: ifMatch,
		})
	case "subnet":
		_, err = client.UpdateSubnet(ctx, core.UpdateSubnetRequest{
			SubnetId: common.String(resource.OCID),
			UpdateSubnetDetails: core.UpdateSubnetDetails{
				DefinedTags:  map[string]map[string]interface{}(defined),
				FreeformTags: freeform,
			},
			IfMatch: ifMatch,
		})
	case "securitylist":
		_, err = client.UpdateSecurityList(ctx, core.UpdateSecurityListRequest{
			SecurityListId: common.String(resource.OCID),
			UpdateSecurityListDetails: core.UpdateSecurityListDetails{
				DefinedTags:  map[string]map[string]interface{}(defined),
				FreeformTags: freeform,
			},
			IfMatch: ifMatch,
		})
	case "networksecuritygroup":
		_, err = client.UpdateNetworkSecurityGroup(ctx, core.UpdateNetworkSecurityGroupRequest{
			NetworkSecurityGroupId: common.String(resource.OCID),
			UpdateNetworkSecurityGroupDetails: core.UpdateNetworkSecurityGroupDetails{
				DefinedTags:  map[string]map[string]interface{}(defined),
				FreeformTags: freeform,
			},
			IfMatch: ifMatch,
		})
	default:
		return fmt.Errorf("unsupported network resource type %q", resource.ResourceType)
	}
	return ociruntime.WrapUpdateError(err)
}

func state(
	target model.ResourceTarget,
	id, displayName, compartmentID *string,
	lifecycle string,
	etag *string,
	defined map[string]map[string]interface{},
	freeform map[string]string,
) model.ResourceState {
	return model.ResourceState{
		OCID:            value(id),
		Region:          target.Region,
		ResourceType:    strings.ToLower(target.ResourceType),
		DisplayName:     value(displayName),
		CompartmentOCID: value(compartmentID),
		LifecycleState:  lifecycle,
		ETag:            value(etag),
		DefinedTags:     model.DefinedTags(defined),
		FreeformTags:    freeform,
	}
}

func pointerIfNotEmpty(input string) *string {
	if input == "" {
		return nil
	}
	return common.String(input)
}

func value(input *string) string {
	if input == nil {
		return ""
	}
	return *input
}
