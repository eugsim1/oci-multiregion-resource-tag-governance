# Network resource tag manager

`network-tag-manager` handles four Search/API resource types in one run:

| OCI Search type | Resource API |
|---|---|
| `vcn` | `GetVcn` / `UpdateVcn` |
| `subnet` | `GetSubnet` / `UpdateSubnet` |
| `securitylist` | `GetSecurityList` / `UpdateSecurityList` |
| `networksecuritygroup` | `GetNetworkSecurityGroup` / `UpdateNetworkSecurityGroup` |

## Dry-run and execute

```bash
./bin/network-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --include-regions eu-frankfurt-1

./bin/network-tag-manager \
  --operation update \
  --master-compartment 'ocid1.compartment.oc1..replace_me' \
  --tag-file config/tag-operation.example.yaml \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

The adapters send tag fields only. They do not change CIDRs, DNS labels, route tables, DHCP options, subnet access, security rules, NSG rules, IPv6 settings, or gateways. The rollback file contains a `resource_type` per entry so each state is routed to the correct API.

If any VCN, subnet, security list, or NSG GET fails, the shared preflight barrier prevents updates to all network resources in that run. Consider separate change windows if you need fault isolation between the four resource types.

See the [global README](../../README.md) for authentication, IAM, reports, scope, delete, and rollback examples.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
