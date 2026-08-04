# Architecture diagram

- `oci-architecture.drawio`: editable diagrams.net source.
- `oci-architecture.png`: rendered architecture for viewers that do not render Mermaid.
- The global [README](../../README.md) contains an inline Mermaid architecture view.
- The detailed component and sequence diagrams are in the [SDD](../SDD.md).

The diagram shows the operator/runner, both OCI authentication modes, home-region IAM scope resolution, per-region OCI Search, bounded Go workers, service-specific GET/update calls, and local audit/rollback output.

This independent diagram is not supported or endorsed by Oracle and may contain errors or inaccuracies. Use it at your own risk.
