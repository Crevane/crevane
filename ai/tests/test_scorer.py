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
