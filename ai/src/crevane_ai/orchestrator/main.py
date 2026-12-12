"""ai-orchestrator: the copilot API (FastAPI). The gateway exposes these as /api/v1/ai/* and strips the /api/v1 prefix.

POST /ai/chat      JSON  -> {answer, steps, tokens, outcome}
POST /ai/chat/stream  SSE  -> events: status (tool use), token (answer text), done
POST /ai/feedback  thumbs up/down on an answer (quality signal)
"""
from __future__ import annotations

import asyncio
import json
import logging
import os
import uuid
from contextlib import asynccontextmanager
from pathlib import Path

import httpx
from fastapi import Depends, FastAPI, HTTPException
from fastapi.responses import JSONResponse, StreamingResponse
from langchain_openai import ChatOpenAI
from opentelemetry import trace
from psycopg_pool import AsyncConnectionPool
from pydantic import BaseModel, Field

from crevane_ai.common.auth import Principal, current_principal
from crevane_ai.common.config import env, env_int
from crevane_ai.common.telemetry import instrument_app, setup_telemetry

from . import metrics as m
from .agent import AgentLimits, build_graph, run_agent
from .rag import KnowledgeBase
from .tools import build_tools

log = logging.getLogger("orchestrator")
VERSION = env("APP_VERSION", "dev")
shutdown_telemetry = setup_telemetry("ai-orchestrator", VERSION)
state: dict = {}


@asynccontextmanager
async def lifespan(_: FastAPI):
    pool = AsyncConnectionPool(env("AI_DATABASE_URL"), min_size=1, max_size=int(env("DB_MAX_CONNS", "5")), open=False)
    await pool.open()
    kb = KnowledgeBase(pool, Path(env("KB_DIR", "/app/kb")))
    await asyncio.to_thread(kb._embedder)  # load the embedding model before taking traffic
    await kb.init()
    state.update(
        pool=pool,
        kb=kb,
        api=httpx.AsyncClient(base_url=env("CRM_API_URL", "http://gateway.crevane"), timeout=httpx.Timeout(5.0, connect=2.0)),
        limits=AgentLimits(env_int("AGENT_MAX_STEPS", 6), env_int("AGENT_TOKEN_BUDGET", 12000), env_int("AGENT_MAX_INPUT_CHARS", 4000)),
        model=env("LLM_MODEL", "fast"),
        ready=True,
    )
    yield
    state["ready"] = False
    await state["api"].aclose()
    await pool.close()
    shutdown_telemetry()


app = FastAPI(title="crevane-ai-orchestrator", lifespan=lifespan)
instrument_app(app)


class ChatRequest(BaseModel):
    message: str = Field(min_length=1, max_length=8000)
    session_id: str = ""
    history: list[dict] = Field(default_factory=list, max_length=20)


class FeedbackRequest(BaseModel):
    session_id: str = ""
    rating: str = Field(pattern="^(up|down)$")


def _llm(principal: Principal, streaming: bool = False) -> ChatOpenAI:
    # One OpenAI-compatible endpoint (LiteLLM). `model` is an alias (fast/smart); the provider is chosen by gateway config.
    return ChatOpenAI(
        model=state["model"],
        base_url=env("LLM_BASE_URL", "http://litellm.crevane:4000"),
        api_key=env("LLM_API_KEY", "unset"),
        temperature=0,
        max_tokens=env_int("LLM_MAX_TOKENS", 600),
        timeout=env_int("LLM_TIMEOUT_S", 30),
        max_retries=1,
        streaming=streaming,
        extra_body={"user": f"{principal.tenant_id}"},  # LiteLLM attributes spend per tenant (bounded cardinality)
        default_headers={"x-litellm-tags": f"tenant:{principal.tenant_id}"},
    )


def _graph(principal: Principal):
    tools = build_tools(state["api"], state["kb"], principal.token)
    return build_graph(_llm(principal), tools, state["limits"])


@app.get("/healthz")
async def healthz() -> dict:
    return {"ok": True}


@app.get("/readyz")
async def readyz():
    if not state.get("ready"):
        raise HTTPException(503, "not ready")
    return {"ready": True}


@app.post("/ai/chat")
async def chat(req: ChatRequest, principal: Principal = Depends(current_principal)):
    session = req.session_id or uuid.uuid4().hex
    try:
        result = await run_agent(_graph(principal), req.message, req.history, state["limits"], session)
    except Exception:  # noqa: BLE001
        raise HTTPException(502, "The assistant is temporarily unavailable.") from None
    return {**result, "session_id": session}


def _sse(event: str, data: dict) -> str:
    return f"event: {event}\ndata: {json.dumps(data)}\n\n"


@app.post("/ai/chat/stream")
async def chat_stream(req: ChatRequest, principal: Principal = Depends(current_principal)):
    """Runs the agent, then streams the answer. Tool activity is sent as `status` events so the UI can show progress."""
    session = req.session_id or uuid.uuid4().hex
    span_ctx = trace.get_current_span().get_span_context()

    async def gen():
        yield _sse("status", {"text": "Thinking..."})
        task = asyncio.create_task(run_agent(_graph(principal), req.message, req.history, state["limits"], session))
        while not task.done():
            await asyncio.sleep(0.25)
            yield ": keepalive\n\n"
        try:
            result = task.result()
        except Exception:  # noqa: BLE001
            yield _sse("error", {"message": "The assistant is temporarily unavailable."})
            return
        for word in result["answer"].split(" "):
            yield _sse("token", {"text": word + " "})
            await asyncio.sleep(0.01)
        yield _sse("done", {"session_id": session, "steps": result["steps"], "tokens": result["tokens"], "outcome": result["outcome"],
                            "trace_id": format(span_ctx.trace_id, "032x")})

    return StreamingResponse(gen(), media_type="text/event-stream", headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"})


@app.post("/ai/feedback", status_code=204)
async def feedback(req: FeedbackRequest, principal: Principal = Depends(current_principal)):
    m.feedback.add(1, {"rating": req.rating})
    trace.get_current_span().set_attribute("feedback.rating", req.rating)


@app.exception_handler(Exception)
async def unhandled(_, exc: Exception):
    log.exception("unhandled error")
    return JSONResponse({"code": "internal", "message": "internal server error"}, status_code=500)
