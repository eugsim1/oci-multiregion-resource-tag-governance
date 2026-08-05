package oke

import (
	"context"
	"fmt"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/containerengine"
)

type Adapter struct {
	runtime *ociruntime.Runtime
}

func New(runtime *ociruntime.Runtime) *Adapter {
	return &Adapter{runtime: runtime}
}

func (*Adapter) Kind() string { return "oke" }

// clusterscluster is the suite's canonical OKE cluster resource type. Target
// parsing maps the OCI OCID type "cluster" to this value.
func (*Adapter) ResourceTypes() []string { return []string{"clusterscluster"} }

func (a *Adapter) Get(ctx context.Context, target model.ResourceTarget) (model.ResourceState, error) {
	client, err := a.runtime.OKEClient(target.Region)
	if err != nil {
		return model.ResourceState{}, err
	}
	response, err := client.GetCluster(ctx, containerengine.GetClusterRequest{ClusterId: common.String(target.OCID)})
	if err != nil {
		return model.ResourceState{}, fmt.Errorf("get OKE cluster %s: %w", target.OCID, err)
	}
	return model.ResourceState{
		OCID:            value(response.Id),
		Region:          target.Region,
		ResourceType:    "clusterscluster",
		DisplayName:     value(response.Name),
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
	client, err := a.runtime.OKEClient(state.Region)
	if err != nil {
		return err
	}
	request := containerengine.UpdateClusterRequest{
		ClusterId: common.String(state.OCID),
		UpdateClusterDetails: containerengine.UpdateClusterDetails{
			DefinedTags:  map[string]map[string]interface{}(defined),
			FreeformTags: freeform,
		},
	}
	if state.ETag != "" {
		request.IfMatch = common.String(state.ETag)
	}
	_, err = client.UpdateCluster(ctx, request)
	return ociruntime.WrapUpdateError(err)
}

func value(input *string) string {
	if input == nil {
		return ""
	}
	return *input
}
