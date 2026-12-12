import os

import uvicorn

if __name__ == "__main__":
    uvicorn.run("crevane_ai.orchestrator.main:app", host="0.0.0.0", port=int(os.getenv("PORT", "8080")), log_config=None,
                timeout_graceful_shutdown=20)
