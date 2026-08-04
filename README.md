# OCI Multiregion Resource Tag Governance

A Go 1.24 command-line suite for governing OCI defined/free-form tags across subscribed regions. It discovers resources with OCI Search, obtains authoritative current tags from each service API, preserves unrelated tags, creates timestamped before/after CSV reports, and writes exact rollback JSON before any resource mutation.

The five independent Linux binaries are:

| Binary | Scope |
|---|---|
| `namespace-manager` | Create/reconcile or cascade-delete defined tag namespaces and enum-valued tag definitions from YAML |
| `compute-tag-manager` | Compute instances (`instance`) |
| `adb-tag-manager` | Autonomous Databases (`autonomousdatabase`) |
| `network-tag-manager` | VCNs, subnets, security lists, and NSGs (`vcn`, `subnet`, `securitylist`, `networksecuritygroup`) |
| `oke-tag-manager` | OKE clusters (`clusterscluster`) |

`--dry-run=true` is the default. A real change requires all three controls: `--dry-run=false`, `--execute`, and an exact `--confirm-tenancy` value.

> [!IMPORTANT]
> This is an independent personal project, not an Oracle product. It is not supported or endorsed by Oracle and may contain errors or inaccuracies. Read [DISCLAIMER.md](DISCLAIMER.md), test in non-production, and use it at your own risk.

## OCI architecture

```mermaid
flowchart LR
    U["Linux operator or OCI Compute runner"] --> A["API-key auth or instance principal"]
    A --> IAM["OCI IAM / Identity home region"]
    A --> SRCH["OCI Search API in each subscribed region"]
    IAM --> SCOPE["Master compartment + direct siblings<br/>optional descendant subtrees"]
    SRCH --> SCOPE
    SCOPE --> POOL["Bounded Go worker pool"]
    POOL --> GET["Authoritative service GET + ETag"]
    GET --> SNAP["Pre-change rollback.json"]
    SNAP --> PLAN{"Dry run?"}
    PLAN -->|Yes| CSV["Timestamped CSV + summary"]
    PLAN -->|No| API["Compute / Database / VCN / OKE update API"]
    API --> CSV
```

The editable diagram is [docs/architecture/oci-architecture.drawio](docs/architecture/oci-architecture.drawio), with a rendered copy at [docs/architecture/oci-architecture.png](docs/architecture/oci-architecture.png). The detailed software design is in [docs/SDD.md](docs/SDD.md).

## Important OCI tag model

OCI defined tags are addressed as `Namespace.TagKey=Value`. The requested content is supplied as one namespace named `ResourceGovernance` with three enum-valued keys:

- `ResourceGovernance.Environment`: `Non-Production`, `Production`, `Shared`
- `ResourceGovernance.Application`: `CRM`, `Corebanking`, `DigitalPlatform`, `DataManagement`, `Networking`, `Devops`, `Security`
- `ResourceGovernance.Database`: `PostgreSQL`, `Exadata`

Edit [config/tag-namespaces.yaml](config/tag-namespaces.yaml) if your organization needs multiple namespaces. The file supports any number of namespaces and definitions.

## Compartment scope

Pass the master compartment OCID with `--master-compartment`. If the master is `Team-B` below parent `Business-Unit`, the default scope is every active direct child of `Business-Unit`: `Team-B` and all its siblings. The common parent itself is not included.

With `--include-descendants`, descendants below all those siblings are also included. If the tenancy root OCID is the master, the scope is the root plus its active child compartments; the flag adds their descendant tree.

Discovery still depends on the caller's IAM access. The tool applies an exact compartment allow-list after Search results, so a broad Search response cannot expand the requested scope.

## Prerequisites

- Linux x86-64 or Arm64
- Go 1.24+ for source builds
- OCI API signing-key configuration, or an OCI Compute instance principal
- IAM access to list region subscriptions and compartments, run Search, read the target resources, and update them when execution is requested
- Tag namespaces/definitions created before assigning defined tags

Clone or copy the project, then build:

```bash
cd oci-multiregion-resource-tag-governance
chmod +x build.sh
./build.sh
```

The script tests the project, removes only the five known old files under `bin/`, rebuilds statically with `CGO_ENABLED=0`, and prints SHA-256 checksums. The equivalent commands are `make all` and `make clean`.

## Authentication

### API key

Create `~/.oci/config` and keep the private key mode restricted:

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

Use `--config-file /another/path/config` when required. Never commit the config, PEM key, report files, or rollback snapshots.

### Instance principal

Place the OCI Compute instance in a dynamic group, grant that dynamic group the required policies, and run with:

```bash
./bin/compute-tag-manager --auth instance_principal --help
```

No signing key is stored on the instance. The instance metadata endpoint supplies temporary credentials.

## IAM policy starting point

The following broad example is intended to be split and narrowed to your compartments and resource types. Replace `ResourceTagOperators` with your group; for instance principals use `dynamic-group ResourceTagRunners`.

```text
Allow group ResourceTagOperators to inspect compartments in tenancy
Allow group ResourceTagOperators to read tag-namespaces in tenancy
Allow group ResourceTagOperators to inspect all-resources in tenancy
Allow group ResourceTagOperators to read instance-family in tenancy
Allow group ResourceTagOperators to read autonomous-database-family in tenancy
Allow group ResourceTagOperators to read virtual-network-family in tenancy
Allow group ResourceTagOperators to read cluster-family in tenancy

# Add only for resource execution:
Allow group ResourceTagOperators to manage instance-family in tenancy
Allow group ResourceTagOperators to manage autonomous-database-family in tenancy
Allow group ResourceTagOperators to manage virtual-network-family in tenancy
Allow group ResourceTagOperators to manage cluster-family in tenancy

# Add only for namespace create/update/delete:
Allow group ResourceTagOperators to manage tag-namespaces in tenancy
```

Validate policy names in your tenancy and restrict them with compartment placement and IAM conditions. Separate read-only dry-run and write identities wherever possible.

## 1. Manage namespace definitions

Review [config/tag-namespaces.yaml](config/tag-namespaces.yaml). A create dry-run performs authenticated reads but no writes:

```bash
./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT
```

Execute after reviewing the generated report:

```bash
TENANCY_OCID='ocid1.tenancy.oc1..replace_me'

./bin/namespace-manager \
  --operation create \
  --namespace-file config/tag-namespaces.yaml \
  --auth config_file \
  --profile DEFAULT \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Use `--operation update` to reconcile descriptions, validators, retirement state, cost-tracking state, and missing definitions. Namespace names and tag-key names are immutable in OCI; rename by carefully creating a replacement, retagging resources, and only then deleting the old namespace.

Cascade deletion is tenancy-wide and asynchronous. It removes every definition in the named namespace and those tag values from resources; it cannot be reversed by the resource rollback JSON:

```bash
./bin/namespace-manager \
  --operation delete \
  --namespace-file config/tag-namespaces.yaml \
  --dry-run=false \
  --execute \
  --allow-cascade-delete \
  --confirm-tenancy "${TENANCY_OCID}"
```

The output includes the OCI work-request OCID. Do not run namespace deletion until all required resource rollback/replacement work is complete.

## 2. Edit the resource tag manifest

[config/tag-operation.example.yaml](config/tag-operation.example.yaml) contains two independent sections:

- `set`: merged during `--operation update`; all unrelated existing defined and free-form tags remain intact.
- `delete`: exact keys removed during `--operation delete`; all other tags remain intact.

For a defined-tag deletion use `Namespace.Key`. Values are deliberately omitted because the whole key/value assignment is removed.

## 3. Dry-run a resource update

```bash
MASTER_COMPARTMENT='ocid1.compartment.oc1..replace_me'

./bin/compute-tag-manager \
  --operation update \
  --master-compartment "${MASTER_COMPARTMENT}" \
  --tag-file config/tag-operation.example.yaml \
  --include-regions eu-frankfurt-1,eu-amsterdam-1 \
  --parallelism 8 \
  --dry-run=true
```

Omit `--include-regions` to use every subscribed `READY` region. Use `--exclude-regions` to remove specific regions. Multiregion Search and service GET/update work is bounded by `--parallelism` (1-32).

## 4. Execute after review

Inspect `changes.csv`, `summary.json`, and `rollback.json`, then run:

```bash
./bin/compute-tag-manager \
  --operation update \
  --master-compartment "${MASTER_COMPARTMENT}" \
  --tag-file config/tag-operation.example.yaml \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

Substitute `adb-tag-manager`, `network-tag-manager`, or `oke-tag-manager` for the other resource families. Resource-specific behavior is documented below:

- [Compute](resources/compute/README.md)
- [Autonomous Database](resources/autonomousdatabase/README.md)
- [VCN, subnet, security list, and NSG](resources/network/README.md)
- [OKE](resources/oke/README.md)

## Delete selected resource tags

```bash
./bin/compute-tag-manager \
  --operation delete \
  --master-compartment "${MASTER_COMPARTMENT}" \
  --tag-file config/tag-operation.example.yaml
```

Review the plan, then add `--dry-run=false --execute --confirm-tenancy "${TENANCY_OCID}"`.

This deletes tag assignments from resources; it does not delete OCI tag definitions or namespaces.

## Exact rollback

Every resource run writes the complete, authoritative pre-operation `defined_tags` and `freeform_tags` maps before the first update request. Rollback restores both maps exactly, not merely the keys in the manifest.

First dry-run the rollback:

```bash
ROLLBACK='reports/compute-20260804T120000Z/rollback.json'

./bin/compute-tag-manager \
  --operation rollback \
  --master-compartment "${MASTER_COMPARTMENT}" \
  --rollback-file "${ROLLBACK}"
```

Then execute it:

```bash
./bin/compute-tag-manager \
  --operation rollback \
  --master-compartment "${MASTER_COMPARTMENT}" \
  --rollback-file "${ROLLBACK}" \
  --dry-run=false \
  --execute \
  --confirm-tenancy "${TENANCY_OCID}"
```

The rollback run first creates another snapshot of the current state, making the rollback itself auditable and reversible. A rollback file is rejected if its tenancy or resource kind differs, and any resource outside the current compartment scope is rejected.

## Reports

Each run creates `reports/<resource>-YYYYMMDDTHHMMSSZ/`:

```text
changes.csv      one before/after record per resource
rollback.json    complete pre-operation tag maps and scope metadata
summary.json     timing, region/scope metadata, and status counts
```

The CSV includes timestamp, operation, dry-run flag, resource type, OCID, name, region, compartment, status/error, and JSON representations of tags before and after. A failed authoritative GET stops the entire run before any mutation and records `failed-preflight` rows.

## Common resource flags

| Flag | Meaning |
|---|---|
| `--operation` | `update`, `delete`, or `rollback` |
| `--master-compartment` | Required master OCID; direct siblings are included |
| `--include-descendants` | Add descendant trees below the siblings' common parent |
| `--tag-file` | YAML `set`/`delete` manifest |
| `--rollback-file` | Required for rollback |
| `--dry-run` | Defaults to `true` |
| `--execute` | Required for real changes |
| `--confirm-tenancy` | Exact authenticated tenancy OCID required for real changes |
| `--include-regions` / `--exclude-regions` | Comma-separated region filters |
| `--parallelism` | Worker limit, default 8, maximum 32 |
| `--page-size` | Search page size, default 1000 |
| `--max-resources` | Abort safety threshold, default 10000 |
| `--conflict-retries` | ETag refresh/retry attempts, default 3 |
| `--output-dir` | Report root, default `reports` |

Run any binary with `--help` for the authoritative list.

## Safety and operational notes

- No mutation begins unless every discovered resource passes an authoritative service GET. Terminal/deleting resources fail preflight.
- Search results are permission-dependent and region-scoped. Missing IAM permissions can make an inventory incomplete.
- Updates include the complete merged tag maps because OCI update APIs replace tag maps rather than patching individual keys.
- ETags prevent blind overwrite; on conflict, the tool re-reads and recomputes update/delete targets up to the configured retry count.
- Keep rollback/report files private: tags can contain organizational or personal data.
- OKE update acceptance is asynchronous. `updated` means OCI accepted the request, not that its work request has finished.
- Do not cascade-delete a namespace as part of the same change window as resource-tag rollback testing.

## Development

```bash
gofmt -w .
go test ./...
go vet ./...
```

The module pins OCI Go SDK `v65.117.1`; review and test SDK upgrades before deployment.

## Official references

- [OCI Search overview and supported resource types](https://docs.oracle.com/en-us/iaas/Content/Search/Concepts/queryoverview.htm)
- [OCI Search query syntax](https://docs.oracle.com/en-us/iaas/Content/Search/Concepts/querysyntax.htm)
- [Managing tags and tag namespaces](https://docs.oracle.com/en-us/iaas/Content/Tagging/Tasks/managingtagsandtagnamespaces.htm)
- [Cascade-delete a tag namespace](https://docs.oracle.com/en-us/iaas/Content/Tagging/Tasks/managingtagsandtagnamespaces_topic-To_delete_a_tag_namespace.htm)
- [OCI Go SDK OKE UpdateCluster example](https://docs.oracle.com/en-us/iaas/tools/go-sdk-examples/latest/containerengine/UpdateCluster.go.html)

## License and disclaimer

MIT licensed; see [LICENSE](LICENSE). The limitations and independent-project notice in [DISCLAIMER.md](DISCLAIMER.md) apply to all code, examples, diagrams, and documents in this repository.
