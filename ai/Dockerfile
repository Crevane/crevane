# syntax=docker/dockerfile:1
# One image for all Python AI services; the command selects which one runs. docker build --build-arg EXTRAS=orchestrator,scorer .
FROM python:3.12-slim AS build
ARG EXTRAS=orchestrator,scorer
COPY --from=ghcr.io/astral-sh/uv:0.5 /uv /usr/local/bin/uv
WORKDIR /app
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
COPY pyproject.toml uv.lock README.md* ./
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --frozen --no-install-project --no-dev $(for e in $(echo $EXTRAS | tr ',' ' '); do printf -- '--extra %s ' $e; done)
COPY src ./src
RUN --mount=type=cache,target=/root/.cache/uv \
    uv sync --frozen --no-dev $(for e in $(echo $EXTRAS | tr ',' ' '); do printf -- '--extra %s ' $e; done)
# Pre-download the embedding model so pods start fast and need no internet at runtime.
ENV FASTEMBED_CACHE_PATH=/opt/models
RUN if echo "$EXTRAS" | grep -q orchestrator; then /app/.venv/bin/python -c "from fastembed import TextEmbedding; TextEmbedding('BAAI/bge-small-en-v1.5')"; fi

FROM python:3.12-slim
# Pull in OS security patches released after the base image was published (libc, openssl, ...). Without this a fixed CVE stays in the image
# until the upstream tag is rebuilt.
RUN apt-get update && apt-get upgrade -y --no-install-recommends && rm -rf /var/lib/apt/lists/* \
 && useradd --uid 65532 --no-create-home --shell /usr/sbin/nologin app
WORKDIR /app
COPY --from=build /app/.venv /app/.venv
COPY --from=build /app/src /app/src
COPY --from=build --chown=65532:65532 /opt/models /opt/models
COPY kb /app/kb
ENV PATH="/app/.venv/bin:$PATH" PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 FASTEMBED_CACHE_PATH=/opt/models KB_DIR=/app/kb
USER 65532:65532
EXPOSE 8080
CMD ["python", "-m", "crevane_ai.orchestrator"]
