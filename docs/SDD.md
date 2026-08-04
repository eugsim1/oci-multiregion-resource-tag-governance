# Software Design Description (SDD)

## 1. Purpose and scope

The suite reconciles or removes selected tags from OCI Compute instances, Autonomous Databases, networking resources, and OKE clusters across subscribed regions. It also manages defined tag namespaces from YAML. Resource tools use OCI Search for discovery and resource service APIs for authoritative read/update operations.

Out of scope: automatic resource creation/deletion, automatic tag-value selection, namespace rollback after cascade deletion, OKE node-pool tagging, waiting for asynchronous OKE work requests, and storage of credentials.

## 2. Design goals

- Preserve every tag not explicitly selected for update/deletion.
- Capture exact current resource tag maps before mutation.
- Make no resource changes when any authoritative preflight GET fails.
- Default to dry-run and require explicit tenancy confirmation for writes.
- Bound concurrency and total resource count.
- Use a common engine so resource families have the same behavior.
- Produce deterministic, timestamped, machine-readable evidence.

## 3. Component design

```mermaid
flowchart TB
    CMD["cmd/*-tag-manager"] --> CLI["internal/cli"]
    CLI --> RT["internal/oci Runtime"]
    CLI --> ENG["internal/manager"]
    CLI --> REP["internal/report"]
    ENG --> OPS["internal/tagops"]
    ENG --> ADAPTER["resources/* Adapter"]
    RT --> ID["Identity: auth, regions, compartments"]
    RT --> SEARCH["Resource Search clients by region"]
    ADAPTER --> CLIENTS["Compute / Database / VCN / OKE clients by region"]
    NSCMD["cmd/namespace-manager"] --> NS["internal/namespaces"]
    NS --> ID
```

### Runtime

`internal/oci.Runtime` owns the OCI configuration provider, tenancy identity, home-region Identity client, subscribed-region list, and lazily created region-specific service clients. Client maps are mutex-protected. Supported authentication providers are config-file/API-key and instance principal.

### Discovery and scope

The runtime resolves the master compartment's parent, then enumerates the active direct children under that parent. This returns the master and its siblings. `--include-descendants` changes the Identity list call to include their descendant subtrees. Search executes independently in every selected region and the engine applies the resolved compartment OCID allow-list to every result.

### Resource adapters

Every adapter implements `Kind`, `SearchTypes`, `Get`, and `Update`. `Get` normalizes the resource into a common `ResourceState` and captures its ETag. `Update` sends complete defined/free-form tag maps and uses `If-Match` when OCI supplies an ETag.

| Adapter | Search types | OCI API |
|---|---|---|
| Compute | `instance` | `GetInstance`, `UpdateInstance` |
| Autonomous Database | `autonomousdatabase` | `GetAutonomousDatabase`, `UpdateAutonomousDatabase` |
| Network | `vcn`, `subnet`, `securitylist`, `networksecuritygroup` | Corresponding VCN API `Get*`, `Update*` |
| OKE | `clusterscluster` | `GetCluster`, `UpdateCluster` |

### Tag operations

`internal/tagops` deep-clones nested maps. Update overlays only manifest `set` values. Delete removes only manifest `delete` keys and removes an empty namespace map. Equality uses deep structural comparison.

### Reports and rollback

`rollback.json` contains version, creation time, resource kind, tenancy, master/scope compartment OCIDs, regions, and complete normalized resource states. ETags are intentionally excluded because a historical ETag cannot safely be reused. `changes.csv` and `summary.json` are written after planning/execution.

## 4. Resource execution sequence

```mermaid
sequenceDiagram
    actor Operator
    participant CLI
    participant Identity
    participant Search
    participant Service as Resource service API
    participant Disk as Local reports

    Operator->>CLI: flags + manifest/rollback
    CLI->>Identity: authenticate, regions, compartment scope
    par Per selected region
        CLI->>Search: structured multi-type query
        Search-->>CLI: permission-visible resource summaries
    end
    loop Bounded workers for every hit
        CLI->>Service: authoritative GET
        Service-->>CLI: current tags + ETag
    end
    alt Any GET/terminal-state failure
        CLI->>Disk: rollback for successful reads + failed-preflight CSV
        CLI-->>Operator: abort; zero writes
    else All preflights pass
        CLI->>Disk: exact rollback.json
        alt Dry run
            CLI->>Disk: planned before/after CSV
        else Execute
            loop Bounded workers
                CLI->>Service: Update with merged maps + If-Match
                opt 412 conflict
                    CLI->>Service: refresh GET and recompute
                end
            end
            CLI->>Disk: actual result CSV + summary
        end
    end
```

## 5. Namespace execution sequence

The namespace manager lists namespaces across the tenancy and loads full tag definitions. `create` creates missing namespaces/definitions and otherwise remains idempotent. `update` reconciles descriptions, enum validators, retirement, and cost-tracking properties; it also creates missing definitions. It does not retire unspecified definitions.

`delete` plans or requests retirement followed by `CascadeDeleteTagNamespace`. Execution requires the standard write controls plus `--allow-cascade-delete`. OCI returns a work-request OCID, which is recorded in CSV/JSON. Namespace deletion is irreversible within this utility.

## 6. Concurrency model

- Search regions share a bounded worker pool.
- Authoritative GETs and updates share bounded worker pools.
- `--parallelism` is validated from 1 through 32.
- Per-region SDK clients are lazy, cached, and protected during creation.
- Namespace operations remain sequential because tag definitions depend on their namespace and cascade deletion is tenancy-global.
- Result slices use stable input indexes and are sorted before reporting for reproducibility.

## 7. Safety model

| Control | Behavior |
|---|---|
| Dry-run default | No update/delete API calls |
| Dual execution switch | Requires `--dry-run=false` and `--execute` |
| Tenancy guard | Exact authenticated tenancy OCID required for writes |
| Scope allow-list | Filters every Search hit by resolved compartment OCID |
| Resource cap | Aborts above `--max-resources` |
| Preflight barrier | One failed GET stops all mutations |
| Terminal-state barrier | Deleted/deleting/terminated resources stop preflight |
| Pre-write rollback | Durable JSON written before worker updates start |
| Optimistic concurrency | ETag `If-Match`, refresh, recompute, bounded retry |
| Cascade delete guard | Additional explicit flag and asynchronous work-request audit |

## 8. Failure handling

Search or scope failure returns before reportable resources are known. Preflight failures write their CSV rows and stop all writes. Update failures are isolated per resource; successful prior concurrent calls are not automatically reverted, so use the rollback file. OCI `412` responses are classified as conflicts and retried after a fresh GET. Other errors are preserved in CSV.

## 9. Security and data handling

- Credentials remain in the OCI SDK provider and are never written to reports.
- Report/rollback files use restrictive JSON file permissions where supported, but operators must secure the parent directory.
- Tag maps can contain sensitive organizational identifiers; do not publish reports.
- API key files should be mode `0600`; prefer instance principal on OCI Compute.
- IAM should be split into read-only dry-run and narrow write roles.

## 10. Verification strategy

- Unit tests cover deep-copy, merge, deletion, preservation, and equality semantics.
- `go test ./...` compiles every OCI adapter against the pinned SDK.
- `go vet ./...` supplies static checks.
- Operational acceptance: create a disposable compartment tree, create one resource of each type, apply extra unrelated tags, dry-run, execute, inspect CSV, then exact rollback and compare maps.

## 11. Known limitations

- OCI Search is eventually consistent and returns only resources visible to the identity.
- A resource can change after preflight; ETags reduce but cannot eliminate all distributed race outcomes.
- The OKE update response is asynchronous; the current implementation records API acceptance.
- Namespace cascade deletion is not reversible and may take time to propagate.
- Rollback restores tags only; it cannot recreate deleted tag definitions/namespaces or other resource settings.

## 12. Disclaimer

This SDD and its implementation are independent personal work, not supported or endorsed by Oracle. They may contain errors or inaccuracies. Test and improve them at your own risk; see [../DISCLAIMER.md](../DISCLAIMER.md).
