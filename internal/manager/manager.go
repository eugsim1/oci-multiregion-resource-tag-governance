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

type Adapter interface {
	Kind() string
	ResourceTypes() []string
	Get(ctx context.Context, target model.ResourceTarget) (model.ResourceState, error)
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

func TargetsFromRollback(
	document model.RollbackDocument,
	adapter Adapter,
) ([]model.ResourceTarget, map[string]model.ResourceState, error) {
	allowedTypes := map[string]struct{}{}
	for _, resourceType := range adapter.ResourceTypes() {
		allowedTypes[strings.ToLower(resourceType)] = struct{}{}
	}
	targets := map[string]model.ResourceState{}
	seenOCIDs := map[string]struct{}{}
	var resourceTargets []model.ResourceTarget
	for _, state := range document.Resources {
		resourceType := strings.ToLower(state.ResourceType)
		if _, allowed := allowedTypes[resourceType]; !allowed {
			return nil, nil, fmt.Errorf("rollback resource %s has unsupported type %q for %s", state.OCID, state.ResourceType, adapter.Kind())
		}
		if strings.TrimSpace(state.OCID) == "" || strings.TrimSpace(state.Region) == "" {
			return nil, nil, fmt.Errorf("rollback contains a resource with an empty OCID or region")
		}
		if _, duplicate := seenOCIDs[state.OCID]; duplicate {
			return nil, nil, fmt.Errorf("rollback contains duplicate resource %s", state.OCID)
		}
		seenOCIDs[state.OCID] = struct{}{}
		key := stateKey(state.Region, resourceType, state.OCID)
		state.ResourceType = resourceType
		targets[key] = state
		resourceTargets = append(resourceTargets, model.ResourceTarget{
			OCID:            state.OCID,
			Region:          state.Region,
			ResourceType:    resourceType,
			DisplayName:     state.DisplayName,
			CompartmentOCID: state.CompartmentOCID,
			LifecycleState:  state.LifecycleState,
		})
	}
	if len(resourceTargets) == 0 {
		return nil, nil, fmt.Errorf("rollback file contains no resources for %s", adapter.Kind())
	}
	sort.Slice(resourceTargets, func(i, j int) bool {
		if resourceTargets[i].Region != resourceTargets[j].Region {
			return resourceTargets[i].Region < resourceTargets[j].Region
		}
		if resourceTargets[i].ResourceType != resourceTargets[j].ResourceType {
			return resourceTargets[i].ResourceType < resourceTargets[j].ResourceType
		}
		return resourceTargets[i].OCID < resourceTargets[j].OCID
	})
	return resourceTargets, targets, nil
}

func LoadStates(
	ctx context.Context,
	adapter Adapter,
	targets []model.ResourceTarget,
	operation string,
	dryRun bool,
	parallelism int,
) ([]model.ResourceState, []model.Change) {
	if parallelism < 1 {
		parallelism = 1
	}
	if parallelism > len(targets) {
		parallelism = len(targets)
	}
	states := make([]model.ResourceState, len(targets))
	changes := make([]model.Change, len(targets))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for i := 0; i < parallelism; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				target := targets[index]
				state, err := adapter.Get(ctx, target)
				if err != nil {
					changes[index] = model.Change{
						TimestampUTC:    time.Now().UTC(),
						Operation:       operation,
						DryRun:          dryRun,
						ResourceType:    target.ResourceType,
						OCID:            target.OCID,
						DisplayName:     target.DisplayName,
						Region:          target.Region,
						CompartmentOCID: target.CompartmentOCID,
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
	for index := range targets {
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
				refreshed, getErr := adapter.Get(ctx, model.ResourceTarget{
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
