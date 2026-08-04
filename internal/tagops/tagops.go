package tagops

import (
	"reflect"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/config"
	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

func Update(
	defined model.DefinedTags,
	freeform map[string]string,
	set model.TagSet,
) (model.DefinedTags, map[string]string, bool) {
	afterDefined := CloneDefined(defined)
	afterFreeform := CloneFreeform(freeform)
	for namespace, values := range set.Defined {
		if afterDefined[namespace] == nil {
			afterDefined[namespace] = map[string]interface{}{}
		}
		for key, value := range values {
			afterDefined[namespace][key] = value
		}
	}
	for key, value := range set.Freeform {
		afterFreeform[key] = value
	}
	return afterDefined, afterFreeform, changed(defined, freeform, afterDefined, afterFreeform)
}

func Delete(
	defined model.DefinedTags,
	freeform map[string]string,
	remove model.TagDelete,
) (model.DefinedTags, map[string]string, bool) {
	afterDefined := CloneDefined(defined)
	afterFreeform := CloneFreeform(freeform)
	for _, ref := range remove.Defined {
		namespace, key, err := config.SplitDefinedTagRef(ref)
		if err != nil {
			continue
		}
		if values := afterDefined[namespace]; values != nil {
			delete(values, key)
			if len(values) == 0 {
				delete(afterDefined, namespace)
			}
		}
	}
	for _, key := range remove.Freeform {
		delete(afterFreeform, key)
	}
	return afterDefined, afterFreeform, changed(defined, freeform, afterDefined, afterFreeform)
}

func CloneDefined(source model.DefinedTags) model.DefinedTags {
	result := model.DefinedTags{}
	for namespace, values := range source {
		copied := map[string]interface{}{}
		for key, value := range values {
			copied[key] = value
		}
		result[namespace] = copied
	}
	return result
}

func CloneFreeform(source map[string]string) map[string]string {
	result := map[string]string{}
	for key, value := range source {
		result[key] = value
	}
	return result
}

func Equal(
	definedA model.DefinedTags,
	freeformA map[string]string,
	definedB model.DefinedTags,
	freeformB map[string]string,
) bool {
	return !changed(definedA, freeformA, definedB, freeformB)
}

func changed(
	definedA model.DefinedTags,
	freeformA map[string]string,
	definedB model.DefinedTags,
	freeformB map[string]string,
) bool {
	return !reflect.DeepEqual(normalizeDefined(definedA), normalizeDefined(definedB)) ||
		!reflect.DeepEqual(normalizeFreeform(freeformA), normalizeFreeform(freeformB))
}

func normalizeDefined(value model.DefinedTags) model.DefinedTags {
	if len(value) == 0 {
		return model.DefinedTags{}
	}
	return value
}

func normalizeFreeform(value map[string]string) map[string]string {
	if len(value) == 0 {
		return map[string]string{}
	}
	return value
}
