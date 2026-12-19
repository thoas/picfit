# syntax=docker/dockerfile:1

# libvips is built from source: Debian trixie ships libvips 8.16, whose PNG
# encoding is 1.7 times slower than 8.18. It quantizes GIF colors with
# quantizr, about 3 times faster than libimagequant.
FROM debian:trixie AS vips
LABEL stage=builder

ARG VIPS_VERSION=8.18.8
ARG VIPS_SHA256=7871fc98498d90879d866b7de46cb52209dc859de7662dd6f596e7b0ff95014b
ARG QUANTIZR_VERSION=1.4.3
ARG QUANTIZR_COMMIT=cfb26aaf3039ac1179d42a66cc7988c8c6feeba9

# The apt cache is kept between builds instead of being deleted.
# libvips reads PNG with libspng, faster than libpng.
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    --mount=type=cache,target=/var/lib/apt,sharing=locked \
    rm -f /etc/apt/apt.conf.d/docker-clean \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        cargo \
        cargo-c \
        curl \
        git \
        meson \
        ninja-build \
        pkg-config \
        xz-utils \
        libcgif-dev \
        libexif-dev \
        libexpat1-dev \
        libglib2.0-dev \
        libheif-dev \
        libhwy-dev \
        libjpeg62-turbo-dev \
        libjxl-dev \
        liblcms2-dev \
        librsvg2-dev \
        libspng-dev \
        libtiff-dev \
        libwebp-dev

# quantizr has no Rust dependency: it builds offline. The tag is checked
# against its commit. The cbindgen of Debian's cargo-c writes an empty C header
# from the #[unsafe(no_mangle)] exports of the 2024 edition: they are written
# #[no_mangle], in the 2021 edition, which compiles to the same library.
RUN git clone --depth 1 --branch v${QUANTIZR_VERSION} \
        https://github.com/DarthSim/quantizr.git /tmp/quantizr \
    && cd /tmp/quantizr \
    && test "$(git rev-parse HEAD)" = "${QUANTIZR_COMMIT}" \
    && sed -i 's/^edition = "2024"/edition = "2021"/' Cargo.toml \
    && sed -i 's/#\[unsafe(no_mangle)\]/#[no_mangle]/' src/capi.rs \
    && grep -q quantizr_new_options src/capi.rs \
    && cargo cinstall --release --offline --prefix=/usr/local --libdir=lib \
    && grep -q quantizr_new_options /usr/local/include/quantizr/quantizr.h \
    && ldconfig \
    && rm -rf /tmp/quantizr /root/.cargo

# Loaders not designed for untrusted input are not built (magick, pdf, openslide...),
# the formats picfit reads are linked in libvips instead of being loaded as modules.
RUN curl -fsSL -o /tmp/vips.tar.xz \
        "https://github.com/libvips/libvips/releases/download/v${VIPS_VERSION}/vips-${VIPS_VERSION}.tar.xz" \
    && echo "${VIPS_SHA256}  /tmp/vips.tar.xz" | sha256sum -c - \
    && tar xJf /tmp/vips.tar.xz -C /tmp \
    && cd /tmp/vips-${VIPS_VERSION} \
    && meson setup build \
        --prefix=/usr/local \
        --libdir=lib \
        --buildtype=release \
        -Dcplusplus=false \
        -Ddeprecated=false \
        -Dexamples=false \
        -Dintrospection=disabled \
        -Dmodules=disabled \
        -Dimagequant=disabled \
        -Dquantizr=enabled \
        -Dcfitsio=disabled \
        -Dfftw=disabled \
        -Dmagick=disabled \
        -Dmatio=disabled \
        -Dnifti=disabled \
        -Dopenexr=disabled \
        -Dopenslide=disabled \
        -Dpdfium=disabled \
        -Dpoppler=disabled \
        -Dpangocairo=disabled \
        -Darchive=disabled \
    && meson compile -C build \
    && meson install -C build \
    && ldconfig \
    && rm -rf /tmp/vips*

###

FROM vips AS builder

COPY --from=golang:1.27-trixie /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:/root/go/bin:$PATH

WORKDIR /go/src/github.com/thoas/picfit

# Dependencies get their own layer, rebuilt only when go.mod or go.sum change
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod \
    go mod download

# The git metadata is part of the context, the Makefile reads it.
# The build cache makes a rebuild after a source change incremental.
COPY . .
RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make docker-build-static && mv bin/picfit /picfit

###

FROM debian:trixie-slim

# The runtime libraries of the libvips built above.
# libheif plugins: aomenc writes avif, dav1d reads avif, libde265 reads heic
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        gifsicle \
        libcgif0 \
        libexif12 \
        libexpat1 \
        libglib2.0-0t64 \
        libheif1 \
        libheif-plugin-aomenc \
        libheif-plugin-dav1d \
        libheif-plugin-libde265 \
        libhwy1t64 \
        libjpeg62-turbo \
        libjxl0.11 \
        liblcms2-2 \
        librsvg2-2 \
        libspng0 \
        libtiff6 \
        libwebp7 \
        libwebpdemux2 \
        libwebpmux3 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=vips /usr/local/lib/libvips.so.42* /usr/local/lib/libquantizr.so* /usr/local/lib/
RUN ldconfig

# Limits glibc malloc arenas, libvips threads otherwise fragment the memory
ENV MALLOC_ARENA_MAX=2
# Disables the libvips loaders not designed for untrusted input
ENV VIPS_BLOCK_UNTRUSTED=1

COPY --from=builder /picfit /picfit
# fails the build when a library of libvips is missing
RUN ! ldd /picfit /usr/local/lib/libvips.so.42 | grep "not found"

EXPOSE 3001

CMD ["/picfit"]
