package config

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/eugsim1/oci-multiregion-resource-tag-governance/internal/model"
)

// LoadTargets reads an exact target allow-list. Supported line forms are:
//
//	OCID
//	region,OCID
//	region,resource_type,OCID
//
// A plain OCID must contain a regional segment. Empty lines and comments are
// ignored. Every target is validated against the resource types supported by
// the selected executable.
func LoadTargets(path string, allowedResourceTypes []string) ([]model.ResourceTarget, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open target file %s: %w", path, err)
	}
	defer file.Close()

	allowed := map[string]struct{}{}
	for _, resourceType := range allowedResourceTypes {
		canonical, err := canonicalResourceType(resourceType)
		if err != nil {
			return nil, err
		}
		allowed[canonical] = struct{}{}
	}

	seenOCIDs := map[string]int{}
	var targets []model.ResourceTarget
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		target, err := parseTargetLine(line)
		if err != nil {
			return nil, fmt.Errorf("target file %s line %d: %w", path, lineNumber, err)
		}
		if _, supported := allowed[target.ResourceType]; !supported {
			return nil, fmt.Errorf("target file %s line %d: resource type %q is not supported by this executable", path, lineNumber, target.ResourceType)
		}
		if previousLine, duplicate := seenOCIDs[target.OCID]; duplicate {
			return nil, fmt.Errorf("target file %s line %d: duplicate OCID also present on line %d", path, lineNumber, previousLine)
		}
		seenOCIDs[target.OCID] = lineNumber
		targets = append(targets, target)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read target file %s: %w", path, err)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("target file %s contains no targets", path)
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Region != targets[j].Region {
			return targets[i].Region < targets[j].Region
		}
		if targets[i].ResourceType != targets[j].ResourceType {
			return targets[i].ResourceType < targets[j].ResourceType
		}
		return targets[i].OCID < targets[j].OCID
	})
	return targets, nil
}

func parseTargetLine(line string) (model.ResourceTarget, error) {
	parts := strings.Split(line, ",")
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
	}
	var region, declaredType, ocid string
	switch len(parts) {
	case 1:
		ocid = parts[0]
	case 2:
		region, ocid = parts[0], parts[1]
	case 3:
		region, declaredType, ocid = parts[0], parts[1], parts[2]
	default:
		return model.ResourceTarget{}, fmt.Errorf("expected OCID, region,OCID, or region,resource_type,OCID")
	}

	ocidType, ocidRegion, err := parseRegionalOCID(ocid)
	if err != nil {
		return model.ResourceTarget{}, err
	}
	if declaredType == "" {
		declaredType = ocidType
	}
	resourceType, err := canonicalResourceType(declaredType)
	if err != nil {
		return model.ResourceTarget{}, err
	}
	if resourceType != ocidType {
		return model.ResourceTarget{}, fmt.Errorf("declared resource type %q does not match OCID type %q", declaredType, ocidType)
	}
	if region == "" {
		region = ocidRegion
	}
	if strings.TrimSpace(region) == "" {
		return model.ResourceTarget{}, fmt.Errorf("OCID does not contain a region; use region,OCID")
	}
	return model.ResourceTarget{
		OCID:         ocid,
		Region:       strings.ToLower(region),
		ResourceType: resourceType,
	}, nil
}

func parseRegionalOCID(ocid string) (resourceType, region string, err error) {
	parts := strings.Split(strings.TrimSpace(ocid), ".")
	if len(parts) < 5 || parts[0] != "ocid1" || parts[1] == "" || parts[2] == "" {
		return "", "", fmt.Errorf("invalid OCI OCID %q", ocid)
	}
	resourceType, err = canonicalResourceType(parts[1])
	if err != nil {
		return "", "", err
	}
	return resourceType, strings.ToLower(parts[3]), nil
}

func canonicalResourceType(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "instance", "compute", "computeinstance", "compute-instance":
		return "instance", nil
	case "autonomousdatabase", "autonomous-database", "adb":
		return "autonomousdatabase", nil
	case "vcn":
		return "vcn", nil
	case "subnet":
		return "subnet", nil
	case "securitylist", "security-list", "security_list":
		return "securitylist", nil
	case "networksecuritygroup", "network-security-group", "network_security_group", "nsg":
		return "networksecuritygroup", nil
	case "cluster", "clusterscluster", "okecluster", "oke-cluster":
		return "clusterscluster", nil
	default:
		return "", fmt.Errorf("unsupported resource type %q", value)
	}
}
