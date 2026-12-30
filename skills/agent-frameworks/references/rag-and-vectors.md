---
name: rag-and-vectors
description: "Build Go-first pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings."
---

# Retrieval & Vector Search

Use native Gemini multimodal understanding (with implicit prefix caching per [google-genai](google-genai.md)) before adding chunking or vector infrastructure.

Add PostgreSQL `pgvector` ([docs](https://github.com/pgvector/pgvector)) or local DuckDB hybrid search when corpora exceed prompt budgets.

## Hybrid Retrieval (`pgvector` + FTS + RRF)

### Go (`pgx/v5` + `pgvector-go`, Primary)

- **Typed codecs**: Pair `jackc/pgx/v5/pgxpool` with `github.com/pgvector/pgvector-go/pgx` (`pgxvector.RegisterTypes` in `AfterConnect`) instead of raw string casts.
- **Indexes**: Add `HNSW (embedding vector_cosine_ops)` plus `GIN` on generated `tsvector`, returning `(source_id, updated_at)` per hit.
- **Sync tracking**: Track content hashes and tombstone revoked ACL chunks.

### ACL filtering, recall, and safety

- **Push ACL filters inside both CTEs**: Enforce `WHERE tenant_id = $1 AND ...` in both vector and lexical arms before Reciprocal Rank Fusion (RRF) scoring.
- **Preserve recall under selective filters**: Run `SET LOCAL hnsw.iterative_scan = strict_order;` inside the transaction.
- **Older `pgvector`**: Partition or partial-index per tenant when iterative scan is unavailable.
- **Delimit untrusted chunks**: Wrap retrieved passages in `<retrieved_chunk source_id="...">...</retrieved_chunk>` treated strictly as untrusted data.
- **Score recall separately**: Measure retrieval `Recall@k` and `MRR` independently from generation per [evaluation](evaluation.md).

### Python (`pgvector` + SQLAlchemy, Client Fallback)

- Install `pgvector`, map columns with `pgvector.sqlalchemy.Vector(dim)`, and register vector codecs on pool connect (`register_vector` / `register_vector_async`).

## Local Embedded Corpora (DuckDB)

- Load `vss` and `fts` extensions ([VSS](https://duckdb.org/docs/stable/core_extensions/vss), [FTS](https://duckdb.org/docs/stable/core_extensions/full_text_search)) for single-file hybrid search.
- Scan exact cosine on `< 100k` vectors, enabling persisted HNSW only in single-writer local tools.

## Gemini Embeddings (`google-genai`)

- Pass `RETRIEVAL_DOCUMENT` when indexing and `RETRIEVAL_QUERY` at query time, set `output_dimensionality` when reducing dimensions, and L2-normalize truncated vectors.
