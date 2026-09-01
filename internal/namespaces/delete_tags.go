package namespaces

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ApplyTagDeletions removes explicitly selected tag key definitions while
// retaining their namespace and every unlisted tag definition. OCI performs
// the removal asynchronously across the tenancy.
func ApplyTagDeletions(
	ctx context.Context,
	api API,
	config DeleteTagsConfig,
	options ApplyOptions,
) ([]Change, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	spec := config.Namespaces[0]
	change := Change{
		TimestampUTC: time.Now().UTC(),
		Operation:    "delete-tags",
		DryRun:       options.DryRun,
		Resource:     spec.Name,
		TargetTags:   append([]string(nil), spec.Tags...),
	}
	sort.Strings(change.TargetTags)

	existing, err := api.List(ctx, []string{spec.Name})
	if err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		change.Status = "unchanged"
		return []Change{change}, nil
	}
	if len(existing) != 1 {
		change = fail(change, fmt.Errorf("expected one tag namespace named %s, found %d", spec.Name, len(existing)))
		return []Change{change}, fmt.Errorf("tag definition deletion failed")
	}

	before := cloneAndSortNamespace(existing[0])
	change.Before = &before
	if strings.EqualFold(before.LifecycleState, "DELETING") || strings.EqualFold(before.LifecycleState, "DELETED") {
		change = fail(change, fmt.Errorf("tag namespace %s is in lifecycle state %s", before.Name, before.LifecycleState))
		return []Change{change}, fmt.Errorf("tag definition deletion failed")
	}

	current := tagMap(before.Tags)
	selected := make([]ExistingTag, 0, len(spec.Tags))
	missing := make([]string, 0)
	for _, requested := range spec.Tags {
		tag, found := current[strings.ToLower(requested)]
		if !found || strings.EqualFold(tag.LifecycleState, "DELETED") {
			missing = append(missing, requested)
			continue
		}
		selected = append(selected, tag)
	}
	if len(missing) == len(spec.Tags) {
		change.After = change.Before
		change.Status = "unchanged"
		return []Change{change}, nil
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		change = fail(change, fmt.Errorf("some requested tag definitions do not exist while others still exist: %s", strings.Join(missing, ", ")))
		return []Change{change}, fmt.Errorf("tag definition deletion failed")
	}

	// OCI permits a bulk delete for the selected definitions, but another tag
	// delete cannot start while any definition is already DELETING.
	for _, tag := range before.Tags {
		if strings.EqualFold(tag.LifecycleState, "DELETING") {
			change = fail(change, fmt.Errorf("tag definition %s.%s is already DELETING; wait for its work request to finish", before.Name, tag.Name))
			return []Change{change}, fmt.Errorf("tag definition deletion failed")
		}
	}

	after := cloneAndSortNamespace(before)
	targets := map[string]struct{}{}
	for _, tag := range selected {
		targets[strings.ToLower(tag.Name)] = struct{}{}
	}
	for index := range after.Tags {
		if _, found := targets[strings.ToLower(after.Tags[index].Name)]; found {
			after.Tags[index].IsRetired = true
			after.Tags[index].LifecycleState = "DELETING"
		}
	}
	change.After = &after
	if options.DryRun {
		change.Status = "planned-delete-tags"
		return []Change{change}, nil
	}
	if !options.AllowTagDelete {
		change = fail(change, fmt.Errorf("tag definition deletion requires --allow-tag-delete"))
		return []Change{change}, fmt.Errorf("tag definition deletion failed")
	}

	workRequest, err := api.DeleteTags(ctx, before.ID, selected)
	if err != nil {
		change = fail(change, err)
		return []Change{change}, fmt.Errorf("tag definition deletion failed")
	}
	change.Status = "tag-deletion-requested"
	change.WorkRequest = workRequest
	return []Change{change}, nil
}
