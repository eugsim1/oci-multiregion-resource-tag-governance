# OCI Multiregion Resource Tag Governance

A Go 1.24 command-line suite for applying, deleting, and rolling back OCI tags on an exact file-based resource allow-list. Resource managers do **not** use OCI Search and do not require a compartment OCID. Each target is read directly with its regional service API before any update, unrelated existing tags are preserved, and a complete rollback snapshot is written before mutation.

The five independent binaries are:

| Binary | Scope |
|---|---|
| `namespace-manager` | Create/reconcile or cascade-delete defined tag namespaces and enum-valued tag definitions from YAML |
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

The local source path used to prepare this release, together with its portability, security, and Oracle disclaimers, is recorded in [CURRENT_CODE_DIRECTORY.md](CURRENT_CODE_DIRECTORY.md).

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

# Required only for namespace create/update/delete:
Allow group ResourceTagOperators to manage tag-namespaces in tenancy
```

For instance principals, replace `group ResourceTagOperators` with `dynamic-group ResourceTagRunners`.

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

## Compute runbook

Copy the examples and replace the test OCIDs:

```bash
cp config/targets-compute.example.txt config/targets-compute.txt
cp config/defined-tags.example.txt config/defined-tags.txt
```

### 1. Dry-run

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --parallelism 8 \
  --max-resources 100 \
  --dry-run=true
```

The tool authenticates, validates target regions/types, performs `GetInstance` for every exact OCID, and writes:

```text
reports/compute-TIMESTAMP/changes.csv
reports/compute-TIMESTAMP/rollback.json
reports/compute-TIMESTAMP/summary.json
```

Review every row. Expected statuses are `planned` or `unchanged`. A failed GET or terminal resource produces `failed-preflight` and guarantees zero writes for that run.

### 2. Apply

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'

./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --parallelism 8 \
  --max-resources 100 \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Keep the `rollback.json` created by this apply run. It contains the complete pre-apply defined and free-form tag maps.

### 3. Verify

Inspect `changes.csv` and query each OCID using its report region. The `after_defined_tags_json` column must include:

```json
{"ResourceGovernance":{"Application":"TenancyAdmin"}}
```

Other namespaces, keys, and free-form tags should remain present.

### 4. Dry-run rollback

Rollback uses the exact resources stored in the apply snapshot; it does not accept `--target-file`:

```bash
ROLLBACK='reports/compute-APPLY-TIMESTAMP/rollback.json'

./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file "${ROLLBACK}" \
  --dry-run=true
```

### 5. Execute rollback

```bash
./bin/compute-tag-manager \
  --operation rollback \
  --rollback-file "${ROLLBACK}" \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Rollback restores complete historical tag maps. Review it carefully because it can overwrite tag changes made by another actor after the original apply. The rollback run creates another rollback snapshot, making the rollback itself reversible.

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
- [Updating a tag for a single resource](https://docs.oracle.com/en-us/iaas/Content/General/Tasks/resourcetags-updating-tags-single-resource.htm)
- [OCI Compute instance update CLI](https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/cmdref/compute/instance/update.html)
- [OCI Go SDK OKE UpdateCluster example](https://docs.oracle.com/en-us/iaas/tools/go-sdk-examples/latest/containerengine/UpdateCluster.go.html)

## License and disclaimer

MIT licensed; see [LICENSE](LICENSE). The limitations and independent-project notice in [DISCLAIMER.md](DISCLAIMER.md) apply to all code, examples, diagrams, and documents in this repository.
