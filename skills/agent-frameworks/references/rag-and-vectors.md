---
name: rag-and-vectors
description: "Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings."
---

# Retrieval & Vector Search

Use native Gemini multimodal understanding (with implicit prefix caching per [google-genai](google-genai.md)) before adding chunking or vector infrastructure.

Add Postgres `pgvector` ([docs](https://github.com/pgvector/pgvector)) or local DuckDB hybrid search when corpora exceed prompt budgets.

## Hybrid Retrieval (`pgvector` + FTS + RRF)

### Codecs and indexes

- **Bind typed vector codecs**: Install PyPI `pgvector` and map ORM columns with `pgvector.sqlalchemy.Vector(dim)` instead of raw string casts.
- **Register pool codecs**: Call `await register_vector(conn)` on asyncpg, `await register_vector_async(conn)` on async psycopg, or sync `register_vector(conn)`.
- **Indexes**: Add `HNSW (embedding vector_cosine_ops)` plus `GIN` on generated `tsvector` and return `(source_id, updated_at)` per hit.
- **Atomic re-indexing**: Track content hashes and tombstone revoked ACL chunks during updates.

### ACL filtering, recall, and safety

- **Push ACL filters inside both CTEs**: Enforce `WHERE tenant_id = $1 AND ...` in both vector and lexical arms before RRF scoring.
- **Preserve recall under selective filters**: Set `SET LOCAL hnsw.iterative_scan = strict_order;` inside the transaction.
- On older `pgvector`, partition or partial-index per tenant so filters do not truncate recall at `hnsw.ef_search`.
- **Delimit untrusted chunks**: Wrap passages in `<retrieved_chunk source_id="...">...</retrieved_chunk>` treated as untrusted data.
- **Score recall separately**: Measure retrieval recall independently from generation per [evaluation](evaluation.md).

## Local Embedded Corpora (DuckDB)

- **Single-file hybrid search**: Load `vss` and `fts` extensions ([VSS](https://duckdb.org/docs/stable/core_extensions/vss), [FTS](https://duckdb.org/docs/stable/core_extensions/full_text_search)).
- Enable `SET hnsw_enable_experimental_persistence = true` only for persisted HNSW indexes in single-writer tools, or scan exact cosine on `< 100k` vectors.

## Gemini Embeddings (`google-genai`)

- **Match `task_type` and dimensions**: Pass `task_type="RETRIEVAL_DOCUMENT"` when indexing and `"RETRIEVAL_QUERY"` at query time ([embeddings](https://aistudio.google.com/docs/embeddings)).
- **Multimodal and reduced dims**: Pick a multimodal model from the live catalog for unified corpora, set `output_dimensionality`, and L2-normalize reduced vectors.

## Go (`pgx/v5` + `pgvector-go`)

- Pair `pgx/v5` with `github.com/pgvector/pgvector-go/pgx` (`pgxvector.RegisterTypes`) and generate embeddings via `google.golang.org/genai`.
- Run the same ACL-filtered RRF SQL CTEs and `hnsw.iterative_scan` setting above.
