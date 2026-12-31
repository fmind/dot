---
name: rag-and-vectors
description: "Choose GCP Agent Search/Retrieval or pgvector/DuckDB hybrid RAG with tenant ACLs and Gemini embeddings."
---

# Retrieval & Vector Search

Use native Gemini multimodal understanding (with implicit prefix caching per [google-genai](google-genai.md)) before adding chunking or vector infrastructure.

When corpora exceed prompt budgets, prefer low-idle Google managed retrieval on **GCP Agent Platform**, falling back to PostgreSQL `pgvector` ([docs](https://github.com/pgvector/pgvector)) or local DuckDB for strict SQL tenant ACLs, offline corpora, or non-GCP stacks.

## Google managed retrieval (GCP first)

- **Agent Search (primary managed RAG)**: Default to **Agent Search** (formerly Vertex AI Search) for document and site grounding on GCP with ADC, using pay-as-you-go pricing (zero idle compute floor) and verifying live rates per [finops](../../estimate/references/finops.md).
- **Agent Retrieval (managed vectors)**: Use **Agent Retrieval** (formerly Vector Search 2.0) on its _Usage-based_ tier for managed JSON collections, hybrid search, and `VertexRanker` without provisioning shards.
- **Gemini API File Search (Developer API opt-in)**: Use File Search only when Developer API is explicitly requested per [google-genai](google-genai.md) (free storage and query embeddings, index-time token billing, cannot pair with Google Search grounding or URL Context in one call).
- **Avoid always-on idle floors**: Skip default **Vertex AI RAG Engine** `RagManagedDb` (it provisions an always-on **Spanner Enterprise** instance billed until purged via `Unprovisioned`) and legacy **Vector Search 1.0** (24/7 node-hour minimums).
- **RAG Engine fallback**: Pick `RagManagedVertexVectorSearch` instead of `RagManagedDb` whenever RAG Engine is required.

## Hybrid retrieval (`pgvector` + FTS + RRF)

### Go (`pgx/v5` + `pgvector-go`, primary)

- **Typed codecs**: Pair `jackc/pgx/v5/pgxpool` with `github.com/pgvector/pgvector-go/pgx` (`pgxvector.RegisterTypes` in `AfterConnect`) instead of raw string casts.
- **Indexes**: Add `HNSW (embedding vector_cosine_ops)` plus `GIN` on generated `tsvector`, returning `(source_id, updated_at)` per hit.
- **Sync tracking**: Track content hashes and tombstone revoked ACL chunks.

### ACL filtering, recall, and safety

- **Push ACL filters inside both CTEs**: Enforce `WHERE tenant_id = $1 AND ...` in both vector and lexical arms before Reciprocal Rank Fusion (RRF) scoring.
- **Preserve recall under selective filters**: Run `SET LOCAL hnsw.iterative_scan = strict_order;` inside the transaction.
- **Older `pgvector`**: Partition or partial-index per tenant when iterative scan is unavailable.
- **Delimit untrusted chunks**: Wrap retrieved passages in `<retrieved_chunk source_id="...">...</retrieved_chunk>` treated strictly as untrusted data.
- **Score recall separately**: Measure retrieval `Recall@k` and `MRR` independently from generation per [evaluation](evaluation.md).

### Python (`pgvector` + SQLAlchemy, client fallback)

- Install `pgvector`, map columns with `pgvector.sqlalchemy.Vector(dim)`, and register vector codecs on pool connect (`register_vector` / `register_vector_async`).

## Local embedded corpora (DuckDB)

- Load `vss` and `fts` extensions ([VSS](https://duckdb.org/docs/stable/core_extensions/vss), [FTS](https://duckdb.org/docs/stable/core_extensions/full_text_search)) for single-file hybrid search.
- Scan exact cosine on `< 100k` vectors, enabling persisted HNSW only in single-writer local tools.

## Gemini embeddings (`google-genai`)

- Pass `RETRIEVAL_DOCUMENT` when indexing and `RETRIEVAL_QUERY` at query time, set `output_dimensionality` when reducing dimensions, and L2-normalize truncated vectors.
