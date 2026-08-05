# Autonomous Database tag manager

`adb-tag-manager` reads exact Autonomous Database OCIDs from `--target-file` and calls `GetAutonomousDatabase` and `UpdateAutonomousDatabase` in each target's region. It does not use OCI Search or require a compartment OCID.

```bash
./bin/adb-tag-manager \
  --operation update \
  --target-file config/targets-adb.txt \
  --defined-tags-file config/defined-tags.txt
```

After reviewing the dry-run, execute with:

```bash
./bin/adb-tag-manager \
  --operation update \
  --target-file config/targets-adb.txt \
  --defined-tags-file config/defined-tags.txt \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

The request supplies complete merged tag maps only. It does not change ECPU/OCPU count, storage, autoscaling, workload type, license model, backup configuration, or lifecycle. Unrelated tags are preserved. A terminal/deleting database causes preflight failure and zero mutations for that run.

Rollback reads exact targets and historical maps from an ADB rollback document:

```bash
./bin/adb-tag-manager --operation rollback \
  --rollback-file reports/autonomous-database-TIMESTAMP/rollback.json
```

See the [global README](../../README.md) for authentication, IAM, target syntax, reports, deletion, and execution guards.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
