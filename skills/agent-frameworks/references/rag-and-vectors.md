---
name: rag-and-vectors
description: "Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings."
---

# Retrieval & Vector Search

Use native Gemini multimodal understanding before adding chunking or vector infrastructure.

Add Postgres `pgvector` or local DuckDB hybrid search when corpora exceed prompt budgets.

## Prefer Native Multimodal Before RAG

- **Skip unnecessary chunking**: Modern Gemini models accept PDFs, audio, video, Office (`.docx`, `.pptx`, `.xlsx`), and OpenDocument files natively inside long context windows.
- **Pair with implicit caching**: Use durable implicit prefix caching when querying fixed document sets repeatedly ([google-genai](google-genai.md)).

## Hybrid Retrieval (`pgvector` + FTS + RRF)

### Codecs and indexes

- **Bind typed vector codecs**: Install PyPI `pgvector` and map ORM columns with `pgvector.sqlalchemy.Vector(dim)` rather than raw string casts.
- **Register pool codecs**: Call `await register_vector(conn)` on asyncpg pools, `await register_vector_async(conn)` on async psycopg pools, or sync `register_vector(conn)`.
- **Index and re-index atomically**: Add `CREATE INDEX ... USING hnsw (embedding vector_cosine_ops)` plus `GIN` on generated `tsvector`.
- Track content hashes, tombstone revoked ACL chunks, and return `(source_id, updated_at)` on every hit.

### ACL filtering, recall, and safety

- **Push ACL filters inside both CTEs**: Enforce `WHERE tenant_id = $1 AND ...` in both vector and lexical arms before RRF scoring.
- **Keep recall intact under selective filters**: Set `SET LOCAL hnsw.iterative_scan = strict_order;` inside the transaction.
- On older `pgvector`, partition or partial-index per tenant so filters do not truncate recall at `hnsw.ef_search`.
- **Delimit untrusted chunks and evaluate recall**: Wrap passages in `<retrieved_chunk source_id="...">...</retrieved_chunk>` treated as untrusted data. Score retrieval recall separately from generation ([evaluation](evaluation/GUIDE.md)).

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

## Local Embedded Corpora (DuckDB)

- **Single-file hybrid search**: Enable `SET hnsw_enable_experimental_persistence = true` only for persisted HNSW indexes in single-writer tools, or scan exact cosine on `< 100k` vectors.

```sql
INSTALL vss; LOAD vss;
INSTALL fts; LOAD fts;
```

## Gemini Embeddings (`google-genai`)

- **Match `task_type` and dimensions**: Pass `"RETRIEVAL_DOCUMENT"` when indexing text and `"RETRIEVAL_QUERY"` at query time.
- **Multimodal embeddings**: Pick a multimodal embedding model from the live catalog for unified corpora, and L2-normalize vectors when reducing dimensions.

```python
res = await client.aio.models.embed_content(
    model="<embedding-model>",
    contents=texts,
    config=types.EmbedContentConfig(
        output_dimensionality=768,
        task_type="RETRIEVAL_DOCUMENT",
    ),
)
```

## Go (`pgx/v5` + `pgvector-go`)

- Pair `pgx/v5` with `github.com/pgvector/pgvector-go/pgx` (`pgxvector.RegisterTypes`) and generate embeddings via `google.golang.org/genai`.
- Run the same ACL-filtered RRF SQL CTEs and `hnsw.iterative_scan` settings above.

## Documentation

- [pgvector](https://github.com/pgvector/pgvector)
- [pgvector Python](https://github.com/pgvector/pgvector-python)
- [DuckDB VSS](https://duckdb.org/docs/stable/core_extensions/vss)
- [DuckDB FTS](https://duckdb.org/docs/stable/core_extensions/full_text_search)
- [Gemini embeddings](https://aistudio.google.com/docs/embeddings)
