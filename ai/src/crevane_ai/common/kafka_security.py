"""Kafka connection security for aiokafka, selected by KAFKA_SECURITY (same values as the Go services).

plaintext (default) keeps the local Redpanda working. iam is TLS + SASL/OAUTHBEARER with a short-lived token signed by
the pod's AWS identity (IRSA on EKS); this is how Amazon MSK IAM authentication works for non-Java clients.
"""
from __future__ import annotations

import asyncio
import os
import ssl
from typing import Any

from aiokafka.abc import AbstractTokenProvider


class MSKTokenProvider(AbstractTokenProvider):
    def __init__(self, region: str) -> None:
        self.region = region

    async def token(self) -> str:
        # Signing reads AWS credentials (possibly refreshing them over the network), so keep it off the event loop.
        return await asyncio.get_running_loop().run_in_executor(None, self._generate)

    def _generate(self) -> str:
        from aws_msk_iam_sasl_signer import MSKAuthTokenProvider

        token, _expiry_ms = MSKAuthTokenProvider.generate_auth_token(self.region)
        return token


def _ssl_context() -> ssl.SSLContext:
    # System roots cover MSK's public CA; KAFKA_TLS_CA_FILE adds a private CA.
    return ssl.create_default_context(cafile=os.environ.get("KAFKA_TLS_CA_FILE") or None)


def kafka_security_kwargs() -> dict[str, Any]:
    mode = os.environ.get("KAFKA_SECURITY", "").strip().lower()
    if mode in ("", "plaintext"):
        return {}
    if mode == "tls":
        return {"security_protocol": "SSL", "ssl_context": _ssl_context()}
    if mode == "iam":
        region = os.environ.get("AWS_REGION") or os.environ.get("AWS_DEFAULT_REGION")
        if not region:
            raise RuntimeError("KAFKA_SECURITY=iam needs AWS_REGION")
        return {
            "security_protocol": "SASL_SSL",
            "sasl_mechanism": "OAUTHBEARER",
            "sasl_oauth_token_provider": MSKTokenProvider(region),
            "ssl_context": _ssl_context(),
        }
    raise RuntimeError(f"unknown KAFKA_SECURITY {mode!r} (want plaintext, tls or iam)")
