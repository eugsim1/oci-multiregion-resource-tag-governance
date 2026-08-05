package autonomousdatabase

import (
	"context"
	"fmt"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	ociruntime "github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/oci"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/database"
)

type Adapter struct {
	runtime *ociruntime.Runtime
}

func New(runtime *ociruntime.Runtime) *Adapter {
	return &Adapter{runtime: runtime}
}

func (*Adapter) Kind() string { return "autonomous-database" }

func (*Adapter) ResourceTypes() []string { return []string{"autonomousdatabase"} }

func (a *Adapter) Get(ctx context.Context, target model.ResourceTarget) (model.ResourceState, error) {
	client, err := a.runtime.DatabaseClient(target.Region)
	if err != nil {
		return model.ResourceState{}, err
	}
	response, err := client.GetAutonomousDatabase(ctx, database.GetAutonomousDatabaseRequest{
		AutonomousDatabaseId: common.String(target.OCID),
	})
	if err != nil {
		return model.ResourceState{}, fmt.Errorf("get Autonomous Database %s: %w", target.OCID, err)
	}
	return model.ResourceState{
		OCID:            value(response.Id),
		Region:          target.Region,
		ResourceType:    "autonomousdatabase",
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
	client, err := a.runtime.DatabaseClient(state.Region)
	if err != nil {
		return err
	}
	request := database.UpdateAutonomousDatabaseRequest{
		AutonomousDatabaseId: common.String(state.OCID),
		UpdateAutonomousDatabaseDetails: database.UpdateAutonomousDatabaseDetails{
			DefinedTags:  map[string]map[string]interface{}(defined),
			FreeformTags: freeform,
		},
	}
	if state.ETag != "" {
		request.IfMatch = common.String(state.ETag)
	}
	_, err = client.UpdateAutonomousDatabase(ctx, request)
	return ociruntime.WrapUpdateError(err)
}

func value(input *string) string {
	if input == nil {
		return ""
	}
	return *input
}
