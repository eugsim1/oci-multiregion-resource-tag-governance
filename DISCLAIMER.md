# Disclaimer

This is an independent, personal example project. It is not an Oracle product, is not supported or endorsed by Oracle, and has not been reviewed by Oracle Support.

The code, examples, IAM policy statements, diagrams, and documentation may contain errors, omissions, or inaccuracies. Test with `--dry-run=true` in a non-production tenancy, review every generated CSV and rollback file, apply least-privilege IAM, and obtain your organization's approval before execution. OCI behavior, APIs, limits, and pricing can change. Users run, modify, and improve this software entirely at their own risk and remain responsible for security, backups, regulatory compliance, cost, and all changes made to their tenancy.

Selected tag-definition deletion and tag namespace cascade deletion are particularly destructive. Selected deletion permanently removes the chosen definitions and their assignments from resources across the tenancy while retaining the namespace. Cascade deletion removes the namespace, every definition it contains, and corresponding assignments. Both are asynchronous and irreversible. A resource tag rollback file cannot recreate a deleted namespace or tag definition.
