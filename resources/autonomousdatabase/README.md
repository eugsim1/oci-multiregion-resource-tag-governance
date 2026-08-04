# Autonomous Database tag manager

`adb-tag-manager` discovers Search type `autonomousdatabase`, filters to the requested master/sibling compartment scope, then calls `GetAutonomousDatabase` and `UpdateAutonomousDatabase` in each resource region.

## Dry-run

```bash
./bin/adb-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --include-regions eu-frankfurt-1
```

## Execute or delete selected tag assignments

```bash
./bin/adb-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'

./bin/adb-tag-manager \
  --operation delete \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml
```

The update request supplies tag maps only. It does not change ECPU/OCPU count, storage, autoscaling, workload type, license model, backup configuration, or lifecycle. Unrelated tags are preserved. Terminal/deleting databases cause a preflight failure and no database is mutated in that run.

Rollback uses the same binary and a rollback document from an ADB run:

```bash
./bin/adb-tag-manager --operation rollback \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --rollback-file reports/autonomous-database-TIMESTAMP/rollback.json
```

See the [global README](../../README.md) for authentication, IAM, reports, scope, and guarded execution.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
