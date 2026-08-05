# Compute tag manager

`compute-tag-manager` reads exact Compute instance OCIDs from `--target-file`, validates their regions and types, then calls `GetInstance` and, during execution, `UpdateInstance`. It does not use OCI Search or require a compartment OCID.

## Dry-run

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --max-resources 100
```

## Execute

```bash
./bin/compute-tag-manager \
  --operation update \
  --target-file config/targets-compute.txt \
  --defined-tags-file config/defined-tags.txt \
  --max-resources 100 \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

Stopped instances can be tagged; terminating/terminated instances fail the preflight barrier. The update body contains tag maps only, so shape, metadata, agent configuration, availability configuration, and lifecycle are not modified. The authoritative GET maps are cloned and selected assignments are overlaid, preserving all unrelated defined and free-form tags.

Rollback uses `--operation rollback --rollback-file <apply-run/rollback.json>` and obtains its exact target set from that document.

See the [global README](../../README.md) for target syntax, IAM, reports, deletion, and guarded rollback.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
