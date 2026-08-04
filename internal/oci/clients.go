package oci

import (
	"fmt"

	"github.com/oracle/oci-go-sdk/v65/containerengine"
	"github.com/oracle/oci-go-sdk/v65/core"
	"github.com/oracle/oci-go-sdk/v65/database"
	"github.com/oracle/oci-go-sdk/v65/resourcesearch"
)

func (r *Runtime) ComputeClient(region string) (*core.ComputeClient, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.compute[region]; client != nil {
		return client, nil
	}
	client, err := core.NewComputeClientWithConfigurationProvider(r.provider)
	if err != nil {
		return nil, fmt.Errorf("create Compute client for %s: %w", region, err)
	}
	client.SetRegion(region)
	r.compute[region] = &client
	return &client, nil
}

func (r *Runtime) NetworkClient(region string) (*core.VirtualNetworkClient, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.network[region]; client != nil {
		return client, nil
	}
	client, err := core.NewVirtualNetworkClientWithConfigurationProvider(r.provider)
	if err != nil {
		return nil, fmt.Errorf("create Virtual Network client for %s: %w", region, err)
	}
	client.SetRegion(region)
	r.network[region] = &client
	return &client, nil
}

func (r *Runtime) DatabaseClient(region string) (*database.DatabaseClient, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.database[region]; client != nil {
		return client, nil
	}
	client, err := database.NewDatabaseClientWithConfigurationProvider(r.provider)
	if err != nil {
		return nil, fmt.Errorf("create Database client for %s: %w", region, err)
	}
	client.SetRegion(region)
	r.database[region] = &client
	return &client, nil
}

func (r *Runtime) OKEClient(region string) (*containerengine.ContainerEngineClient, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.oke[region]; client != nil {
		return client, nil
	}
	client, err := containerengine.NewContainerEngineClientWithConfigurationProvider(r.provider)
	if err != nil {
		return nil, fmt.Errorf("create OKE client for %s: %w", region, err)
	}
	client.SetRegion(region)
	r.oke[region] = &client
	return &client, nil
}

func (r *Runtime) searchClient(region string) (*resourcesearch.ResourceSearchClient, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.search[region]; client != nil {
		return client, nil
	}
	client, err := resourcesearch.NewResourceSearchClientWithConfigurationProvider(r.provider)
	if err != nil {
		return nil, fmt.Errorf("create Resource Search client for %s: %w", region, err)
	}
	client.SetRegion(region)
	r.search[region] = &client
	return &client, nil
}
