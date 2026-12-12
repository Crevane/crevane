import os

import uvicorn

from crevane_ai.common.telemetry import instrument_app, setup_telemetry
from crevane_ai.mockllm.app import app

if __name__ == "__main__":
    shutdown = setup_telemetry("mock-llm", os.getenv("APP_VERSION", "dev"))
    instrument_app(app)
    try:
        uvicorn.run(app, host="0.0.0.0", port=int(os.getenv("PORT", "8080")), log_config=None)
    finally:
        shutdown()
