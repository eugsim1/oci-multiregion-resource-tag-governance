# OKE cluster tag manager

`oke-tag-manager` reads exact OKE cluster OCIDs from `--target-file`, maps the `cluster` OCID type to the internal `clusterscluster` type, and calls `GetCluster` and `UpdateCluster`. It does not use OCI Search or require a compartment OCID.

```bash
./bin/oke-tag-manager \
  --operation update \
  --target-file config/targets-oke.txt \
  --defined-tags-file config/defined-tags.txt

./bin/oke-tag-manager \
  --operation update \
  --target-file config/targets-oke.txt \
  --defined-tags-file config/defined-tags.txt \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

Only cluster-level tags are managed. Node pools, worker Compute instances, virtual nodes, and Kubernetes objects are outside this adapter. Use the Compute tool for worker-instance tags when appropriate.

OCI OKE updates are asynchronous. An `updated` status means `UpdateCluster` accepted the request; this version does not poll the work request. The update sends tag maps only and preserves unrelated tags.

See the [global README](../../README.md) for target syntax, reports, IAM, deletion, and exact rollback.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
