# Current Code Directory

## Local development path

The source tree used to prepare and verify this distribution is currently located at:

```text
C:\Users\root\Documents\Codex\2026-07-27\for\outputs\oci-multiregion-resource-tag-governance
```

This path identifies one local development workspace only. It is not required by the software, is not an OCI deployment path, and will normally be different after another user clones or extracts the repository. Commands and automation must resolve files relative to the repository root or use operator-supplied paths; they must not depend on this absolute directory.

The corresponding remote repository is:

```text
https://github.com/eugsim1/oci-multiregion-resource-tag-governance
```

## Security note

Do not place OCI configuration files, API signing keys, real target OCID lists, generated reports, or rollback snapshots in the repository. The included target files contain intentionally nonfunctional test OCIDs. Local operational target files and reports are excluded by `.gitignore`.

## Disclaimer

This directory record, repository, source code, examples, tests, diagrams, and documentation are independent personal work. They are not Oracle products, are not supported, certified, or endorsed by Oracle, and may contain errors or inaccuracies. Local paths, OCI regions, IAM policies, API behavior, resource types, limits, and operational requirements can differ between environments and can change over time.

Review the complete [DISCLAIMER.md](DISCLAIMER.md), validate the code and permissions in a non-production tenancy, perform a dry-run, inspect every planned OCID and tag change, and retain the apply-generated rollback document before executing any update.
