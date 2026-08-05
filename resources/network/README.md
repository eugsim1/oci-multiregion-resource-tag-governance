# Network resource tag manager

`network-tag-manager` routes every exact `--target-file` OCID to its matching regional API:

| Target type | Resource API |
|---|---|
| `vcn` | `GetVcn` / `UpdateVcn` |
| `subnet` | `GetSubnet` / `UpdateSubnet` |
| `securitylist` | `GetSecurityList` / `UpdateSecurityList` |
| `networksecuritygroup` | `GetNetworkSecurityGroup` / `UpdateNetworkSecurityGroup` |

It does not use OCI Search or require a compartment OCID.

```bash
./bin/network-tag-manager \
  --operation update \
  --target-file config/targets-network.txt \
  --defined-tags-file config/defined-tags.txt

./bin/network-tag-manager \
  --operation update \
  --target-file config/targets-network.txt \
  --defined-tags-file config/defined-tags.txt \
  --dry-run=false --execute \
  --confirm-tenancy 'ocid1.tenancy.oc1..replace_me'
```

The adapters send complete merged tag fields only. They do not change CIDRs, DNS labels, route tables, DHCP options, subnet access, security rules, NSG rules, IPv6 settings, or gateways. The rollback state retains `resource_type`, so every target returns to the correct API.

If any target GET fails, the shared preflight barrier prevents updates to all network targets in that run. Consider separate target files/change windows for fault isolation between resource types.

See the [global README](../../README.md) for authentication, IAM, target syntax, reports, deletion, and rollback.

This is independent personal code, not supported or endorsed by Oracle. It may contain errors or inaccuracies; use it at your own risk.
