# Changelog

## 1.1.0

- Add guarded `namespace-manager --operation delete-tags` support for retiring and bulk-deleting selected tag definitions while preserving their namespace and unlisted definitions.
- Add a dedicated one-namespace deletion manifest, asynchronous OCI work-request reporting, lifecycle polling, and dry-run/idempotency safeguards.
- Document create, reconcile, assignment update, assignment removal, rollback, selected-definition deletion, cascade deletion, verification, and IAM requirements.
- Add release automation and the sanitized project location record.

## 1.0.0

- Provide guarded multi-region resource tag update, deletion, rollback, and namespace management for Compute, Autonomous Database, networking, and OKE resources.
