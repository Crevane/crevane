import os

os.environ.setdefault("OTEL_SDK_DISABLED", "true")
os.environ.setdefault("JWT_SECRET", "test-secret")

import pytest
from pydantic import ValidationError

from crevane_ai.common.auth import service_token, verify
from crevane_ai.scorer.main import ScoreResult


@pytest.mark.parametrize("bad", [
    '{"score": 101, "status": "new"}', '{"score": -1, "status": "new"}', '{"score": 50, "status": "hacked"}',
    '{"score": "high", "status": "new"}', "not json", '{"status": "new"}',
])
def test_llm_output_is_validated(bad):
    with pytest.raises(ValidationError):
        ScoreResult.model_validate_json(bad)


def test_valid_output_accepted():
    r = ScoreResult.model_validate_json('{"score": 87, "status": "qualified", "reason": "ok"}')
    assert r.score == 87


def test_service_token_is_accepted_by_the_shared_verifier():
    p = verify(service_token("tenant-1", "ai-scorer"))
    assert p.tenant_id == "tenant-1" and p.role == "service"


def test_kafka_security_modes(monkeypatch):
    from crevane_ai.common.kafka_security import MSKTokenProvider, kafka_security_kwargs

    monkeypatch.delenv("KAFKA_SECURITY", raising=False)
    assert kafka_security_kwargs() == {}

    monkeypatch.setenv("KAFKA_SECURITY", "tls")
    assert kafka_security_kwargs()["security_protocol"] == "SSL"

    monkeypatch.setenv("KAFKA_SECURITY", "iam")
    monkeypatch.delenv("AWS_REGION", raising=False)
    monkeypatch.delenv("AWS_DEFAULT_REGION", raising=False)
    with pytest.raises(RuntimeError, match="AWS_REGION"):
        kafka_security_kwargs()
    monkeypatch.setenv("AWS_REGION", "ap-south-1")
    kw = kafka_security_kwargs()
    assert kw["security_protocol"] == "SASL_SSL" and kw["sasl_mechanism"] == "OAUTHBEARER"
    assert isinstance(kw["sasl_oauth_token_provider"], MSKTokenProvider)

    monkeypatch.setenv("KAFKA_SECURITY", "kerberos")
    with pytest.raises(RuntimeError, match="unknown KAFKA_SECURITY"):
        kafka_security_kwargs()


async def test_msk_token_is_signed_with_the_pod_credentials(monkeypatch):
    from crevane_ai.common.kafka_security import MSKTokenProvider

    monkeypatch.setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
    monkeypatch.setenv("AWS_SECRET_ACCESS_KEY", "secret")
    tok = await MSKTokenProvider("ap-south-1").token()
    assert tok and "." not in tok[:1]  # url-safe base64 of a presigned kafka-cluster:Connect URL, no padding
