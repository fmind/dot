# syntax=docker/dockerfile:1
# check=error=true
# Docs: https://docs.docker.com/reference/dockerfile/
# Pin base image tags to @sha256: digests during bootstrap via `docker buildx imagetools inspect <image>:<tag>`.
FROM --platform=$BUILDPLATFORM golang:1-trixie AS build
ENV GOTOOLCHAIN=local
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN --mount=type=bind,target=. \
  --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/<slug> ./cmd/<slug>

FROM gcr.io/distroless/static-debian13:nonroot AS runner
ENV ENVIRONMENT=production
ENV HOST=0.0.0.0
COPY --from=build /out/<slug> /<slug>
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/<slug>"]
