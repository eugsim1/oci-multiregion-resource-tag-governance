package oci

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/common/auth"
	"github.com/oracle/oci-go-sdk/v65/containerengine"
	"github.com/oracle/oci-go-sdk/v65/core"
	"github.com/oracle/oci-go-sdk/v65/database"
	"github.com/oracle/oci-go-sdk/v65/identity"
	"github.com/oracle/oci-go-sdk/v65/resourcesearch"
)

type AuthOptions struct {
	Mode       string
	ConfigFile string
	Profile    string
	Region     string
}

type Region struct {
	Name   string
	Home   bool
	Status string
}

type Runtime struct {
	provider common.ConfigurationProvider
	tenancy  string
	identity identity.IdentityClient
	regions  []Region

	mu       sync.Mutex
	search   map[string]*resourcesearch.ResourceSearchClient
	compute  map[string]*core.ComputeClient
	network  map[string]*core.VirtualNetworkClient
	database map[string]*database.DatabaseClient
	oke      map[string]*containerengine.ContainerEngineClient
}

func NewRuntime(ctx context.Context, options AuthOptions) (*Runtime, error) {
	var provider common.ConfigurationProvider
	var err error
	switch strings.ToLower(options.Mode) {
	case "config_file", "config", "api_key", "":
		provider = common.CustomProfileConfigProvider(options.ConfigFile, options.Profile)
	case "instance_principal", "instance-principal":
		provider, err = auth.InstancePrincipalConfigurationProvider()
		if err != nil {
			return nil, fmt.Errorf("create instance-principal provider: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported authentication mode %q", options.Mode)
	}

	tenancy, err := provider.TenancyOCID()
	if err != nil {
		return nil, fmt.Errorf("resolve tenancy OCID: %w", err)
	}
	identityClient, err := identity.NewIdentityClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("create Identity client: %w", err)
	}
	if options.Region != "" {
		identityClient.SetRegion(options.Region)
	}
	response, err := identityClient.ListRegionSubscriptions(ctx, identity.ListRegionSubscriptionsRequest{
		TenancyId: common.String(tenancy),
	})
	if err != nil {
		return nil, fmt.Errorf("list subscribed regions: %w", err)
	}
	regions := make([]Region, 0, len(response.Items))
	homeRegion := ""
	for _, item := range response.Items {
		region := Region{
			Name:   stringValue(item.RegionName),
			Home:   boolValue(item.IsHomeRegion),
			Status: string(item.Status),
		}
		regions = append(regions, region)
		if region.Home {
			homeRegion = region.Name
		}
	}
	if homeRegion != "" {
		identityClient.SetRegion(homeRegion)
	}
	return &Runtime{
		provider: provider,
		tenancy:  tenancy,
		identity: identityClient,
		regions:  regions,
		search:   map[string]*resourcesearch.ResourceSearchClient{},
		compute:  map[string]*core.ComputeClient{},
		network:  map[string]*core.VirtualNetworkClient{},
		database: map[string]*database.DatabaseClient{},
		oke:      map[string]*containerengine.ContainerEngineClient{},
	}, nil
}

func (r *Runtime) TenancyOCID() string {
	return r.tenancy
}

func (r *Runtime) IdentityClient() *identity.IdentityClient {
	return &r.identity
}

func (r *Runtime) SelectRegions(include, exclude []string) ([]string, error) {
	available := map[string]Region{}
	for _, region := range r.regions {
		if strings.EqualFold(region.Status, "READY") {
			available[strings.ToLower(region.Name)] = region
		}
	}
	excluded := map[string]struct{}{}
	for _, name := range exclude {
		excluded[strings.ToLower(strings.TrimSpace(name))] = struct{}{}
	}
	var selected []string
	if len(include) > 0 {
		for _, name := range include {
			key := strings.ToLower(strings.TrimSpace(name))
			region, found := available[key]
			if !found {
				return nil, fmt.Errorf("region %q is not a READY tenancy subscription", name)
			}
			if _, blocked := excluded[key]; !blocked {
				selected = append(selected, region.Name)
			}
		}
	} else {
		for key, region := range available {
			if _, blocked := excluded[key]; !blocked {
				selected = append(selected, region.Name)
			}
		}
	}
	sort.Strings(selected)
	if len(selected) == 0 {
		return nil, fmt.Errorf("no READY regions selected")
	}
	return uniqueStrings(selected), nil
}

func (r *Runtime) ResolveCompartmentScope(
	ctx context.Context,
	masterCompartmentOCID string,
	includeDescendants bool,
) ([]string, error) {
	if strings.TrimSpace(masterCompartmentOCID) == "" {
		return nil, fmt.Errorf("master compartment OCID is required")
	}
	parentOCID := r.tenancy
	if masterCompartmentOCID != r.tenancy {
		response, err := r.identity.GetCompartment(ctx, identity.GetCompartmentRequest{
			CompartmentId: common.String(masterCompartmentOCID),
		})
		if err != nil {
			return nil, fmt.Errorf("get master compartment %s: %w", masterCompartmentOCID, err)
		}
		if !strings.EqualFold(string(response.LifecycleState), "ACTIVE") {
			return nil, fmt.Errorf("master compartment %s is not ACTIVE", masterCompartmentOCID)
		}
		parentOCID = stringValue(response.CompartmentId)
		if parentOCID == "" {
			parentOCID = r.tenancy
		}
	}

	result := []string{masterCompartmentOCID}
	page := ""
	for {
		request := identity.ListCompartmentsRequest{
			CompartmentId:          common.String(parentOCID),
			CompartmentIdInSubtree: common.Bool(includeDescendants),
			AccessLevel:            identity.ListCompartmentsAccessLevelAccessible,
			Limit:                  common.Int(1000),
		}
		if page != "" {
			request.Page = common.String(page)
		}
		response, err := r.identity.ListCompartments(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("list sibling compartments below %s: %w", parentOCID, err)
		}
		for _, compartment := range response.Items {
			if strings.EqualFold(string(compartment.LifecycleState), "ACTIVE") {
				result = append(result, stringValue(compartment.Id))
			}
		}
		page = stringValue(response.OpcNextPage)
		if page == "" {
			break
		}
	}
	result = uniqueStrings(result)
	sort.Strings(result)
	return result, nil
}

func (r *Runtime) SearchRegion(
	ctx context.Context,
	region string,
	resourceTypes []string,
	pageSize int,
) ([]model.SearchHit, error) {
	client, err := r.searchClient(region)
	if err != nil {
		return nil, err
	}
	query := fmt.Sprintf("query %s resources", strings.Join(resourceTypes, ", "))
	page := ""
	var hits []model.SearchHit
	for {
		request := resourcesearch.SearchResourcesRequest{
			SearchDetails: resourcesearch.StructuredSearchDetails{Query: common.String(query)},
			TenantId:      common.String(r.tenancy),
			Limit:         common.Int(pageSize),
		}
		if page != "" {
			request.Page = common.String(page)
		}
		response, err := client.SearchResources(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("search %s in %s: %w", strings.Join(resourceTypes, ","), region, err)
		}
		for _, item := range response.Items {
			hits = append(hits, model.SearchHit{
				OCID:            stringValue(item.Identifier),
				Region:          region,
				ResourceType:    strings.ToLower(stringValue(item.ResourceType)),
				DisplayName:     stringValue(item.DisplayName),
				CompartmentOCID: stringValue(item.CompartmentId),
				LifecycleState:  stringValue(item.LifecycleState),
			})
		}
		page = stringValue(response.OpcNextPage)
		if page == "" {
			break
		}
	}
	return hits, nil
}

func uniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func boolValue(value *bool) bool {
	return value != nil && *value
}
