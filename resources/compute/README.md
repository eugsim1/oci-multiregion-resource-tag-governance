# Compute tag manager

`compute-tag-manager` discovers OCI Compute instances with the Search type `instance`, filters them to the master/sibling compartment scope, then calls `GetInstance` and `UpdateInstance`.

## Dry-run

```bash
./bin/compute-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --include-regions eu-frankfurt-1,eu-amsterdam-1
```

## Execute

```bash
./bin/compute-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

Use `--operation delete` to remove only the manifest's selected tag keys. Use `--operation rollback --rollback-file <path>` to restore exact pre-operation defined and free-form tag maps. Stopped instances can be tagged; terminating/terminated instances fail the preflight barrier.

The update body contains tags only, so shape, metadata, agent configuration, availability configuration, and lifecycle are not modified. Existing unrelated tags are preserved by merging against the authoritative GET response.

See the [global README](../../README.md) for IAM, compartment semantics, execution controls, report formats, and rollback procedure.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
