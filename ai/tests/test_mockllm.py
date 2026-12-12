import json

import pytest
from httpx import ASGITransport, AsyncClient

from crevane_ai.mockllm.app import Faults, app

TOOLS = [{"type": "function", "function": {"name": n, "parameters": {"type": "object", "properties": {}}}}
         for n in ("pipeline_summary", "search_accounts", "recent_activity", "list_deals", "search_knowledge")]


@pytest.fixture
async def client():
    from crevane_ai.mockllm import app as mod
    mod._faults = Faults()
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://t") as c:
        yield c


async def chat(c, messages, **kw):
    r = await c.post("/v1/chat/completions", json={"model": "mock-fast", "messages": messages, "tools": TOOLS, **kw})
    return r


async def test_question_triggers_tool_call_then_answer(client):
    r = (await chat(client, [{"role": "user", "content": "How is our pipeline looking?"}])).json()
    call = r["choices"][0]["message"]["tool_calls"][0]["function"]
    assert call["name"] == "pipeline_summary" and r["choices"][0]["finish_reason"] == "tool_calls"
    msgs = [{"role": "user", "content": "How is our pipeline looking?"}, r["choices"][0]["message"],
            {"role": "tool", "tool_call_id": "x", "content": "won: 2 deals"}]
    final = (await chat(client, msgs)).json()
    assert "won: 2 deals" in final["choices"][0]["message"]["content"]
    assert final["usage"]["total_tokens"] > 0


async def test_scoring_prompt_is_deterministic_json(client):
    msgs = [{"role": "system", "content": "SCORE_LEAD return json"}, {"role": "user", "content": "Ada, Lovelace Ltd"}]
    a = json.loads((await chat(client, msgs, tools=None)).json()["choices"][0]["message"]["content"])
    b = json.loads((await chat(client, msgs, tools=None)).json()["choices"][0]["message"]["content"])
    assert a == b and 0 <= a["score"] <= 100 and a["status"] in ("new", "qualified")


async def test_fault_injection_errors_and_runaway(client):
    await client.post("/admin/faults", json={"error_rate": 1.0, "error_code": 503})
    assert (await chat(client, [{"role": "user", "content": "hi"}])).status_code == 503
    await client.post("/admin/faults", json={"runaway_tools": True})
    m = (await chat(client, [{"role": "user", "content": "hi"}, {"role": "tool", "content": "x"}])).json()["choices"][0]["message"]
    assert m["tool_calls"], "runaway mode must keep requesting tools even after a tool result"


async def test_streaming_ends_with_done_and_usage(client):
    r = await client.post("/v1/chat/completions", json={"model": "mock-fast", "stream": True, "stream_options": {"include_usage": True},
                                                        "messages": [{"role": "user", "content": "hello there"}]})
    text = r.text
    assert text.rstrip().endswith("data: [DONE]") and '"usage"' in text
