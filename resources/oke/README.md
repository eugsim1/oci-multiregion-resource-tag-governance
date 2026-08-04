# OKE cluster tag manager

`oke-tag-manager` discovers OCI Kubernetes Engine clusters with Search type `clusterscluster`, then calls `GetCluster` and `UpdateCluster`.

## Dry-run and execute

```bash
./bin/oke-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml

./bin/oke-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

Only cluster-level tags are managed. Node pools, worker Compute instances, virtual nodes, and Kubernetes objects are outside this adapter. Use the Compute tool for worker-instance tags when appropriate and review OKE ownership conventions first.

OCI OKE updates are asynchronous. An `updated` CSV status means `UpdateCluster` accepted the request; this version does not poll the returned work request. Confirm completion in the OCI Console/API before starting dependent work.

The update does not change Kubernetes version, endpoints, networking, image policies, options, or cluster lifecycle. See the [global README](../../README.md) for scope, reports, IAM, delete, and exact rollback.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
