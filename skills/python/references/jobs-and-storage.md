---
name: jobs-and-storage
description: "Configure Python Postgres queues, Procrastinate, Cloud Tasks, and obstore object storage."
---

# Background Jobs and Object Storage

Durable async job execution, transactional outboxes, and object storage I/O.

[database](database.md) owns relational pools and migrations, and [cloud-run](../../gcloud/references/cloud-run/GUIDE.md) owns serverless deployment.

## Background Jobs

### Postgres queues and workers

- **Simple `SKIP LOCKED` loop**: Poll with `SELECT ... FOR UPDATE SKIP LOCKED` over `psycopg` in the same DB transaction as business state.
- **Graceful draining**: Drain in-flight work under a bounded semaphore on `SIGTERM`.
- **Managed Postgres task worker**: Prefer org-maintained `procrastinate` (`procrastinate.contrib.alembic`, `lock_mode="mutex"`, and `tzinfo` periodic schedules) when retries and schedules outgrow a simple loop.
- **Avoid rejected wrappers**: Check [library-floor](craft/references/library-floor.md) before adding queue dependencies.

### GCP serverless queues and batch

- **Cloud Tasks push handlers**: Enqueue HTTP work via `google-cloud-tasks` with bounded retries and verify `POST /tasks/<job>` with [Cloud Tasks OIDC](security-and-auth.md).
- **Idempotency and deadlines**: Keep handlers idempotent on `X-CloudTasks-TaskName`, cap retry deadlines, and alert on terminal failures.
- **Batch and scheduled runs**: Use [Cloud Run Jobs](../../gcloud/references/cloud-run/references/deployment.md#batch-jobs-and-schedules) with Cloud Scheduler for migrations or long batch jobs.

## Object Storage I/O

### Streaming and bucket administration

- **Async blob and Arrow streaming**: Use `obstore` (zero runtime deps, Rust wheel) under Workload Identity or ADC instead of buffering on container disks.
- **GCS admin and signed URLs**: Add `google-cloud-storage` only for V4 signed URLs, GCS lifecycle rules, or IAM operations.

## Documentation

- [Procrastinate](https://procrastinate.readthedocs.io/)
- [obstore](https://developmentseed.org/obstore/latest/)
- [Cloud Storage Python](https://docs.cloud.google.com/python/docs/reference/storage/latest)
- [Cloud Tasks HTTP targets](https://docs.cloud.google.com/tasks/docs/creating-http-target-tasks)
- Companion guide: [database](database.md)
- Companion guide: [security-and-auth](security-and-auth.md)
