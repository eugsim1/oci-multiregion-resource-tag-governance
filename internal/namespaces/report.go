package namespaces

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ReportPaths struct {
	Directory string
	CSV       string
	JSON      string
}

type ReportDocument struct {
	Version     int       `json:"version"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
	TenancyOCID string    `json:"tenancy_ocid"`
	Operation   string    `json:"operation"`
	DryRun      bool      `json:"dry_run"`
	Changes     []Change  `json:"changes"`
}

func WriteReports(root string, started time.Time, document ReportDocument) (ReportPaths, error) {
	directory := filepath.Join(root, "namespace-"+started.UTC().Format("20060102T150405.000000000Z"))
	paths := ReportPaths{
		Directory: directory,
		CSV:       filepath.Join(directory, "changes.csv"),
		JSON:      filepath.Join(directory, "details.json"),
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return paths, fmt.Errorf("create namespace report directory: %w", err)
	}
	if err := writeNamespaceCSV(paths.CSV, document.Changes); err != nil {
		return paths, err
	}
	file, err := os.OpenFile(paths.JSON, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return paths, fmt.Errorf("create namespace JSON report: %w", err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		file.Close()
		return paths, fmt.Errorf("write namespace JSON report: %w", err)
	}
	if err := file.Close(); err != nil {
		return paths, fmt.Errorf("close namespace JSON report: %w", err)
	}
	return paths, nil
}

func writeNamespaceCSV(path string, changes []Change) error {
	ordered := append([]Change(nil), changes...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Resource < ordered[j].Resource })
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create namespace CSV report: %w", err)
	}
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{
		"timestamp_utc", "operation", "dry_run", "namespace", "status",
		"target_tags", "work_request_ocid", "error", "before_json", "after_json",
	}); err != nil {
		file.Close()
		return err
	}
	for _, change := range ordered {
		if err := writer.Write([]string{
			change.TimestampUTC.Format(time.RFC3339Nano), change.Operation,
			strconv.FormatBool(change.DryRun), change.Resource, change.Status,
			strings.Join(change.TargetTags, ";"), change.WorkRequest, change.Error,
			asJSON(change.Before), asJSON(change.After),
		}); err != nil {
			file.Close()
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func asJSON(value interface{}) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf(`{"marshal_error":%q}`, err.Error())
	}
	return string(data)
}
