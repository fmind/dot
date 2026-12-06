---
name: rag-and-vectors
description: "Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings."
---

# Retrieval & Vector Search

Use native Gemini 4 multimodal understanding before adding chunking/vector infrastructure. Add Postgres `pgvector` or local DuckDB hybrid search when corpora exceed prompt budgets.

## Prefer Native Multimodal Before RAG

- **Skip unnecessary chunking**: Gemini 4 accepts PDFs, audio, video, Office (`.docx`, `.pptx`, `.xlsx`), and OpenDocument files natively inside 1M-token windows. Pair this with durable implicit prefix caching (`>= 4,096` tokens) when querying fixed document sets repeatedly ([google-genai](google-genai.md)).

## Hybrid Retrieval (`pgvector>=0.8.0` + PyPI `pgvector>=0.5.1` + FTS + RRF)

- **Bind typed vector codecs**: install PyPI `pgvector>=0.5.1` and map ORM columns with `pgvector.sqlalchemy.Vector(dim)` rather than raw string casts. Call `await register_vector(conn)` on pooled asyncpg connections (`await register_vector_async(conn)` on async psycopg pools, or sync `register_vector(conn)`).
- **Push ACL filters inside both CTEs with iterative scan**: enforce `WHERE tenant_id = $1 AND ...` in both vector and lexical arms before RRF scoring and set `SET LOCAL hnsw.iterative_scan = strict_order;` inside the transaction (`pgvector>=0.8.0`, or partition/partial-index per tenant on `<0.8`) so selective tenant filters do not truncate recall at `hnsw.ef_search`:
  ```sql
  SET LOCAL hnsw.iterative_scan = strict_order;
  WITH vec AS (
    SELECT id, row_number() OVER (ORDER BY embedding <=> $2::vector) AS r
    FROM chunks WHERE tenant_id = $1
    ORDER BY embedding <=> $2::vector LIMIT 40
  ),
  fts AS (
    SELECT id, row_number() OVER (ORDER BY ts_rank_cd(tsv, plainto_tsquery('english', $3)) DESC) AS r
    FROM chunks WHERE tenant_id = $1 AND tsv @@ plainto_tsquery('english', $3)
    ORDER BY ts_rank_cd(tsv, plainto_tsquery('english', $3)) DESC LIMIT 40
  )
  SELECT coalesce(vec.id, fts.id) AS id,
         coalesce(1.0 / (60 + vec.r), 0.0) + coalesce(1.0 / (60 + fts.r), 0.0) AS rrf_score
  FROM vec FULL OUTER JOIN fts ON vec.id = fts.id
  ORDER BY rrf_score DESC LIMIT 10;
  ```
- **Index & re-index atomically**: add `CREATE INDEX ... USING hnsw (embedding vector_cosine_ops)` plus `GIN` on generated `tsvector`. Track per-document content hashes to skip unchanged re-embeddings, tombstone or delete removed and access-revoked chunks alongside ACL metadata resyncs, and return `(source_id, updated_at)` provenance on every hit.
- **Delimit untrusted chunks & evaluate recall**: wrap retrieved passages in explicit data delimiters (e.g., `<retrieved_chunk source_id="...">...</retrieved_chunk>`) treated strictly as untrusted data, never instructions, to mitigate indirect prompt injection, and evaluate retrieval recall independently from generation ([evaluation](evaluation/GUIDE.md)).

## Local Embedded Corpora (`duckdb>=2.0`)

- **Single-file hybrid search**: `INSTALL vss; LOAD vss; INSTALL fts; LOAD fts;` (enable `SET hnsw_enable_experimental_persistence = true` only when persisting HNSW indexes on disk in single-writer local tools, or scan exact cosine similarity on `< 100k` vectors). No separate vector service required.

## Gemini Embeddings (`google-genai`)

- **Match `task_type` & reduced dimensions**: call `await client.aio.models.embed_content(model="gemini-embedding-001", contents=texts, config=types.EmbedContentConfig(output_dimensionality=768, task_type="RETRIEVAL_DOCUMENT"))` for text-only indexing and `"RETRIEVAL_QUERY"` at query time (`google-genai>=2.34,<3` compatible for `google-adk==2.15.1` projects). Use `gemini-embedding-2` on standalone `google-genai>=3.3.0` services (or a separate ingestion worker) for multimodal text/image/audio/video/document corpora in a unified 3072-d space. L2-normalize vectors when reducing dimensions cleanly before storage ([Gemini embeddings](https://aistudio.google.com/docs/embeddings)).

## Documentation

- [pgvector](https://github.com/pgvector/pgvector) · [pgvector Python](https://github.com/pgvector/pgvector-python) · [DuckDB VSS](https://duckdb.org/docs/stable/core_extensions/vss) · [DuckDB FTS](https://duckdb.org/docs/stable/core_extensions/full_text_search)
