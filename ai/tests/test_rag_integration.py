"""Needs a pgvector database: AI_TEST_DATABASE_URL=postgresql://... pytest tests/test_rag_integration.py (skipped otherwise)."""
import os
from pathlib import Path

import pytest

pytestmark = pytest.mark.skipif(not os.getenv("AI_TEST_DATABASE_URL"), reason="AI_TEST_DATABASE_URL not set")

from psycopg_pool import AsyncConnectionPool

from crevane_ai.orchestrator.rag import KnowledgeBase

KB = Path(__file__).resolve().parents[1] / "kb"


@pytest.fixture
async def kb():
    pool = AsyncConnectionPool(os.environ["AI_TEST_DATABASE_URL"], min_size=1, max_size=2, open=False)
    await pool.open()
    async with pool.connection() as c:
        await c.execute("DROP TABLE IF EXISTS kb_chunks")
    k = KnowledgeBase(pool, KB)
    await k.init()
    yield k
    await pool.close()


@pytest.mark.parametrize("question,expected_source", [
    ("Who approves a discount above 15 percent?", "02-quotes-and-pricing.md"),
    ("What are the stage probabilities for forecasting?", "03-forecasting.md"),
    ("When is a lead considered qualified?", "00-lead-qualification.md"),
    ("How soon after a deal is won should onboarding start?", "04-customer-onboarding.md"),
])
async def test_retrieval_finds_the_right_document(kb, question, expected_source):
    hits = await kb.search(question, k=3)
    assert hits, "no results above the relevance threshold"
    assert expected_source in {h["source"] for h in hits[:2]}, [(h["source"], round(h["score"], 2)) for h in hits]


async def test_unrelated_query_returns_nothing(kb):
    assert await kb.search("recipe for chocolate lava cake with raspberries", k=3) == []


async def test_init_is_idempotent(kb):
    assert await kb.init() == 0
