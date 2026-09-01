package namespaces

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type ApplyOptions struct {
	Operation          string
	DryRun             bool
	TenancyOCID        string
	AllowTagDelete     bool
	AllowCascadeDelete bool
}

func Apply(ctx context.Context, api API, config Config, options ApplyOptions) ([]Change, error) {
	names := make([]string, 0, len(config.Namespaces))
	for _, namespace := range config.Namespaces {
		names = append(names, namespace.Name)
	}
	existing, err := api.List(ctx, names)
	if err != nil {
		return nil, err
	}
	byName := map[string]ExistingNamespace{}
	for _, namespace := range existing {
		byName[strings.ToLower(namespace.Name)] = namespace
	}
	changes := make([]Change, 0, len(config.Namespaces))
	var failed int
	for _, spec := range config.Namespaces {
		before, found := byName[strings.ToLower(spec.Name)]
		change := Change{
			TimestampUTC: time.Now().UTC(),
			Operation:    options.Operation,
			DryRun:       options.DryRun,
			Resource:     spec.Name,
		}
		if found {
			copy := cloneAndSortNamespace(before)
			change.Before = &copy
		}

		switch options.Operation {
		case "create", "update":
			change = reconcileOne(ctx, api, spec, before, found, options, change)
		case "delete":
			change = deleteOne(ctx, api, spec, before, found, options, change)
		default:
			change.Status = "failed"
			change.Error = fmt.Sprintf("unsupported operation %q", options.Operation)
		}
		if change.Status == "failed" {
			failed++
		}
		changes = append(changes, change)
	}
	if failed > 0 {
		return changes, fmt.Errorf("%d tag namespace operation(s) failed", failed)
	}
	return changes, nil
}

func reconcileOne(
	ctx context.Context,
	api API,
	spec NamespaceSpec,
	before ExistingNamespace,
	found bool,
	options ApplyOptions,
	change Change,
) Change {
	compartment := spec.CompartmentOCID
	if compartment == "" {
		compartment = options.TenancyOCID
	}
	after := desiredNamespace(spec, compartment, before.ID)
	if found {
		after = reconciledNamespace(before, spec, options.Operation == "update")
	}
	change.After = &after
	if !found {
		if options.DryRun {
			change.Status = "planned-create"
			return change
		}
		created, err := api.CreateNamespace(ctx, compartment, spec)
		if err != nil {
			return fail(change, err)
		}
		for _, tag := range spec.Tags {
			if err := api.CreateTag(ctx, created.ID, tag); err != nil {
				return fail(change, err)
			}
		}
		after.ID = created.ID
		change.After = &after
		change.Status = "created"
		return change
	}

	needsNamespaceUpdate := before.Description != spec.Description || before.IsRetired
	missing, different := compareTags(before.Tags, spec.Tags)
	needsTagCreation := len(missing) > 0
	needsTagUpdate := options.Operation == "update" && len(different) > 0
	if options.Operation == "create" {
		needsNamespaceUpdate = false
		needsTagUpdate = false
		if !needsTagCreation {
			change.After = change.Before
			change.Status = "unchanged"
			return change
		}
	}
	if !needsNamespaceUpdate && !needsTagCreation && !needsTagUpdate {
		change.Status = "unchanged"
		return change
	}
	if options.DryRun {
		change.Status = "planned-update"
		return change
	}
	if needsNamespaceUpdate {
		if err := api.UpdateNamespace(ctx, before, spec); err != nil {
			return fail(change, err)
		}
	}
	for _, tag := range missing {
		if err := api.CreateTag(ctx, before.ID, tag); err != nil {
			return fail(change, err)
		}
	}
	if needsTagUpdate {
		current := tagMap(before.Tags)
		for _, tag := range different {
			if err := api.UpdateTag(ctx, before.ID, current[strings.ToLower(tag.Name)], tag); err != nil {
				return fail(change, err)
			}
		}
	}
	change.Status = "updated"
	return change
}

func deleteOne(
	ctx context.Context,
	api API,
	spec NamespaceSpec,
	before ExistingNamespace,
	found bool,
	options ApplyOptions,
	change Change,
) Change {
	if !found || strings.EqualFold(before.LifecycleState, "DELETED") {
		change.Status = "unchanged"
		return change
	}
	after := cloneAndSortNamespace(before)
	after.IsRetired = true
	after.LifecycleState = "DELETING"
	change.After = &after
	if options.DryRun {
		change.Status = "planned-cascade-delete"
		return change
	}
	if !options.AllowCascadeDelete {
		return fail(change, fmt.Errorf("cascade deletion requires --allow-cascade-delete"))
	}
	workRequest, err := api.CascadeDelete(ctx, before.ID)
	if err != nil {
		return fail(change, err)
	}
	change.Status = "deletion-requested"
	change.WorkRequest = workRequest
	return change
}

func desiredNamespace(spec NamespaceSpec, compartment, id string) ExistingNamespace {
	result := ExistingNamespace{
		ID:              id,
		CompartmentOCID: compartment,
		Name:            spec.Name,
		Description:     spec.Description,
		LifecycleState:  "ACTIVE",
	}
	for _, tag := range spec.Tags {
		result.Tags = append(result.Tags, ExistingTag{
			Name:           tag.Name,
			Description:    tag.Description,
			EnumValues:     append([]string(nil), tag.EnumValues...),
			IsCostTracking: tag.IsCostTracking,
		})
	}
	return cloneAndSortNamespace(result)
}

func reconciledNamespace(before ExistingNamespace, spec NamespaceSpec, updateExisting bool) ExistingNamespace {
	result := cloneAndSortNamespace(before)
	if updateExisting {
		result.Description = spec.Description
		result.IsRetired = false
		result.LifecycleState = "ACTIVE"
	}
	positions := map[string]int{}
	for index, tag := range result.Tags {
		positions[strings.ToLower(tag.Name)] = index
	}
	for _, tag := range spec.Tags {
		desired := ExistingTag{
			Name:           tag.Name,
			Description:    tag.Description,
			EnumValues:     append([]string(nil), tag.EnumValues...),
			IsCostTracking: tag.IsCostTracking,
		}
		if index, found := positions[strings.ToLower(tag.Name)]; found {
			if updateExisting {
				result.Tags[index] = desired
			}
			continue
		}
		result.Tags = append(result.Tags, desired)
	}
	return cloneAndSortNamespace(result)
}

func compareTags(current []ExistingTag, desired []TagSpec) (missing, different []TagSpec) {
	currentMap := tagMap(current)
	for _, spec := range desired {
		tag, found := currentMap[strings.ToLower(spec.Name)]
		if !found {
			missing = append(missing, spec)
			continue
		}
		if tag.Description != spec.Description || tag.IsRetired || tag.IsCostTracking != spec.IsCostTracking ||
			!equalStringSets(tag.EnumValues, spec.EnumValues) {
			different = append(different, spec)
		}
	}
	return missing, different
}

func tagMap(tags []ExistingTag) map[string]ExistingTag {
	result := map[string]ExistingTag{}
	for _, tag := range tags {
		result[strings.ToLower(tag.Name)] = tag
	}
	return result
}

func equalStringSets(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	a := append([]string(nil), left...)
	b := append([]string(nil), right...)
	sort.Strings(a)
	sort.Strings(b)
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func fail(change Change, err error) Change {
	change.Status = "failed"
	change.Error = err.Error()
	return change
}
