# OCI Multiregion Resource Tag Governance

A Go 1.24 command-line suite for applying, deleting, and rolling back OCI tags on an exact file-based resource allow-list. Resource managers do **not** use OCI Search and do not require a compartment OCID. Each target is read directly with its regional service API before any update, unrelated existing tags are preserved, and a complete rollback snapshot is written before mutation.

The five independent binaries are:

| Binary | Scope |
|---|---|
| `namespace-manager` | Create/reconcile definitions, delete selected definitions, or cascade-delete complete defined-tag namespaces |
| `compute-tag-manager` | Compute instances (`instance`) |
| `adb-tag-manager` | Autonomous Databases (`autonomousdatabase`) |
| `network-tag-manager` | VCNs, subnets, security lists, and NSGs |
| `oke-tag-manager` | OKE clusters (`clusterscluster`; OCID type `cluster`) |

`--dry-run=true` is the default. A real change requires `--dry-run=false`, `--execute`, and an exact `--confirm-tenancy` value.

> [!IMPORTANT]
> This is an independent personal project, not an Oracle product. It is not supported or endorsed by Oracle and may contain errors or inaccuracies. Read [DISCLAIMER.md](DISCLAIMER.md), test in non-production, and use it at your own risk.

## Architecture

```mermaid
flowchart LR
    U["Operator or OCI Compute runner"] --> AUTH["API-key auth or instance principal"]
    TARGETS["Exact target file<br/>one OCID per line"] --> ENGINE["Guarded bounded worker pool"]
    TAGS["Defined-tag file<br/>Namespace.Key=Value"] --> ENGINE
    AUTH --> ENGINE
    ENGINE --> REGION["Validate READY target regions"]
    REGION --> GET["Authoritative regional service GET + ETag"]
    GET --> SNAP["Write complete rollback.json"]
    SNAP --> PLAN{"Dry run?"}
    PLAN -->|Yes| REPORT["changes.csv + summary.json"]
    PLAN -->|No| UPDATE["Regional service Update API<br/>merged complete tag maps"]
    UPDATE --> REPORT
```

The editable diagram is [docs/architecture/oci-architecture.drawio](docs/architecture/oci-architecture.drawio), with a rendered copy at [docs/architecture/oci-architecture.png](docs/architecture/oci-architecture.png). The detailed design is in [docs/SDD.md](docs/SDD.md).

The sanitized local source path used to prepare this release is recorded in [location.md](location.md).

## Target file format

Every update or delete run requires `--target-file`. Blank lines and lines beginning with `#` are ignored. Three line formats are supported:

```text
# Preferred when the OCID contains its full regional identifier:
ocid1.instance.oc1.eu-frankfurt-1.testcompute01

# Explicit region for a legacy or nonstandard OCID:
eu-frankfurt-1,ocid1.instance.oc1.eu-frankfurt-1.testcompute02

# Explicit region and resource type:
eu-frankfurt-1,instance,ocid1.instance.oc1.eu-frankfurt-1.testcompute03
```

The file is an exact allow-list:

- OCI Search is never called.
- A compartment OCID is not a command-line input.
- Duplicate OCIDs fail validation.
- An unsupported or mismatched OCID type fails validation.
- Every target region must be a `READY` subscription in the authenticated tenancy.
- The authoritative GET response records the real compartment in reports and rollback data.

Examples are supplied for each executable:

- [config/targets-compute.example.txt](config/targets-compute.example.txt)
- [config/targets-adb.example.txt](config/targets-adb.example.txt)
- [config/targets-network.example.txt](config/targets-network.example.txt)
- [config/targets-oke.example.txt](config/targets-oke.example.txt)

The example OCIDs are test-only and must be replaced.

## Defined-tag update file

`--defined-tags-file` reads one defined-tag assignment per line:

```text
# Namespace.Key=Value
ResourceGovernance.Application=TenancyAdmin
ResourceGovernance.Environment=Production
```

Rules:

- Blank lines and `#` comments are ignored.
- The first `=` separates the tag reference from its value, so a value may contain additional `=` characters.
- Duplicate namespace/key assignments, including case-only duplicates, are rejected.
- Only listed defined tags are overlaid.
- Every other existing defined tag and every existing free-form tag is preserved.

See [config/defined-tags.example.txt](config/defined-tags.example.txt). The legacy YAML `--tag-file` remains available for update and delete operations, but it is mutually exclusive with `--defined-tags-file` during update.

## Included tag definition

[config/tag-namespaces.yaml](config/tag-namespaces.yaml) defines:

- `ResourceGovernance.Environment`: `Non-Production`, `Production`, `Shared`
- `ResourceGovernance.Application`: `CRM`, `Corebanking`, `DigitalPlatform`, `DataManagement`, `Networking`, `Devops`, `Security`, `TenancyAdmin`
- `ResourceGovernance.Database`: `PostgreSQL`, `Exadata`

The namespace and tag key must already exist before a resource update. When `Application` uses an enum validator, `TenancyAdmin` must be an allowed value.

## Prerequisites and build

- Go 1.24+ for source builds
- OCI API signing-key configuration or an OCI Compute instance principal
- IAM permission to list region subscriptions, read target resources, use the defined-tag namespace, and update resources for execution
- Existing defined tag namespace/key/value definitions

Linux:

```bash
cd oci-multiregion-resource-tag-governance
chmod +x build.sh
./build.sh
```

PowerShell:

```powershell
Set-Location 'C:\path\to\oci-multiregion-resource-tag-governance'
go test ./...
New-Item -ItemType Directory -Force .\bin
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -o .\bin\compute-tag-manager.exe .\cmd\compute-tag-manager
go build -buildvcs=false -trimpath -o .\bin\namespace-manager.exe .\cmd\namespace-manager
```

## Authentication

### API signing key

Create `~/.oci/config` and restrict the private key:

```ini
[DEFAULT]
user=ocid1.user.oc1..replace_me
fingerprint=00:11:22:replace_me
tenancy=ocid1.tenancy.oc1..replace_me
region=eu-frankfurt-1
key_file=/home/opc/.oci/oci_api_key.pem
```

```bash
chmod 600 ~/.oci/config ~/.oci/oci_api_key.pem
./bin/compute-tag-manager --auth config_file --profile DEFAULT --help
```

### Instance principal

Place the OCI Compute runner in a dynamic group, grant the dynamic group the required policies, and use:

```bash
./bin/compute-tag-manager --auth instance_principal --help
```

No API signing key or OCI Vault secret is needed for instance-principal authentication.

## IAM starting point

Replace the group and compartment names. Narrow permissions for production.

```text
# Required to apply defined tags:
Allow group ResourceTagOperators to use tag-namespaces in tenancy where target.tag-namespace.name='ResourceGovernance'

# Resource read/update examples; scope these to target compartments:
Allow group ResourceTagOperators to use instances in compartment ComputeCompartment
Allow group ResourceTagOperators to manage autonomous-database-family in compartment DatabaseCompartment
Allow group ResourceTagOperators to manage virtual-network-family in compartment NetworkCompartment
Allow group ResourceTagOperators to manage cluster-family in compartment OKECompartment

# Required only for namespace create/update, selected tag-definition deletion, or namespace deletion:
Allow group ResourceTagOperators to manage tag-namespaces in tenancy
```

For instance principals, replace `group ResourceTagOperators` with `dynamic-group ResourceTagRunners`.

## Complete tag-management scenario guide

All examples default to dry-run unless they explicitly contain all three execution guards: `--dry-run=false`, `--execute`, and `--confirm-tenancy`. Destructive schema operations require one additional operation-specific guard.

Set the authenticated tenancy OCID once for the execution examples:

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'
```

### Scenario 1: create missing namespaces and tag definitions

Edit [config/tag-namespaces.yaml](config/tag-namespaces.yaml) so it contains the complete desired enum values for every listed definition. `create` creates only missing namespaces or definitions; it does not rewrite an existing definition.

```bash
# Dry-run
./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT

# Execute after reviewing the namespace report
./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

### Scenario 2: reconcile descriptions, enum values, cost tracking, or retired definitions

`update` creates missing definitions, updates every definition listed in the YAML, and reactivates listed retired definitions. Definitions omitted from the YAML remain untouched. For an enum-valued tag, the YAML list is the complete replacement validator, so retain every allowed value that must continue to work.

```bash
# Dry-run
./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT

# Execute
./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

### Scenario 3: create or update tag assignments on resources

There is no separate resource-assignment `create` operation. `update` adds a missing assignment or changes its value and preserves every unlisted defined or free-form tag.

```bash
# Dry-run against exact Compute OCIDs
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --auth config_file \
  --profile DEFAULT

# Execute
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Use the same command shape with `adb-tag-manager`, `network-tag-manager`, or `oke-tag-manager` and that manager's exact target file.

### Scenario 4: remove selected assignments from selected resources

Edit only the `delete` section of [config/tag-operation.example.yaml](config/tag-operation.example.yaml). This operation removes the listed assignments from the exact resource OCIDs; it does not delete their tag definitions.

```bash
# Dry-run
./bin/compute-tag-manager \
  --operation delete \
  --target-file config/targets-compute.txt \
  --tag-file config/tag-operation.example.yaml \
  --auth config_file \
  --profile DEFAULT

# Execute
./bin/compute-tag-manager \
  --operation delete \
  --target-file config/targets-compute.txt \
  --tag-file config/tag-operation.example.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

### Scenario 5: roll back a resource assignment operation

Use the exact `rollback.json` generated before the original update or resource-assignment deletion:

```bash
# Dry-run
./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file reports/compute-TIMESTAMP/rollback.json \
  --auth config_file \
  --profile DEFAULT

# Execute
./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file reports/compute-TIMESTAMP/rollback.json \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Rollback restores complete historical resource tag maps. It cannot recreate a deleted tag definition or namespace.

### Scenario 6: delete selected tag definitions but keep the namespace

Copy and edit the dedicated destructive manifest. It accepts exactly one namespace per run and one or more exact tag key names:

```bash
cp config/tag-definitions-delete.example.yaml config/tag-definitions-delete.yaml
chmod 600 config/tag-definitions-delete.yaml
```

```yaml
version: 1
tag_namespaces:
  - name: ResourceGovernance
    tags:
      - Database
      - Application
```

Run the required dry-run:

```bash
./bin/namespace-manager \
  --operation delete-tags \
  --delete-tags-file config/tag-definitions-delete.yaml \
  --auth config_file \
  --profile DEFAULT
```

Review `target_tags`, `before_json`, and `after_json` in the generated namespace report. Then execute with the additional destructive guard:

```bash
./bin/namespace-manager \
  --operation delete-tags \
  --delete-tags-file config/tag-definitions-delete.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --allow-tag-delete \
  --confirm-tenancy "${TENANCY_OCID}"
```

The manager resolves each exact definition, retires active definitions, waits for them to reach `INACTIVE`, and submits one OCI `BulkDeleteTags` work request. The namespace and every unlisted definition are preserved. If all requested definitions are already absent, the result is `unchanged`; a mixture of present and missing targets fails before mutation to prevent a partial or mistyped selection.

Deletion is tenancy-wide and irreversible: OCI removes the selected tags from every resource, cost-tracking and dynamic-group behavior changes immediately, and completion can take up to 48 hours. Do not start another selected-tag or cascade deletion until the work request completes. Read the work-request OCID from `changes.csv` or `details.json`, then monitor it with:

```bash
WORK_REQUEST_OCID='<copy work_request_ocid from the namespace report>'

oci iam work-request get \
  --work-request-id "${WORK_REQUEST_OCID}" \
  --profile DEFAULT
```

### Scenario 7: delete an entire tag namespace

This is broader than `delete-tags`. It retires and cascade-deletes the namespace, all definitions inside it, and all corresponding assignments across the tenancy.

```bash
# Required dry-run
./bin/namespace-manager \
  --operation delete \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT

# Execute only after reviewing the complete namespace contents
./bin/namespace-manager \
  --operation delete \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --allow-cascade-delete \
  --confirm-tenancy "${TENANCY_OCID}"
```

The cascade operation is asynchronous and irreversible. Wait for any previous tag-deletion work request to finish first.

### Scenario 8: verify current definitions and resource assignments

```bash
NAMESPACE_OCID='ocid1.tagnamespace.oc1..replace_me'

oci iam tag list \
  --tag-namespace-id "${NAMESPACE_OCID}" \
  --all \
  --profile DEFAULT

oci compute instance get \
  --instance-id 'ocid1.instance.oc1.eu-frankfurt-1.replace_me' \
  --query 'data."defined-tags"' \
  --profile DEFAULT
```

## Optional: reconcile `TenancyAdmin` into the tag definition

First review [config/tag-namespaces.yaml](config/tag-namespaces.yaml). The namespace update sets enum validators from the complete YAML list, so include every value that must remain allowed.

Dry-run:

```bash
./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT
```

Execute after reviewing the report:

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'

./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

## Complete Compute example: create, update, and rollback tags

In OCI, creating a tag schema and assigning a tag to an instance are separate operations:

1. `namespace-manager` creates or reconciles the `ResourceGovernance` namespace and its `Application` tag definition.
2. `compute-tag-manager --operation update` creates the assignment when an instance does not yet have the tag, or updates its value when it already exists. There is no separate resource-assignment `create` operation.
3. `compute-tag-manager --operation rollback` restores the complete pre-apply tag maps recorded by the selected apply run.

The following examples use three intentionally nonfunctional test OCIDs. Replace them with real instance OCIDs before running anything against OCI.

### 1. Create the exact Compute target file

Create `config/targets-compute.txt`:

```text
# One regional instance OCID per line
ocid1.instance.oc1.me-jeddah-1.testcompute01
ocid1.instance.oc1.me-riyadh-1.testcompute02

# The explicit region,type,OCID form is also accepted
eu-frankfurt-1,instance,ocid1.instance.oc1.eu-frankfurt-1.testcompute03
```

Blank lines and lines starting with `#` are ignored. The file above contains exactly three targets, so the examples use `--max-resources 3`. The operation aborts if the file contains more than that limit.

For a legacy OCID whose region segment is not a full subscribed region name, use:

```text
eu-frankfurt-1,ocid1.instance.oc1.legacy-region-key.testcompute04
```

### 2. Create the defined-tag assignment file

Create `config/defined-tags-create.txt`:

```text
# Namespace.Key=Value
ResourceGovernance.Application=TenancyAdmin
```

If a target has no `ResourceGovernance.Application` assignment, this creates it. If the assignment already exists, the value is updated to `TenancyAdmin`. Existing unrelated defined tags and all existing free-form tags are preserved.

### 3. Create or reconcile the tag namespace and definition

Skip this step if `ResourceGovernance.Application` already exists, is active, and accepts `TenancyAdmin`.

Review [config/tag-namespaces.yaml](config/tag-namespaces.yaml) first. It contains the complete allowed `Application` enum, including `TenancyAdmin`.

#### Linux: schema dry-run and create

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'

# Dry-run: create missing namespace/key definitions
./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --dry-run=true

# Execute only after reviewing the generated namespace report
./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

If `ResourceGovernance.Application` already exists but its enum does not include `TenancyAdmin`, reconcile the existing definition with `--operation update`:

```bash
./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --dry-run=true

./bin/namespace-manager \
  --operation update \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

The YAML validator list is authoritative during reconciliation. Include every enum value that must remain allowed.

#### PowerShell: schema dry-run and reconciliation

```powershell
$TenancyOcid = 'ocid1.tenancy.oc1..replace_me'

.\bin\namespace-manager.exe `
  --operation update `
  --namespace-file .\config\tag-namespaces.yaml `
  --auth config_file `
  --config-file "$HOME\.oci\config" `
  --profile DEFAULT `
  --dry-run=true

.\bin\namespace-manager.exe `
  --operation update `
  --namespace-file .\config\tag-namespaces.yaml `
  --auth config_file `
  --config-file "$HOME\.oci\config" `
  --profile DEFAULT `
  --dry-run=false `
  --execute `
  --confirm-tenancy $TenancyOcid
```

### 4. Dry-run creating/applying the tag assignments

#### Linux

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags-create.txt \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=true \
  --output-dir reports
```

#### PowerShell

```powershell
.\bin\compute-tag-manager.exe `
  --operation update `
  --target-file .\config\targets-compute.txt `
  --defined-tags-file .\config\defined-tags-create.txt `
  --auth config_file `
  --config-file "$HOME\.oci\config" `
  --profile DEFAULT `
  --parallelism 3 `
  --max-resources 3 `
  --dry-run=true `
  --output-dir .\reports
```

The tool validates every local line, confirms that all target regions are `READY` tenancy subscriptions, and calls `GetInstance` for exactly those three OCIDs. No Compute update is called during dry-run.

The command prints a timestamped directory containing:

```text
reports/compute-TIMESTAMP/changes.csv
reports/compute-TIMESTAMP/rollback.json
reports/compute-TIMESTAMP/summary.json
```

Review `changes.csv`:

- `planned`: the tag would be created or changed.
- `unchanged`: the target already has the desired value.
- `failed-preflight`: the entire run stops with zero mutations.

Confirm that the report contains exactly the OCIDs from `targets-compute.txt`, and that `after_defined_tags_json` contains the desired assignment while retaining every unrelated tag.

### 5. Execute creation/application of the tag assignments

Use the same immutable input files that you reviewed during dry-run.

#### Linux

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'

./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags-create.txt \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}" \
  --output-dir reports
```

#### PowerShell

```powershell
$TenancyOcid = 'ocid1.tenancy.oc1..replace_me'

.\bin\compute-tag-manager.exe `
  --operation update `
  --target-file .\config\targets-compute.txt `
  --defined-tags-file .\config\defined-tags-create.txt `
  --auth config_file `
  --config-file "$HOME\.oci\config" `
  --profile DEFAULT `
  --parallelism 3 `
  --max-resources 3 `
  --dry-run=false `
  --execute `
  --confirm-tenancy $TenancyOcid `
  --output-dir .\reports
```

Keep the `rollback.json` generated by this apply, not the earlier dry-run snapshot. The apply snapshot contains the complete defined and free-form tag maps immediately before the update requests.

### 6. Update the tag value on the same Compute list

To demonstrate an existing-assignment update, create `config/defined-tags-update.txt`:

```text
ResourceGovernance.Application=Security
```

Dry-run the value change:

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags-update.txt \
  --auth config_file \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=true
```

Execute after reviewing the new report:

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags-update.txt \
  --auth config_file \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

This changes only `ResourceGovernance.Application`. It does not delete other keys in `ResourceGovernance`, other namespaces such as `Oracle-Tags`, or free-form tags.

Each successful apply has its own rollback file. Use the rollback file from the specific apply that you want to reverse.

### 7. Verify the applied tags

The apply report's `after_defined_tags_json` should contain the requested assignment, for example:

```json
{
  "ResourceGovernance": {
    "Application": "TenancyAdmin"
  }
}
```

PowerShell report review:

```powershell
$Changes = '.\reports\compute-APPLY-TIMESTAMP\changes.csv'

Import-Csv $Changes |
  Select-Object ocid, region, compartment_ocid, status, error, after_defined_tags_json |
  Format-List
```

Directly verify one instance with OCI CLI:

```bash
oci compute instance get \
  --instance-id 'ocid1.instance.oc1.me-jeddah-1.replace_me' \
  --region me-jeddah-1 \
  --profile DEFAULT \
  --query 'data."defined-tags".ResourceGovernance.Application' \
  --raw-output
```

Expected output for the create/apply example:

```text
TenancyAdmin
```

### 8. Dry-run an exact rollback

Choose the `rollback.json` from the actual apply you want to reverse:

```bash
ROLLBACK='reports/compute-APPLY-TIMESTAMP/rollback.json'

./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file "${ROLLBACK}" \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=true \
  --output-dir reports
```

Rollback does not accept `--target-file` or a tag-definition file. Its exact OCIDs, regions, resource types, and historical tag maps come from the selected rollback document.

Review the rollback dry-run `changes.csv`. Because rollback restores complete historical maps, verify that it will not overwrite legitimate tag changes made by another actor after the original apply.

### 9. Execute rollback

#### Linux

```bash
./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file "${ROLLBACK}" \
  --auth config_file \
  --config-file ~/.oci/config \
  --profile DEFAULT \
  --parallelism 3 \
  --max-resources 3 \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}" \
  --output-dir reports
```

#### PowerShell

```powershell
$Rollback = '.\reports\compute-APPLY-TIMESTAMP\rollback.json'

.\bin\compute-tag-manager.exe `
  --operation rollback `
  --rollback-file $Rollback `
  --auth config_file `
  --config-file "$HOME\.oci\config" `
  --profile DEFAULT `
  --parallelism 3 `
  --max-resources 3 `
  --dry-run=false `
  --execute `
  --confirm-tenancy $TenancyOcid `
  --output-dir .\reports
```

The rollback run first captures the current tags in a new rollback snapshot, making the rollback operation itself auditable and reversible. Verify the restored values using its `changes.csv` and direct OCI queries.

## Other resource managers

The same defined-tag file works with every manager:

```bash
./bin/adb-tag-manager \
  --operation update \
  --target-file config/targets-adb.txt \
  --defined-tags-file config/defined-tags.txt

./bin/network-tag-manager \
  --operation update \
  --target-file config/targets-network.txt \
  --defined-tags-file config/defined-tags.txt

./bin/oke-tag-manager \
  --operation update \
  --target-file config/targets-oke.txt \
  --defined-tags-file config/defined-tags.txt
```

Add `--dry-run=false --execute --confirm-tenancy "${TENANCY_OCID}"` only after reviewing each dry-run.

Resource-specific behavior:

- [Compute](resources/compute/README.md)
- [Autonomous Database](resources/autonomousdatabase/README.md)
- [VCN, subnet, security list, and NSG](resources/network/README.md)
- [OKE](resources/oke/README.md)

## Delete selected resource tag assignments

Deletion retains the YAML manifest because a delete line contains no value. Configure the `delete` section of [config/tag-operation.example.yaml](config/tag-operation.example.yaml), then dry-run:

```bash
./bin/compute-tag-manager \
  --operation delete \
  --target-file config/targets-compute.txt \
  --tag-file config/tag-operation.example.yaml
```

This removes only the selected assignments from exact target resources; it does not delete tag definitions or namespaces.

## Reports

Each resource run creates `reports/<resource>-TIMESTAMP/`:

```text
changes.csv      before/after record per exact target
rollback.json    complete pre-operation tag maps and target metadata
summary.json     timing, target file, regions, counts, and report paths
```

The CSV includes timestamp, operation, dry-run flag, resource type, OCID, display name, region, actual compartment, status/error, and JSON tag maps before and after.

Each namespace run creates `reports/namespace-TIMESTAMP/changes.csv` and `details.json`. For `delete-tags`, both reports record the exact target tag names, predicted lifecycle changes, status, error details, and the asynchronous OCI work-request OCID.

## Namespace flags

| Flag | Meaning |
|---|---|
| `--operation` | `create`, `update`, `delete-tags`, or `delete` |
| `--namespace-file` | Desired-state YAML for create/update or the namespace allow-list for cascade deletion |
| `--delete-tags-file` | Dedicated destructive YAML containing exactly one namespace and selected tag key names |
| `--dry-run` | Defaults to `true` |
| `--execute` | Required for every real change |
| `--allow-tag-delete` | Additional guard required by real `delete-tags` execution |
| `--allow-cascade-delete` | Additional guard required by complete namespace deletion |
| `--confirm-tenancy` | Exact authenticated tenancy OCID required for real changes |
| `--auth` | `config_file` or `instance_principal` |
| `--config-file` / `--profile` | API-key configuration selection |
| `--region` | Bootstrap region override; tag namespace calls use the tenancy home region |
| `--output-dir` | Report root, default `reports` |

## Resource flags

| Flag | Meaning |
|---|---|
| `--operation` | `update`, `delete`, or `rollback` |
| `--target-file` | Required exact target allow-list for update/delete |
| `--defined-tags-file` | Line-oriented `Namespace.Key=Value` update file |
| `--tag-file` | Legacy YAML update/delete manifest |
| `--rollback-file` | Required for rollback; contains exact targets and historical tag maps |
| `--dry-run` | Defaults to `true` |
| `--execute` | Required for real changes |
| `--confirm-tenancy` | Exact authenticated tenancy OCID required for real changes |
| `--auth` | `config_file` or `instance_principal` |
| `--config-file` / `--profile` | API-key configuration selection |
| `--region` | Authentication bootstrap-region override |
| `--parallelism` | GET/update worker limit, default 8, range 1-32 |
| `--max-resources` | Target-count safety limit, default 10000 |
| `--conflict-retries` | ETag refresh/retry attempts, default 3, range 1-10 |
| `--output-dir` | Report root, default `reports` |

Run any binary with `--help` for the authoritative list.

## Safety notes

- No OCI Search client or compartment discovery is used by resource managers.
- No mutation begins unless every exact target passes an authoritative service GET.
- Update overlays selected tags on the complete current maps; unrelated defined and free-form tags are preserved.
- ETags prevent blind overwrite. On a conflict, the tool refreshes the resource and recomputes the merge.
- `--max-resources` protects against an unexpectedly large input file.
- Keep target, report, and rollback files private.
- OKE update acceptance is asynchronous; `updated` means OCI accepted the request.
- `delete-tags` retains the namespace but permanently deletes the selected definitions and removes their assignments tenancy-wide through an asynchronous work request.
- `delete-tags` accepts one namespace per run so all selected definitions use one OCI bulk-deletion request.
- Namespace cascade deletion remains tenancy-wide and cannot be reversed by resource rollback.

## Development

```bash
gofmt -w .
go test ./...
go vet ./...
```

The module pins OCI Go SDK `v65.117.1`; review and test SDK upgrades before deployment.

## Official references

- [Managing tags and tag namespaces](https://docs.oracle.com/en-us/iaas/Content/Tagging/Tasks/managingtagsandtagnamespaces.htm)
- [Deleting selected tag key definitions](https://docs.oracle.com/en-us/iaas/Content/Tagging/Tasks/managingtagsandtagnamespaces_topic-To_delete_a_tag_key_definition.htm)
- [OCI CLI bulk tag-definition deletion](https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/cmdref/iam/tag/bulk-delete.html)
- [OCI IAM work-request status](https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/cmdref/iam/work-request/get.html)
- [Updating a tag for a single resource](https://docs.oracle.com/en-us/iaas/Content/General/Tasks/resourcetags-updating-tags-single-resource.htm)
- [OCI Compute instance update CLI](https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/cmdref/compute/instance/update.html)
- [OCI Go SDK OKE UpdateCluster example](https://docs.oracle.com/en-us/iaas/tools/go-sdk-examples/latest/containerengine/UpdateCluster.go.html)

## License and disclaimer

MIT licensed; see [LICENSE](LICENSE). The limitations and independent-project notice in [DISCLAIMER.md](DISCLAIMER.md) apply to all code, examples, diagrams, and documents in this repository.
