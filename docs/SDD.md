# Software Design Description (SDD)

## 1. Purpose and scope

The suite reconciles or removes selected tags from exact, file-supplied OCI Compute instance, Autonomous Database, networking, and OKE cluster OCIDs. It also manages defined tag namespaces from YAML and can retire and delete explicitly selected tag definitions without deleting their namespace. Resource tools never use OCI Search or compartment discovery: they validate local target records and call the correct regional resource service directly.

Out of scope: resource discovery, automatic resource creation/deletion, automatic tag-value selection, namespace rollback after cascade deletion, OKE node-pool tagging, waiting for asynchronous OKE work requests, and credential storage.

## 2. Design goals

- Modify only exact OCIDs supplied by the operator.
- Preserve every tag not explicitly selected for update/deletion.
- Capture complete current resource tag maps before mutation.
- Make no resource changes when any authoritative preflight GET fails.
- Default to dry-run and require explicit tenancy confirmation for writes.
- Bound concurrency and total target count.
- Produce deterministic, timestamped, machine-readable evidence.

## 3. Component design

```mermaid
flowchart TB
    CMD["cmd/*-tag-manager"] --> CLI["internal/cli"]
    CLI --> CFG["internal/config<br/>target + tag line parsers"]
    CLI --> RT["internal/oci Runtime"]
    CLI --> ENG["internal/manager"]
    CLI --> REP["internal/report"]
    ENG --> OPS["internal/tagops"]
    ENG --> ADAPTER["resources/* Adapter"]
    RT --> ID["Identity: auth + READY regions"]
    ADAPTER --> CLIENTS["Compute / Database / VCN / OKE clients by region"]
    NSCMD["cmd/namespace-manager"] --> NS["internal/namespaces"]
    NS --> ID
```

### Runtime

`internal/oci.Runtime` owns the OCI configuration provider, tenancy identity, home-region Identity client, subscribed-region list, and lazy region-specific service clients. Client maps are mutex-protected. Supported authentication providers are config-file/API-key and instance principal. There is no Resource Search client.

### Exact target loading

`internal/config.LoadTargets` reads a line-oriented allow-list. It accepts `OCID`, `region,OCID`, or `region,resource_type,OCID`. The parser:

- ignores blank lines and full-line `#` comments;
- parses and canonicalizes OCI resource types;
- maps OKE `cluster` OCID types to the adapter type `clusterscluster`;
- rejects malformed, duplicate, unsupported, or explicitly mismatched targets;
- requires a region from either the line or the OCID; and
- sorts targets deterministically.

The runtime verifies that every target region is a `READY` tenancy subscription. It does not list compartments. Each adapter's authoritative GET returns the actual compartment for reporting.

### Defined-tag update loading

`internal/config.LoadDefinedTagUpdates` reads `Namespace.Key=Value`, one assignment per line. It rejects malformed or duplicate namespace/key assignments and converts the file into the common `TagManifest` model. Only defined-tag update values are supported by this format. The existing YAML manifest remains available for update/delete compatibility and free-form operations.

### Resource adapters

Every adapter implements `Kind`, `ResourceTypes`, `Get`, and `Update`. `Get` normalizes a target into `ResourceState` and captures its ETag, complete tag maps, lifecycle, display name, and real compartment. `Update` sends complete merged defined/free-form tag maps and uses `If-Match` when OCI supplies an ETag.

| Adapter | Allowed target types | OCI API |
|---|---|---|
| Compute | `instance` | `GetInstance`, `UpdateInstance` |
| Autonomous Database | `autonomousdatabase` | `GetAutonomousDatabase`, `UpdateAutonomousDatabase` |
| Network | `vcn`, `subnet`, `securitylist`, `networksecuritygroup` | Corresponding VCN API `Get*`, `Update*` |
| OKE | `clusterscluster` (`cluster` OCID) | `GetCluster`, `UpdateCluster` |

### Tag operations and preservation

`internal/tagops` deep-clones nested maps. Update begins with the complete authoritative defined/free-form maps and overlays only requested assignments. Delete removes only requested keys. The adapters then transmit those complete resulting maps because OCI update APIs treat tag maps as resource fields, not an independent per-key patch API.

### Reports and rollback

`rollback.json` contains the version, creation time, resource kind, tenancy, input target-file path, target regions, and complete resource states. ETags are excluded because historical ETags cannot safely be reused. Legacy compartment fields remain optional in the JSON model so older rollback documents can still be decoded.

Rollback does not reread a target file. It reconstructs the exact regional target set and historical tag maps from the selected rollback document.

## 4. Resource execution sequence

```mermaid
sequenceDiagram
    actor Operator
    participant CLI
    participant Input as Local input files
    participant Identity
    participant Service as Regional resource API
    participant Disk as Local reports

    Operator->>CLI: operation + target/tag files
    CLI->>Input: parse and validate exact targets
    CLI->>Identity: authenticate + validate target regions
    loop Bounded workers for every exact target
        CLI->>Service: authoritative GET by region + OCID
        Service-->>CLI: current tags + ETag + compartment
    end
    alt Any GET/terminal-state failure
        CLI->>Disk: partial snapshot + failed-preflight CSV
        CLI-->>Operator: abort; zero writes
    else All preflights pass
        CLI->>Disk: complete rollback.json
        alt Dry run
            CLI->>Disk: planned before/after CSV
        else Execute
            loop Bounded workers
                CLI->>Service: Update merged maps + If-Match
                opt ETag conflict
                    CLI->>Service: refresh GET and recompute merge
                end
            end
            CLI->>Disk: result CSV + summary
        end
    end
```

## 5. Namespace execution

The namespace manager remains separate. It lists namespaces across the tenancy and loads full tag definitions. `create` creates missing namespaces/definitions. `update` reconciles descriptions, enum validators, retirement, cost tracking, and missing definitions. It does not retire unspecified definitions.

`delete-tags` loads a separate destructive manifest containing exactly one namespace and one or more exact tag names. It refuses mixed present/missing selections, rejects concurrent `DELETING` definitions, retires active selections, waits for `INACTIVE`, and submits one `BulkDeleteTags` work request. Unlisted definitions and the namespace remain unchanged. Execution requires the standard write controls plus `--allow-tag-delete`.

`delete` retires and requests `CascadeDeleteTagNamespace`. Execution requires the standard write controls plus `--allow-cascade-delete`. Namespace deletion is irreversible within this utility.

## 6. Concurrency model

- Authoritative GETs and updates use bounded worker pools.
- `--parallelism` is validated from 1 through 32.
- Per-region SDK clients are lazy, cached, and protected during creation.
- Namespace operations remain sequential because definitions depend on their namespace.
- Target and result slices are deterministic for review and testing.

## 7. Safety model

| Control | Behavior |
|---|---|
| Exact target file | No discovery; only validated input OCIDs are considered |
| Type validation | Rejects targets belonging to another executable/resource family |
| Region validation | Every target region must be a READY subscription |
| Dry-run default | No update/delete API calls |
| Dual execution switch | Requires `--dry-run=false` and `--execute` |
| Tenancy guard | Exact authenticated tenancy OCID required for writes |
| Resource cap | Aborts above `--max-resources` |
| Preflight barrier | One failed GET stops all mutations |
| Terminal-state barrier | Deleted/deleting/terminated resources stop preflight |
| Pre-write rollback | Durable JSON written before worker updates start |
| Tag preservation | Merge/delete operates on complete authoritative current maps |
| Optimistic concurrency | ETag `If-Match`, refresh, recompute, bounded retry |
| Selected-definition delete guard | Dedicated one-namespace manifest, dry-run, explicit flag, tenancy confirmation, and work-request audit |
| Cascade delete guard | Additional explicit flag and work-request audit |

## 8. Failure handling

Local parse/type/duplicate errors return before service calls. Region validation errors return before target GETs. Preflight failures write CSV evidence and stop all writes. Update failures are isolated per resource; successful prior concurrent calls are not automatically reverted, so the apply rollback file must be retained. ETag conflicts are retried after a fresh GET. Other OCI errors are recorded in CSV.

## 9. Security and data handling

- Credentials remain in the OCI SDK provider and are never written to reports.
- API-key files should be mode `0600`; prefer instance principal on OCI Compute.
- Target files and reports contain OCIDs, compartments, display names, and possibly sensitive tags; do not publish them.
- Report/rollback JSON uses restrictive file permissions where supported.
- IAM should be split into read-only dry-run and narrowly scoped write roles.

## 10. Verification strategy

- Parser tests cover line syntax, OKE type mapping, duplicates, and wrong-executable rejection.
- Tag-operation tests cover deep copy, merge, deletion, preservation, and equality.
- Manager tests cover terminal preflight, exact rollback targeting, preservation, and rollback maps.
- `go test ./...` compiles every adapter against the pinned SDK.
- Operational acceptance should use test OCIDs/resources first: add unrelated tags, dry-run, apply, inspect all maps, then exact rollback and compare maps.

## 11. Known limitations

- The plain-OCID line format requires a usable region segment; otherwise use `region,OCID`.
- A resource can change after preflight; ETags reduce but cannot eliminate every distributed race.
- Rollback restores complete historical tag maps and can overwrite newer tag changes.
- OKE update acceptance is asynchronous; the implementation does not poll its work request.
- Selected tag-definition deletion and namespace cascade deletion are not reversible and can take up to 48 hours to propagate across resources and regions.
- Rollback restores tags only; it cannot recreate deleted tag definitions/namespaces or other settings.

## 12. Disclaimer

This SDD and implementation are independent personal work, not supported or endorsed by Oracle. They may contain errors or inaccuracies. Test and improve them at your own risk; see [../DISCLAIMER.md](../DISCLAIMER.md).
