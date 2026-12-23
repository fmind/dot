# syntax=docker/dockerfile:1
# check=error=true
# Docs: https://docs.docker.com/reference/dockerfile/
# The directive above fails every build on a build-check violation (https://docs.docker.com/build/checks/);
# `docker buildx build --check .` lints without building but needs Buildx 0.15+; distro Buildx 0.13 lacks it.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS build
ENV UV_COMPILE_BYTECODE=1
ENV UV_LINK_MODE=copy
ENV UV_PYTHON_INSTALL_DIR=/python
ENV UV_PYTHON_PREFERENCE=only-managed
WORKDIR /app
COPY --from=ghcr.io/astral-sh/uv:0.14.0@sha256:63f073253f2826c7776cfd6072c08003422c4ada0ed87c7edc734ad2358f2c7f /uv /bin/
# Install pinned standalone Python and strip vendored pip/setuptools, headers, and docs (~18 MiB + CVE removal).
RUN --mount=type=cache,target=/root/.cache/uv \
  uv python install 3.15.3 \
  && rm -rf /python/*/lib/python*/site-packages /python/*/lib/python*/ensurepip /python/*/include /python/*/share
# Fail closed if .python-version drifts instead of downloading an unstripped interpreter.
ENV UV_PYTHON_DOWNLOADS=never
RUN --mount=type=cache,target=/root/.cache/uv \
  --mount=type=bind,source=.python-version,target=.python-version \
  --mount=type=bind,source=uv.lock,target=uv.lock \
  --mount=type=bind,source=pyproject.toml,target=pyproject.toml \
  uv sync --locked --no-install-project --no-dev
COPY . /app
RUN --mount=type=cache,target=/root/.cache/uv \
  uv sync --locked --no-dev --no-editable

# Distroless cc-debian13 (not base-debian13) provides libgcc_s.so.1 required by uv standalone Python plus CA certs and UID 65532.
FROM gcr.io/distroless/cc-debian13:nonroot@sha256:29ee70762214fe8190cea04ef1c0a84a8365879e047ce8f911ae5a5ab2355fa2
ENV PYTHONDONTWRITEBYTECODE=1
ENV PYTHONUNBUFFERED=1
ENV HOST=0.0.0.0
WORKDIR /app
# Root-owned: the runtime user can read and execute the interpreter and venv but never rewrite them.
COPY --from=build /python /python
COPY --from=build /app/.venv /app/.venv
USER 65532:65532
ENV PATH="/app/.venv/bin:$PATH"
ENTRYPOINT ["<slug>"]
