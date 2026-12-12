"""Retrieval over the knowledge base: pgvector (cosine) with a small local embedding model (BAAI/bge-small-en-v1.5, 384-d).

Chunks are embedded once at startup (idempotent: content hash). Retrieval is instrumented with spans and metrics so
retrieval quality and latency are observable, not just LLM calls.
"""
from __future__ import annotations

import hashlib
import logging
import re
import time
from pathlib import Path

from opentelemetry import metrics, trace
from psycopg_pool import AsyncConnectionPool

log = logging.getLogger("rag")
tracer = trace.get_tracer("crevane.rag")
meter = metrics.get_meter("crevane.rag")
_retrieval_latency = meter.create_histogram("crevane.rag.retrieval_duration", unit="s", description="Embed + vector search time")
_retrieval_score = meter.create_histogram("crevane.rag.top_score", description="Cosine similarity of the best chunk (low = poor retrieval)",
                                          explicit_bucket_boundaries_advisory=[0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9])
_retrieval_empty = meter.create_counter("crevane.rag.no_results", description="Queries with no chunk above the relevance threshold")

MODEL_NAME = "BAAI/bge-small-en-v1.5"
DIM = 384
MIN_SCORE = 0.45

SCHEMA = f"""
CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS kb_chunks (
    id         bigserial PRIMARY KEY,
    source     text NOT NULL,
    heading    text NOT NULL,
    content    text NOT NULL,
    content_sha text NOT NULL UNIQUE,
    embedding  vector({DIM}) NOT NULL
);
CREATE INDEX IF NOT EXISTS kb_chunks_embedding_idx ON kb_chunks USING hnsw (embedding vector_cosine_ops);
"""


def chunk_markdown(path: Path) -> list[tuple[str, str]]:
    """Split by paragraph, keeping the document title as context for every chunk."""
    text = path.read_text()
    title = re.match(r"#\s+(.*)", text).group(1) if text.startswith("#") else path.stem
    body = text.split("\n", 1)[1] if text.startswith("#") else text
    return [(title, p.strip()) for p in re.split(r"\n\s*\n", body) if len(p.strip()) > 40]


class KnowledgeBase:
    def __init__(self, pool: AsyncConnectionPool, kb_dir: Path):
        self.pool, self.kb_dir = pool, kb_dir
        self._model = None

    def _embedder(self):
        if self._model is None:
            from fastembed import TextEmbedding

            self._model = TextEmbedding(MODEL_NAME)
        return self._model

    def embed(self, texts: list[str]) -> list[list[float]]:
        return [v.tolist() for v in self._embedder().embed(texts)]

    async def init(self) -> int:
        async with self.pool.connection() as conn:
            await conn.execute(SCHEMA)
            added = 0
            for f in sorted(self.kb_dir.glob("*.md")):
                for heading, content in chunk_markdown(f):
                    sha = hashlib.sha256(f"{f.name}|{content}".encode()).hexdigest()
                    exists = await (await conn.execute("SELECT 1 FROM kb_chunks WHERE content_sha=%s", (sha,))).fetchone()
                    if exists:
                        continue
                    vec = self.embed([f"{heading}: {content}"])[0]
                    await conn.execute("INSERT INTO kb_chunks (source, heading, content, content_sha, embedding) VALUES (%s,%s,%s,%s,%s::vector)",
                                       (f.name, heading, content, sha, str(vec)))
                    added += 1
        log.info("knowledge base ready", extra={"fields": {"new_chunks": added}})
        return added

    async def search(self, query: str, k: int = 3) -> list[dict]:
        t0 = time.perf_counter()
        with tracer.start_as_current_span("rag.retrieve") as span:
            span.set_attribute("rag.k", k)
            span.set_attribute("rag.query_chars", len(query))
            vec = self.embed([query])[0]
            async with self.pool.connection() as conn:
                rows = await (await conn.execute(
                    "SELECT source, heading, content, 1 - (embedding <=> %s::vector) AS score FROM kb_chunks ORDER BY embedding <=> %s::vector LIMIT %s",
                    (str(vec), str(vec), k))).fetchall()
            hits = [{"source": r[0], "heading": r[1], "content": r[2], "score": float(r[3])} for r in rows if float(r[3]) >= MIN_SCORE]
            top = float(rows[0][3]) if rows else 0.0
            span.set_attribute("rag.results", len(hits))
            span.set_attribute("rag.top_score", top)
            _retrieval_score.record(top)
            if not hits:
                _retrieval_empty.add(1)
            _retrieval_latency.record(time.perf_counter() - t0)
            return hits
