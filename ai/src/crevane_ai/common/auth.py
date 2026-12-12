"""JWT handling compatible with the Go services (HS256, iss=crevane, claims: sub, tid, role)."""
from __future__ import annotations

import os
import time
from dataclasses import dataclass

import jwt
from fastapi import Header, HTTPException
from opentelemetry import trace


@dataclass(frozen=True)
class Principal:
    user_id: str
    tenant_id: str
    role: str
    token: str  # forwarded to downstream CRM APIs so authorisation stays enforced by those services


def _secret() -> str:
    s = os.getenv("JWT_SECRET", "")
    if not s:
        raise RuntimeError("JWT_SECRET is not set")
    return s


def verify(token: str) -> Principal:
    claims = jwt.decode(token, _secret(), algorithms=["HS256"], issuer="crevane", options={"require": ["exp", "sub"]})
    return Principal(claims["sub"], claims.get("tid", ""), claims.get("role", "member"), token)


async def current_principal(authorization: str | None = Header(default=None)) -> Principal:
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(401, "missing bearer token")
    try:
        p = verify(authorization.removeprefix("Bearer "))
    except jwt.PyJWTError:
        raise HTTPException(401, "invalid token") from None
    if not p.tenant_id:
        raise HTTPException(401, "invalid tenant")
    span = trace.get_current_span()
    span.set_attribute("enduser.id", p.user_id)
    span.set_attribute("tenant.id", p.tenant_id)
    return p


def service_token(tenant_id: str, subject: str, ttl: int = 300) -> str:
    """Short-lived token for machine-to-machine calls made on behalf of a tenant (e.g. the lead scorer)."""
    now = int(time.time())
    return jwt.encode({"sub": subject, "tid": tenant_id, "role": "service", "iss": "crevane", "iat": now, "exp": now + ttl}, _secret(), algorithm="HS256")
