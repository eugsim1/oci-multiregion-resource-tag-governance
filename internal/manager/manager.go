package manager

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/tagops"
)

var ErrConflict = errors.New("optimistic concurrency conflict")

type DiscoveryAPI interface {
	SearchRegion(ctx context.Context, region string, resourceTypes []string, pageSize int) ([]model.SearchHit, error)
}

type Adapter interface {
	Kind() string
	SearchTypes() []string
	Get(ctx context.Context, hit model.SearchHit) (model.ResourceState, error)
	Update(
		ctx context.Context,
		state model.ResourceState,
		defined model.DefinedTags,
		freeform map[string]string,
	) error
}

type ApplyOptions struct {
	Operation       string
	DryRun          bool
	Parallelism     int
	ConflictRetries int
	Manifest        model.TagManifest
	RollbackTargets map[string]model.ResourceState
}

func Discover(
	ctx context.Context,
	api DiscoveryAPI,
	adapter Adapter,
	regions []string,
	compartmentScope []string,
	pageSize int,
	parallelism int,
) ([]model.SearchHit, error) {
	if len(regions) == 0 {
		return nil, fmt.Errorf("at least one region is required")
	}
	scope := map[string]struct{}{}
	for _, ocid := range compartmentScope {
		scope[ocid] = struct{}{}
	}
	if parallelism < 1 {
		parallelism = 1
	}
	if parallelism > len(regions) {
		parallelism = len(regions)
	}
	type result struct {
		region string
		hits   []model.SearchHit
		err    error
	}
	jobs := make(chan string)
	results := make(chan result, len(regions))
	var workers sync.WaitGroup
	for i := 0; i < parallelism; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for region := range jobs {
				hits, err := api.SearchRegion(ctx, region, adapter.SearchTypes(), pageSize)
				results <- result{region: region, hits: hits, err: err}
			}
		}()
	}
	for _, region := range regions {
		jobs <- region
	}
	close(jobs)
	workers.Wait()
	close(results)

	seen := map[string]struct{}{}
	var hits []model.SearchHit
	for result := range results {
		if result.err != nil {
			return nil, fmt.Errorf("region %s: %w", result.region, result.err)
		}
		for _, hit := range result.hits {
			if hit.OCID == "" {
				continue
			}
			if _, included := scope[hit.CompartmentOCID]; !included {
				continue
			}
			key := stateKey(hit.Region, hit.ResourceType, hit.OCID)
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			hits = append(hits, hit)
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Region != hits[j].Region {
			return hits[i].Region < hits[j].Region
		}
		if hits[i].ResourceType != hits[j].ResourceType {
			return hits[i].ResourceType < hits[j].ResourceType
		}
		return hits[i].OCID < hits[j].OCID
	})
	return hits, nil
}

func HitsFromRollback(
	document model.RollbackDocument,
	adapter Adapter,
	regions []string,
	compartmentScope []string,
) ([]model.SearchHit, map[string]model.ResourceState, error) {
	allowedTypes := map[string]struct{}{}
	for _, resourceType := range adapter.SearchTypes() {
		allowedTypes[strings.ToLower(resourceType)] = struct{}{}
	}
	allowedRegions := stringSet(regions)
	allowedCompartments := stringSet(compartmentScope)
	targets := map[string]model.ResourceState{}
	var hits []model.SearchHit
	for _, state := range document.Resources {
		resourceType := strings.ToLower(state.ResourceType)
		if _, allowed := allowedTypes[resourceType]; !allowed {
			continue
		}
		if _, allowed := allowedRegions[state.Region]; !allowed {
			continue
		}
		if _, allowed := allowedCompartments[state.CompartmentOCID]; !allowed {
			return nil, nil, fmt.Errorf("rollback resource %s is outside the current compartment scope", state.OCID)
		}
		key := stateKey(state.Region, resourceType, state.OCID)
		state.ResourceType = resourceType
		targets[key] = state
		hits = append(hits, model.SearchHit{
			OCID:            state.OCID,
			Region:          state.Region,
			ResourceType:    resourceType,
			DisplayName:     state.DisplayName,
			CompartmentOCID: state.CompartmentOCID,
			LifecycleState:  state.LifecycleState,
		})
	}
	if len(hits) == 0 {
		return nil, nil, fmt.Errorf("rollback file contains no resources matching %s and the selected scope", adapter.Kind())
	}
	return hits, targets, nil
}

func LoadStates(
	ctx context.Context,
	adapter Adapter,
	hits []model.SearchHit,
	operation string,
	dryRun bool,
	parallelism int,
) ([]model.ResourceState, []model.Change) {
	if parallelism < 1 {
		parallelism = 1
	}
	if parallelism > len(hits) {
		parallelism = len(hits)
	}
	states := make([]model.ResourceState, len(hits))
	changes := make([]model.Change, len(hits))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for i := 0; i < parallelism; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				hit := hits[index]
				state, err := adapter.Get(ctx, hit)
				if err != nil {
					changes[index] = model.Change{
						TimestampUTC:    time.Now().UTC(),
						Operation:       operation,
						DryRun:          dryRun,
						ResourceType:    hit.ResourceType,
						OCID:            hit.OCID,
						DisplayName:     hit.DisplayName,
						Region:          hit.Region,
						CompartmentOCID: hit.CompartmentOCID,
						Status:          "failed-preflight",
						Error:           err.Error(),
					}
					continue
				}
				if isTerminal(state.LifecycleState) {
					changes[index] = model.Change{
						TimestampUTC:    time.Now().UTC(),
						Operation:       operation,
						DryRun:          dryRun,
						ResourceType:    state.ResourceType,
						OCID:            state.OCID,
						DisplayName:     state.DisplayName,
						Region:          state.Region,
						CompartmentOCID: state.CompartmentOCID,
						Status:          "failed-preflight",
						Error:           fmt.Sprintf("resource lifecycle state %q is terminal", state.LifecycleState),
						BeforeDefined:   tagops.CloneDefined(state.DefinedTags),
						BeforeFreeform:  tagops.CloneFreeform(state.FreeformTags),
					}
					continue
				}
				states[index] = state
			}
		}()
	}
	for index := range hits {
		jobs <- index
	}
	close(jobs)
	workers.Wait()

	valid := make([]model.ResourceState, 0, len(states))
	failures := make([]model.Change, 0)
	for index, state := range states {
		if changes[index].Status != "" {
			failures = append(failures, changes[index])
			continue
		}
		valid = append(valid, state)
	}
	sortStates(valid)
	return valid, failures
}

func Apply(
	ctx context.Context,
	adapter Adapter,
	states []model.ResourceState,
	options ApplyOptions,
) ([]model.Change, error) {
	if options.Parallelism < 1 {
		options.Parallelism = 1
	}
	if options.Parallelism > len(states) {
		options.Parallelism = len(states)
	}
	if options.ConflictRetries < 1 {
		options.ConflictRetries = 1
	}
	changes := make([]model.Change, len(states))
	jobs := make(chan int)
	var workers sync.WaitGroup
	var failures atomic.Int64
	for i := 0; i < options.Parallelism; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				change := applyOne(ctx, adapter, states[index], options)
				if change.Status == "failed" {
					failures.Add(1)
				}
				changes[index] = change
			}
		}()
	}
	for index := range states {
		jobs <- index
	}
	close(jobs)
	workers.Wait()
	if failures.Load() > 0 {
		return changes, fmt.Errorf("%d resource update(s) failed", failures.Load())
	}
	return changes, nil
}

func applyOne(
	ctx context.Context,
	adapter Adapter,
	initial model.ResourceState,
	options ApplyOptions,
) model.Change {
	change := model.Change{
		TimestampUTC:    time.Now().UTC(),
		Operation:       options.Operation,
		DryRun:          options.DryRun,
		ResourceType:    initial.ResourceType,
		OCID:            initial.OCID,
		DisplayName:     initial.DisplayName,
		Region:          initial.Region,
		CompartmentOCID: initial.CompartmentOCID,
		BeforeDefined:   tagops.CloneDefined(initial.DefinedTags),
		BeforeFreeform:  tagops.CloneFreeform(initial.FreeformTags),
	}
	current := initial
	for attempt := 0; attempt < options.ConflictRetries; attempt++ {
		afterDefined, afterFreeform, err := targetTags(current, options)
		if err != nil {
			change.Status = "failed"
			change.Error = err.Error()
			return change
		}
		change.AfterDefined = afterDefined
		change.AfterFreeform = afterFreeform
		if tagops.Equal(current.DefinedTags, current.FreeformTags, afterDefined, afterFreeform) {
			change.Status = "unchanged"
			return change
		}
		if options.DryRun {
			change.Status = "planned"
			return change
		}
		if err := adapter.Update(ctx, current, afterDefined, afterFreeform); err != nil {
			if errors.Is(err, ErrConflict) && attempt+1 < options.ConflictRetries {
				refreshed, getErr := adapter.Get(ctx, model.SearchHit{
					OCID:            current.OCID,
					Region:          current.Region,
					ResourceType:    current.ResourceType,
					DisplayName:     current.DisplayName,
					CompartmentOCID: current.CompartmentOCID,
				})
				if getErr != nil {
					change.Status = "failed"
					change.Error = fmt.Sprintf("refresh after conflict: %v", getErr)
					return change
				}
				current = refreshed
				continue
			}
			change.Status = "failed"
			change.Error = err.Error()
			return change
		}
		change.Status = "updated"
		return change
	}
	change.Status = "failed"
	change.Error = "optimistic concurrency retries exhausted"
	return change
}

func targetTags(
	current model.ResourceState,
	options ApplyOptions,
) (model.DefinedTags, map[string]string, error) {
	switch options.Operation {
	case "update":
		defined, freeform, _ := tagops.Update(current.DefinedTags, current.FreeformTags, options.Manifest.Set)
		return defined, freeform, nil
	case "delete":
		defined, freeform, _ := tagops.Delete(current.DefinedTags, current.FreeformTags, options.Manifest.Delete)
		return defined, freeform, nil
	case "rollback":
		target, found := options.RollbackTargets[stateKey(current.Region, current.ResourceType, current.OCID)]
		if !found {
			return nil, nil, fmt.Errorf("no rollback target found for %s", current.OCID)
		}
		return tagops.CloneDefined(target.DefinedTags), tagops.CloneFreeform(target.FreeformTags), nil
	default:
		return nil, nil, fmt.Errorf("unsupported operation %q", options.Operation)
	}
}

func stateKey(region, resourceType, ocid string) string {
	return strings.ToLower(region) + "|" + strings.ToLower(resourceType) + "|" + ocid
}

func stringSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func isTerminal(state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "TERMINATED", "TERMINATING", "DELETED", "DELETING":
		return true
	default:
		return false
	}
}

func sortStates(states []model.ResourceState) {
	sort.Slice(states, func(i, j int) bool {
		if states[i].Region != states[j].Region {
			return states[i].Region < states[j].Region
		}
		if states[i].ResourceType != states[j].ResourceType {
			return states[i].ResourceType < states[j].ResourceType
		}
		return states[i].OCID < states[j].OCID
	})
}
