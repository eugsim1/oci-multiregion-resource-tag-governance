package compute

import (
	"context"
	"fmt"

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

func (*Adapter) Kind() string { return "compute" }

func (*Adapter) ResourceTypes() []string { return []string{"instance"} }

func (a *Adapter) Get(ctx context.Context, target model.ResourceTarget) (model.ResourceState, error) {
	client, err := a.runtime.ComputeClient(target.Region)
	if err != nil {
		return model.ResourceState{}, err
	}
	response, err := client.GetInstance(ctx, core.GetInstanceRequest{InstanceId: common.String(target.OCID)})
	if err != nil {
		return model.ResourceState{}, fmt.Errorf("get Compute instance %s: %w", target.OCID, err)
	}
	return model.ResourceState{
		OCID:            value(response.Id),
		Region:          target.Region,
		ResourceType:    "instance",
		DisplayName:     value(response.DisplayName),
		CompartmentOCID: value(response.CompartmentId),
		LifecycleState:  string(response.LifecycleState),
		ETag:            value(response.Etag),
		DefinedTags:     model.DefinedTags(response.DefinedTags),
		FreeformTags:    response.FreeformTags,
	}, nil
}

func (a *Adapter) Update(
	ctx context.Context,
	state model.ResourceState,
	defined model.DefinedTags,
	freeform map[string]string,
) error {
	client, err := a.runtime.ComputeClient(state.Region)
	if err != nil {
		return err
	}
	request := core.UpdateInstanceRequest{
		InstanceId: common.String(state.OCID),
		UpdateInstanceDetails: core.UpdateInstanceDetails{
			DefinedTags:  map[string]map[string]interface{}(defined),
			FreeformTags: freeform,
		},
	}
	if state.ETag != "" {
		request.IfMatch = common.String(state.ETag)
	}
	_, err = client.UpdateInstance(ctx, request)
	return ociruntime.WrapUpdateError(err)
}

func value(input *string) string {
	if input == nil {
		return ""
	}
	return *input
}
