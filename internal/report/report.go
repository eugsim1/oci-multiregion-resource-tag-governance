package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

type Paths struct {
	Directory string
	CSV       string
	Rollback  string
	Summary   string
}

func Prepare(root, kind string, now time.Time) (Paths, error) {
	directory := filepath.Join(root, fmt.Sprintf("%s-%s", kind, now.UTC().Format("20060102T150405.000000000Z")))
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return Paths{}, fmt.Errorf("create report directory %s: %w", directory, err)
	}
	return Paths{
		Directory: directory,
		CSV:       filepath.Join(directory, "changes.csv"),
		Rollback:  filepath.Join(directory, "rollback.json"),
		Summary:   filepath.Join(directory, "summary.json"),
	}, nil
}

func WriteRollback(path string, document model.RollbackDocument) error {
	return writeJSON(path, document)
}

func LoadRollback(path string) (model.RollbackDocument, error) {
	var document model.RollbackDocument
	file, err := os.Open(path)
	if err != nil {
		return document, fmt.Errorf("open rollback file %s: %w", path, err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return document, fmt.Errorf("decode rollback file %s: %w", path, err)
	}
	if document.Version != 1 {
		return document, fmt.Errorf("rollback file version must be 1")
	}
	return document, nil
}

func WriteChanges(path string, changes []model.Change) error {
	ordered := append([]model.Change(nil), changes...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Region != ordered[j].Region {
			return ordered[i].Region < ordered[j].Region
		}
		if ordered[i].ResourceType != ordered[j].ResourceType {
			return ordered[i].ResourceType < ordered[j].ResourceType
		}
		return ordered[i].OCID < ordered[j].OCID
	})

	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create CSV report %s: %w", path, err)
	}
	writer := csv.NewWriter(file)
	header := []string{
		"timestamp_utc", "operation", "dry_run", "resource_type", "ocid",
		"display_name", "region", "compartment_ocid", "status", "error",
		"before_defined_tags_json", "before_freeform_tags_json",
		"after_defined_tags_json", "after_freeform_tags_json",
	}
	if err := writer.Write(header); err != nil {
		file.Close()
		return fmt.Errorf("write CSV header: %w", err)
	}
	for _, change := range ordered {
		record := []string{
			change.TimestampUTC.UTC().Format(time.RFC3339Nano),
			change.Operation,
			strconv.FormatBool(change.DryRun),
			change.ResourceType,
			change.OCID,
			change.DisplayName,
			change.Region,
			change.CompartmentOCID,
			change.Status,
			change.Error,
			jsonText(change.BeforeDefined),
			jsonText(change.BeforeFreeform),
			jsonText(change.AfterDefined),
			jsonText(change.AfterFreeform),
		}
		if err := writer.Write(record); err != nil {
			file.Close()
			return fmt.Errorf("write CSV row for %s: %w", change.OCID, err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		file.Close()
		return fmt.Errorf("flush CSV report: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close CSV report: %w", err)
	}
	return nil
}

func WriteSummary(path string, summary model.RunSummary) error {
	return writeJSON(path, summary)
}

func Counts(changes []model.Change) map[string]int {
	result := map[string]int{}
	for _, change := range changes {
		result[change.Status]++
	}
	return result
}

func writeJSON(path string, value interface{}) error {
	temporary := path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", temporary, err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		file.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", temporary, err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("publish %s: %w", path, err)
	}
	return nil
}

func jsonText(value interface{}) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf(`{"marshal_error":%q}`, err.Error())
	}
	return string(data)
}
