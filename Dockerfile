# syntax=docker/dockerfile:1
# The provider's runtime image. Built for each platform by `make image` and the release
# workflow, then embedded into the Crossplane package (xpkg).

FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apis/ apis/
COPY cmd/ cmd/
COPY internal/ internal/
COPY LICENSE ./
COPY hack/third-party-licenses.sh hack/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X github.com/Nevana/provider-cloud-ipam/internal/version.Version=${VERSION}" \
    -o /out/provider ./cmd/provider && \
    mkdir -p /out/licenses && cp LICENSE /out/licenses/ && \
    GOOS=$TARGETOS GOARCH=$TARGETARCH hack/third-party-licenses.sh ./cmd/provider >/out/licenses/THIRD_PARTY_LICENSES

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/provider /usr/local/bin/provider
COPY --from=build /out/licenses /licenses
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/provider"]
