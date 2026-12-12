"""CRM tools for the agent. Each tool calls the same authenticated gateway API a human user would, with the
caller's own JWT: the agent can never see or do more than the user. Tool results are returned as compact text
and are treated as UNTRUSTED data (they can contain attacker-controlled strings such as account names).
"""
from __future__ import annotations

import json
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

import httpx
from opentelemetry import trace

from . import metrics as m
from .rag import KnowledgeBase

tracer = trace.get_tracer("crevane.agent.tools")
MAX_TOOL_OUTPUT = 1800  # characters; bounds prompt growth and the blast radius of injected content


@dataclass
class Tool:
    name: str
    description: str
    parameters: dict
    run: Callable[[dict], Awaitable[str]]

    def spec(self) -> dict:
        return {"type": "function", "function": {"name": self.name, "description": self.description, "parameters": self.parameters}}


def _money(cents: int) -> str:
    return f"${cents / 100:,.2f}"


def build_tools(api: httpx.AsyncClient, kb: KnowledgeBase, token: str) -> dict[str, Tool]:
    headers = {"Authorization": f"Bearer {token}"}

    async def get(path: str, **params) -> dict:
        r = await api.get(path, headers=headers, params={k: v for k, v in params.items() if v not in (None, "")})
        r.raise_for_status()
        return r.json()

    async def pipeline_summary(_: dict) -> str:
        d = await get("/api/v1/pipeline/summary")
        rows = [f"{s['stage']}: {s['count']} deals, {_money(s['amount_cents'])}" for s in d.get("stages", [])]
        return "Pipeline by stage:\n" + ("\n".join(rows) if rows else "no deals yet")

    async def search_accounts(a: dict) -> str:
        d = await get("/api/v1/accounts", q=a.get("query", ""), limit=5)
        rows = [f"- {x['name']} (industry: {x['industry'] or 'n/a'}, size: {x['size']}, id: {x['id']})" for x in d["items"]]
        return "Accounts:\n" + ("\n".join(rows) if rows else "no matching accounts")

    async def list_deals(a: dict) -> str:
        d = await get("/api/v1/deals", stage=a.get("stage", ""), limit=8)
        rows = [f"- {x['name']}: {_money(x['amount_cents'])}, stage {x['stage']}" for x in d["items"]]
        return "Deals:\n" + ("\n".join(rows) if rows else "no matching deals")

    async def recent_activity(_: dict) -> str:
        d = await get("/api/v1/activities", limit=8)
        rows = [f"- {x['occurred_at'][:16]} {x['summary']}" for x in d["items"]]
        return "Recent activity:\n" + ("\n".join(rows) if rows else "no recent activity")

    async def search_knowledge(a: dict) -> str:
        hits = await kb.search(a.get("query", ""), k=3)
        if not hits:
            return "No relevant guidance found in the knowledge base."
        return "Knowledge base excerpts:\n" + "\n".join(f"- [{h['heading']}] {h['content']}" for h in hits)

    q = {"type": "object", "properties": {"query": {"type": "string"}}, "required": ["query"]}
    none = {"type": "object", "properties": {}}
    tools = [
        Tool("pipeline_summary", "Totals of deals and value per pipeline stage.", none, pipeline_summary),
        Tool("search_accounts", "Find customer accounts by name.", q, search_accounts),
        Tool("list_deals", "List deals, optionally filtered by stage (prospecting, qualification, proposal, negotiation, won, lost).",
             {"type": "object", "properties": {"stage": {"type": "string"}}}, list_deals),
        Tool("recent_activity", "Most recent CRM events (deals created/moved, leads, accounts).", none, recent_activity),
        Tool("search_knowledge", "Search the sales playbook / process guidelines.", q, search_knowledge),
    ]
    return {t.name: t for t in tools}


async def execute(tool: Tool | None, name: str, args: dict, allowed: set[str]) -> str:
    """Run a tool with validation, timing and error containment. Never raises: failures become tool messages so the agent can adapt."""
    with tracer.start_as_current_span(f"tool {name}", attributes={"gen_ai.tool.name": name, "gen_ai.operation.name": "execute_tool"}) as span:
        t0 = time.perf_counter()
        result = "ok"
        try:
            if tool is None or name not in allowed:
                result = "denied"
                return f"Error: unknown or unavailable tool '{name}'."
            out = await tool.run(args if isinstance(args, dict) else {})
            return out[:MAX_TOOL_OUTPUT]
        except httpx.HTTPStatusError as e:
            result = "error"
            span.record_exception(e)
            return f"Error: the CRM API returned {e.response.status_code}."
        except Exception as e:  # noqa: BLE001 - containment is the point
            result = "error"
            span.record_exception(e)
            span.set_status(trace.Status(trace.StatusCode.ERROR, str(e)))
            return "Error: the tool failed. Try a different approach or answer with what you know."
        finally:
            span.set_attribute("tool.result", result)
            m.tool_calls.add(1, {"tool": name if tool else "unknown", "result": result})
            m.tool_duration.record(time.perf_counter() - t0, {"tool": name if tool else "unknown"})
