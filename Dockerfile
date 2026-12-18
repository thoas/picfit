# syntax=docker/dockerfile:1

FROM golang:1.27-trixie AS builder
LABEL stage=builder

# libvips >= 8.16 is required by github.com/cshum/vipsgen/vips816.
# The apt cache is kept between builds instead of being deleted.
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    --mount=type=cache,target=/var/lib/apt,sharing=locked \
    rm -f /etc/apt/apt.conf.d/docker-clean \
    && apt-get update \
    && apt-get install -y --no-install-recommends libvips-dev

WORKDIR /go/src/github.com/thoas/picfit

# Dependencies get their own layer, rebuilt only when go.mod or go.sum change
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# The git metadata is part of the context, the Makefile reads it.
# The build cache makes a rebuild after a source change incremental.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make docker-build-static && mv bin/picfit /picfit

###

FROM debian:trixie-slim

# libheif plugins: aomenc writes avif, dav1d reads avif, libde265 reads heic
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        gifsicle \
        libheif-plugin-aomenc \
        libheif-plugin-dav1d \
        libheif-plugin-libde265 \
        libvips42t64 \
    && rm -rf /var/lib/apt/lists/*

# Limits glibc malloc arenas, libvips threads otherwise fragment the memory
ENV MALLOC_ARENA_MAX=2
# Disables the libvips loaders not designed for untrusted input (magick, pdf, openslide...)
ENV VIPS_BLOCK_UNTRUSTED=1

COPY --from=builder /picfit /picfit

EXPOSE 3001

CMD ["/picfit"]
