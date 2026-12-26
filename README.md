<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/picfit-horizontal-dark.svg">
    <img alt="picfit" src="docs/logo/picfit-horizontal-light.svg" width="360">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/thoas/picfit/actions/workflows/go.yml"><img alt="Build" src="https://github.com/thoas/picfit/actions/workflows/go.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/thoas/picfit"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/thoas/picfit.svg"></a>
  <a href="https://hub.docker.com/r/thoas/picfit"><img alt="Docker" src="https://img.shields.io/docker/pulls/thoas/picfit"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/thoas/picfit"></a>
</p>

**picfit** is an image server written in Go. It resizes, crops, converts and
transforms images on the fly from a URL, and caches the results in a storage of
your choice.

It acts as a proxy in front of your storage and is meant to be served behind an
HTTP cache such as a CDN or [Varnish](https://varnish-cache.org/).

```html
<img src="https://picfit.example.com/display?url=https://example.com/photo.jpg&op=thumbnail&w=200&h=200">
```

## Features

- **Operations**: resize, thumbnail (with focal point, smart crop and face
  detection), fit with padding, flip, rotate, blur, overlays, chainable in a
  single request.
- **Formats**: JPEG, PNG, GIF, WebP, AVIF, BMP and JPEG XL output; HEIC, TIFF,
  ICO and SVG input; animated GIF and WebP are preserved.
- **Responsive images**: automatic format negotiation (`Accept` header),
  device pixel ratio and Client Hints.
- **Fast backends**: [libvips](https://www.libvips.org/), pure Go and gifsicle.
- **Storages**: file system, Amazon S3, DigitalOcean Spaces, Google Cloud
  Storage, through [gostorages](https://github.com/ulule/gostorages).
- **Key/value stores**: in-memory cache, Redis, Redis Cluster and Redis with
  replicas, through [gokvstores](https://github.com/ulule/gokvstores).
- **Security**: signed URLs (HMAC-SHA256 or SHA-1), SSRF protection, source size and dimension limits,
  allowed sizes, IP restrictions.
- **Operations-friendly**: Prometheus metrics, explicit error statuses, Sentry, pprof, health checks,
  configuration by file or environment variables.

## Table of contents

- [Quick start](#quick-start)
- [Installation](#installation)
- [Configuration](#configuration)
- [Usage](#usage)
- [Operations](#operations)
- [Methods](#methods)
- [Formats](#formats)
- [Image engine](#image-engine)
- [Security](#security)
- [Options](#options)
- [Monitoring](#monitoring)
- [Benchmark](#benchmark)
- [Deployment](#deployment)
- [Ecosystem](#ecosystem)

## Quick start

Run picfit with Docker, without any configuration:

```sh
docker run --rm -p 3001:3001 thoas/picfit
```

Then open a resized image in your browser:

```
http://localhost:3001/display?url=https://picsum.photos/id/237/1200/800&op=thumbnail&w=300&h=300
```

Without configuration, images are generated at each request and nothing is
stored. See [Configuration](#configuration) to add a storage and a key/value
store.

## Installation

### Docker

Images are published on [Docker Hub](https://hub.docker.com/r/thoas/picfit)
for every tag, for amd64 and arm64. They ship libvips, the HEIC and AVIF
codecs and gifsicle. libvips is built from source, its latest release: Debian
ships 8.16, whose PNG encoding is 1.7 times slower. It quantizes GIF colors
with [quantizr](https://github.com/DarthSim/quantizr) instead of
libimagequant, 3 times faster.

```sh
docker run --rm -p 3001:3001 -v $(pwd)/config.json:/config.json \
  -e PICFIT_CONFIG_PATH=/config.json thoas/picfit
```

### From source

Requirements:

- Go (see the version in [`go.mod`](go.mod))
- [libvips](https://www.libvips.org/) >= 8.16 and `pkg-config`
  - macOS: `brew install vips pkg-config`
  - Debian trixie: `apt install libvips-dev pkg-config`

```sh
git clone https://github.com/thoas/picfit.git
cd picfit
make build
```

The binary is created in `bin/picfit`.

To build a Linux binary without installing the dependencies locally:

```sh
make docker-build
```

### Running

```sh
picfit -c config.json
```

The configuration path can also be given by the `PICFIT_CONFIG_PATH`
environment variable. The server listens on port `3001` by default, which can
be changed with the `port` option.

```sh
picfit --help      # list commands and options
picfit version     # print the version
picfit signature   # sign a query string, see Security
```

## Configuration

The configuration is a JSON file, or environment variables (see
[below](#environment-variables)).

```json
{
  "port": 3001,
  "secret_key": "s3cr3t",
  "kvstore": {
    "type": "[KVSTORE]"
  },
  "storage": {
    "src": {
      "type": "[STORAGE]"
    },
    "dst": {
      "type": "[STORAGE]"
    }
  }
}
```

- `storage.src` is where source images are read from (with the `path`
  parameter) and where generated images are stored.
- `storage.dst`, optional, is where generated images are stored instead.
- `storage.dst-ro`, optional, is where generated images are read from, for
  instance a read replica of `storage.dst`.
- `kvstore` remembers which images were already generated, so that each one
  is processed only once.

| `[KVSTORE]`        | Description                                                                                              |
| ------------------ | -------------------------------------------------------------------------------------------------------- |
| `cache`            | In-memory cache                                                                                          |
| `redis`            | [Redis](https://redis.io/)                                                                               |
| `redis-cluster`    | [Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/)                  |
| `redis-roundrobin` | Redis with replicas: keys are read from the replicas, writes fall back to the primary on error          |

| `[STORAGE]` | Description                                                  |
| ----------- | ------------------------------------------------------------ |
| `fs`        | File system                                                  |
| `s3`        | Amazon S3 or any S3 compatible service                       |
| `dos3`      | DigitalOcean Spaces                                          |
| `gcs`       | Google Cloud Storage                                         |
| `http+fs`   | File system, images are loaded over HTTP from `base_url`     |
| `http+s3`   | Amazon S3, images are loaded over HTTP from `base_url`       |
| `http+dos3` | DigitalOcean Spaces, images are loaded over HTTP from `base_url` |

The `http+` storages read every image from `base_url`; `location` and the
credentials are only used to write (uploads, generated images) and to delete.
With `http+fs`, `a.jpg` is read from `{base_url}/a.jpg`; with `http+s3` and
`http+dos3`, from `{base_url}/{location}/a.jpg`. Without a `dst` storage, the
generated images are written to `src` and must be served by `base_url` too.

### Environment variables

Every setting can be given by an environment variable, which wins over the
configuration file. This is the simplest way to configure the
[Docker image](#docker):

```sh
docker run --rm -p 3001:3001 \
  -e PICFIT_SECRET_KEY=s3cr3t \
  -e PICFIT_KVSTORE_TYPE=cache \
  -e PICFIT_STORAGE_SRC_TYPE=fs \
  -e PICFIT_STORAGE_SRC_LOCATION=/images \
  -v $(pwd)/images:/images \
  thoas/picfit
```

**Naming.** `PICFIT_` followed by the key of the setting in upper case, its
dots and dashes replaced by underscores: `storage.dst.location` is
`PICFIT_STORAGE_DST_LOCATION`, `kvstore.redis-cluster.addrs` is
`PICFIT_KVSTORE_REDIS_CLUSTER_ADDRS`.

**Values.**

| Kind                                 | Format                     | Example                                                          |
| ------------------------------------ | -------------------------- | ---------------------------------------------------------------- |
| String, number                       | as is                      | `PICFIT_PORT=3001`                                               |
| Boolean                              | `true` / `false`, `1` / `0` | `PICFIT_OPTIONS_ENABLE_UPLOAD=true`                              |
| List of strings or numbers           | comma-separated            | `PICFIT_ALLOWED_ORIGINS=https://a.example.com,https://b.example.com` |
| List of objects, map                 | JSON                       | `PICFIT_OPTIONS_ALLOWED_SIZES='[{"width": 100}, {"width": 400}]'` |

**Precedence.** A variable overrides the same setting of the configuration
file, the other settings of the file are kept: `PICFIT_STORAGE_DST_LOCATION`
changes the location of the destination storage and keeps its other options.
Without a configuration file, the settings come from the environment alone.
`PICFIT_CONFIG_PATH` gives the path of the configuration file.

An invalid value stops picfit at startup with an error.

<details>
<summary><b>All environment variables</b></summary>

**General**

| Variable                 | Setting           | Description                                          |
| ------------------------ | ----------------- | ---------------------------------------------------- |
| `PICFIT_CONFIG_PATH`     |                   | Path of the configuration file                       |
| `PICFIT_PORT`            | `port`            | Port of the server, `3001` by default                |
| `PICFIT_SECRET_KEY`      | `secret_key`      | Key of the [request signatures](#request-signing)    |
| `PICFIT_DEBUG`           | `debug`           | Debug mode                                           |
| `PICFIT_ALLOWED_ORIGINS` | `allowed_origins` | [CORS](#cors) allowed origins                        |
| `PICFIT_ALLOWED_METHODS` | `allowed_methods` | CORS allowed methods                                 |
| `PICFIT_ALLOWED_HEADERS` | `allowed_headers` | CORS allowed headers                                 |
| `PICFIT_LOGGER_LEVEL`    | `logger.level`    | `debug` (default), `info`, `warning` or `error`      |
| `PICFIT_SENTRY_DSN`      | `sentry.dsn`      | [Sentry](#sentry) DSN                                |
| `PICFIT_SENTRY_TAGS`     | `sentry.tags`     | Sentry tags, JSON object                             |

**Storages**

`{STORAGE}` is `SRC` (source storage), `DST` (destination storage, the source
storage by default) or `DST_RO` (storage generated images are read from, the
destination storage by default, for instance a read replica).

| Variable                                  | Setting                       | Description                                                                 |
| ----------------------------------------- | ----------------------------- | --------------------------------------------------------------------------- |
| `PICFIT_STORAGE_{STORAGE}_TYPE`           | `storage.*.type`              | `fs`, `s3`, `dos3`, `gcs`, `http+fs`, `http+s3` or `http+dos3`             |
| `PICFIT_STORAGE_{STORAGE}_LOCATION`       | `storage.*.location`          | Directory (`fs`) or path prefix in the bucket                               |
| `PICFIT_STORAGE_{STORAGE}_BASE_URL`       | `storage.*.base_url`          | URL the images are served from, required by the `http+` storages            |
| `PICFIT_STORAGE_{STORAGE}_BUCKET_NAME`    | `storage.*.bucket_name`       | Bucket (`s3`, `dos3`, `gcs`)                                                |
| `PICFIT_STORAGE_{STORAGE}_REGION`         | `storage.*.region`            | Region (`s3`, `dos3`)                                                       |
| `PICFIT_STORAGE_{STORAGE}_ENDPOINT`       | `storage.*.endpoint`          | Endpoint of an S3 compatible service (`s3`)                                 |
| `PICFIT_STORAGE_{STORAGE}_ACCESS_KEY_ID`  | `storage.*.access_key_id`     | Access key (`s3`, `dos3`)                                                   |
| `PICFIT_STORAGE_{STORAGE}_SECRET_ACCESS_KEY` | `storage.*.secret_access_key` | Secret key (`s3`, `dos3`), path of the credentials JSON file (`gcs`)     |
| `PICFIT_STORAGE_{STORAGE}_NAME`           | `storage.*.name`              | Name shown in the logs                                                      |

**Key/value store**

| Variable                                      | Setting                              | Description                                                         |
| --------------------------------------------- | ------------------------------------ | ------------------------------------------------------------------- |
| `PICFIT_KVSTORE_TYPE`                         | `kvstore.type`                       | `cache`, `redis`, `redis-cluster` or `redis-roundrobin`             |
| `PICFIT_KVSTORE_PREFIX`                       | `kvstore.prefix`                     | Prefix of the keys                                                  |
| `PICFIT_KVSTORE_CACHE_EXPIRATION`             | `kvstore.cache.expiration`           | Expiration of the keys in seconds (`cache`)                         |
| `PICFIT_KVSTORE_CACHE_CLEANUP_INTERVAL`       | `kvstore.cache.cleanup_interval`     | Interval in seconds between removals of expired keys (`cache`)      |
| `PICFIT_KVSTORE_REDIS_HOST`                   | `kvstore.redis.host`                 | Host (`redis`)                                                      |
| `PICFIT_KVSTORE_REDIS_PORT`                   | `kvstore.redis.port`                 | Port (`redis`)                                                      |
| `PICFIT_KVSTORE_REDIS_PASSWORD`               | `kvstore.redis.password`             | Password (`redis`)                                                  |
| `PICFIT_KVSTORE_REDIS_DB`                     | `kvstore.redis.db`                   | Database (`redis`)                                                  |
| `PICFIT_KVSTORE_REDIS_EXPIRATION`             | `kvstore.redis.expiration`           | Expiration of the keys in seconds (`redis`)                         |
| `PICFIT_KVSTORE_REDIS_CLUSTER_ADDRS`          | `kvstore.redis-cluster.addrs`        | Addresses, `host:port` comma-separated (`redis-cluster`)            |
| `PICFIT_KVSTORE_REDIS_CLUSTER_PASSWORD`       | `kvstore.redis-cluster.password`     | Password (`redis-cluster`)                                          |
| `PICFIT_KVSTORE_REDIS_CLUSTER_EXPIRATION`     | `kvstore.redis-cluster.expiration`   | Expiration of the keys in seconds (`redis-cluster`)                 |
| `PICFIT_KVSTORE_REDIS_ROUNDROBIN_ADDRS`       | `kvstore.redis-roundrobin.addrs`     | Redis URLs such as `redis://:password@host:6379?db=0`, comma-separated (`redis-roundrobin`) |
| `PICFIT_KVSTORE_REDIS_ROUNDROBIN_EXPIRATION`  | `kvstore.redis-roundrobin.expiration` | Expiration of the keys in seconds (`redis-roundrobin`)             |

**Sharding**

| Variable                | Setting          | Description                                                   |
| ----------------------- | ---------------- | ------------------------------------------------------------- |
| `PICFIT_SHARD_DEPTH`    | `shard.depth`    | Number of directories of the generated filenames, `0` by default |
| `PICFIT_SHARD_WIDTH`    | `shard.width`    | Number of characters per directory, `0` by default            |
| `PICFIT_SHARD_RESTONLY` | `shard.restonly` | The filename does not repeat the sharding path, `true` by default |

**Image engine**

| Variable                                      | Setting                                  | Description                                                            |
| --------------------------------------------- | ---------------------------------------- | ---------------------------------------------------------------------- |
| `PICFIT_ENGINE_FORMAT`                        | `engine.format`                          | Format forced for every image                                          |
| `PICFIT_ENGINE_DEFAULT_FORMAT`                | `engine.default_format`                  | Format of the sources picfit cannot write, `png` by default            |
| `PICFIT_ENGINE_AUTO_FORMATS`                  | `engine.auto_formats`                    | [Automatic formats](#automatic-format), e.g. `avif,webp`               |
| `PICFIT_ENGINE_QUALITY`                       | `engine.quality`                         | Quality, `95` by default                                               |
| `PICFIT_ENGINE_JPEG_QUALITY`                  | `engine.jpeg_quality`                    | JPEG quality, `engine.quality` by default                              |
| `PICFIT_ENGINE_WEBP_QUALITY`                  | `engine.webp_quality`                    | WebP quality, `engine.quality` by default                              |
| `PICFIT_ENGINE_PNG_COMPRESSION`               | `engine.png_compression`                 | PNG compression level, `1` to `9`, the encoder default by default      |
| `PICFIT_ENGINE_AVIF_EFFORT`                   | `engine.avif_effort`                     | [AVIF encoder effort](#encoder-effort), `0` to `9`, `2` by default     |
| `PICFIT_ENGINE_WEBP_EFFORT`                   | `engine.webp_effort`                     | [WebP encoder effort](#encoder-effort), `0` to `6`, `4` by default     |
| `PICFIT_ENGINE_FACE_DETECTION_ENABLED`        | `engine.face_detection.enabled`          | Enables [`gravity=face`](#face-detection)                              |
| `PICFIT_ENGINE_FACE_DETECTION_MIN_SCORE`      | `engine.face_detection.min_score`        | Confidence of a detected face, `5` by default                          |
| `PICFIT_ENGINE_BACKENDS_VIPS_WEIGHT`          | `engine.backends.vips.weight`            | Order of the [vips backend](#backends)                                 |
| `PICFIT_ENGINE_BACKENDS_VIPS_MIMETYPES`       | `engine.backends.vips.mimetypes`         | Output types handled, e.g. `image/jpeg,image/png,image/webp`           |
| `PICFIT_ENGINE_BACKENDS_VIPS_CONCURRENCY`     | `engine.backends.vips.concurrency`       | libvips threads per image                                              |
| `PICFIT_ENGINE_BACKENDS_VIPS_FAST_JPEG_SHRINK` | `engine.backends.vips.fast_jpeg_shrink` | [Faster JPEG decoding](#backends), `true` by default                  |
| `PICFIT_ENGINE_BACKENDS_VIPS_UNTRUSTED_FORMATS` | `engine.backends.vips.untrusted_formats` | `svg`, `jxl`                                                         |
| `PICFIT_ENGINE_BACKENDS_GOIMAGE_WEIGHT`       | `engine.backends.goimage.weight`         | Order of the goimage backend                                           |
| `PICFIT_ENGINE_BACKENDS_GOIMAGE_MIMETYPES`    | `engine.backends.goimage.mimetypes`      | Output types handled                                                   |
| `PICFIT_ENGINE_BACKENDS_GIFSICLE_WEIGHT`      | `engine.backends.gifsicle.weight`        | Order of the gifsicle backend                                          |
| `PICFIT_ENGINE_BACKENDS_GIFSICLE_MIMETYPES`   | `engine.backends.gifsicle.mimetypes`     | Output types handled                                                   |
| `PICFIT_ENGINE_BACKENDS_GIFSICLE_PATH`        | `engine.backends.gifsicle.path`          | Path of the `gifsicle` binary                                          |

**Options**

| Variable                                             | Setting                                       | Description                                                                 |
| ---------------------------------------------------- | --------------------------------------------- | --------------------------------------------------------------------------- |
| `PICFIT_OPTIONS_ENABLE_UPLOAD`                       | `options.enable_upload`                       | Enables [upload](#upload-1)                                                 |
| `PICFIT_OPTIONS_ENABLE_DISPLAY_BODY`                 | `options.enable_display_body`                 | Enables [`POST /display`](#source-in-the-body), the source in the body      |
| `PICFIT_OPTIONS_ENABLE_DELETE`                       | `options.enable_delete`                       | Enables [deletion](#deletion)                                               |
| `PICFIT_OPTIONS_ENABLE_CASCADE_DELETE`               | `options.enable_cascade_delete`               | Deletes the generated images with their source                              |
| `PICFIT_OPTIONS_ENABLE_STATS`                        | `options.enable_stats`                        | Enables `/sys/stats`                                                        |
| `PICFIT_OPTIONS_ENABLE_HEALTH`                       | `options.enable_health`                       | Enables `/sys/health`                                                       |
| `PICFIT_OPTIONS_ENABLE_PROMETHEUS`                   | `options.enable_prometheus`                   | Enables `/metrics`                                                          |
| `PICFIT_OPTIONS_ENABLE_INFO`                         | `options.enable_info`                         | Enables [`/info`](#info)                                                    |
| `PICFIT_OPTIONS_ENABLE_PPROF`                        | `options.enable_pprof`                        | Enables `/debug/pprof/`                                                     |
| `PICFIT_OPTIONS_ENABLE_CLIENT_HINTS`                 | `options.enable_client_hints`                 | Reads the [Client Hints](#client-hints)                                     |
| `PICFIT_OPTIONS_PRESETS`                             | `options.presets`                             | [Presets](#presets), JSON object: `'{"thumb": "op=thumbnail&w=200&h=200"}'` |
| `PICFIT_OPTIONS_ONLY_PRESETS`                        | `options.only_presets`                        | Limits the requests to the [presets](#presets)                              |
| `PICFIT_OPTIONS_ALLOWED_SIZES`                       | `options.allowed_sizes`                       | [Allowed sizes](#allowed-sizes), JSON list                                  |
| `PICFIT_OPTIONS_ALLOWED_IP_ADDRESSES`                | `options.allowed_ip_addresses`                | [IP addresses](#ip-address-restriction) allowed on the admin endpoints      |
| `PICFIT_OPTIONS_TRUSTED_PROXIES`                     | `options.trusted_proxies`                     | [Proxies](#ip-address-restriction) whose `X-Forwarded-For` is trusted       |
| `PICFIT_OPTIONS_ALLOWED_SOURCE_HOSTS`                | `options.allowed_source_hosts`                | [Hosts](#source-url-restrictions) a `url` can point to                      |
| `PICFIT_OPTIONS_BLOCK_PRIVATE_NETWORKS`              | `options.block_private_networks`              | Refuses `url` pointing to private addresses                                 |
| `PICFIT_OPTIONS_MAX_SOURCE_FILE_SIZE`                | `options.max_source_file_size`                | Maximum size of a source in bytes                                           |
| `PICFIT_OPTIONS_MAX_IMAGE_PIXELS`                    | `options.max_image_pixels`                    | Maximum number of pixels of a source                                        |
| `PICFIT_OPTIONS_MAX_IMAGE_DIMENSIONS_WIDTH`          | `options.max_image_dimensions.width`          | Maximum width of a source                                                   |
| `PICFIT_OPTIONS_MAX_IMAGE_DIMENSIONS_HEIGHT`         | `options.max_image_dimensions.height`         | Maximum height of a source                                                  |
| `PICFIT_OPTIONS_MAX_ANIMATION_FRAMES`                | `options.max_animation_frames`                | Maximum number of frames of an animation                                    |
| `PICFIT_OPTIONS_SOURCE_TIMEOUT`                      | `options.source_timeout`                      | Timeout in seconds to download a source, `10` by default                    |
| `PICFIT_OPTIONS_TRANSFORM_TIMEOUT`                   | `options.transform_timeout`                   | Timeout in seconds of a transformation, `10` by default                     |
| `PICFIT_OPTIONS_READ_HEADER_TIMEOUT`                 | `options.read_header_timeout`                 | Timeout in seconds to read the headers of a [request](#timeouts), `10` by default |
| `PICFIT_OPTIONS_READ_TIMEOUT`                        | `options.read_timeout`                        | Timeout in seconds to read a whole [request](#timeouts), `60` by default    |
| `PICFIT_OPTIONS_IDLE_TIMEOUT`                        | `options.idle_timeout`                        | Seconds an idle [connection](#timeouts) stays open, `620` by default        |
| `PICFIT_OPTIONS_SHUTDOWN_TIMEOUT`                    | `options.shutdown_timeout`                    | Seconds left to the work in progress at [shutdown](#timeouts), `30` by default |
| `PICFIT_OPTIONS_MAX_PROCESSOR_CONCURRENT`            | `options.max_processor_concurrent`            | Maximum number of [concurrent operations](#concurrency-limiter), the CPUs by default, `0` for no limit |
| `PICFIT_OPTIONS_MAX_PROCESSOR_CONCURRENT_OPERATIONS` | `options.max_processor_concurrent_operations` | Operations concerned, e.g. `resize,thumbnail,fit`, every operation but `noop` by default |
| `PICFIT_OPTIONS_FREE_MEMORY_INTERVAL`                | `options.free_memory_interval`                | Seconds between the [returns of the freed memory](#other-options) to the system, `10` by default, `0` disables them |
| `PICFIT_OPTIONS_FALLBACK_IMAGE_PATH`                 | `options.fallback_image.path`                 | [Fallback image](#fallback-image)                                           |
| `PICFIT_OPTIONS_FALLBACK_IMAGE_URL`                  | `options.fallback_image.url`                  | URL of the fallback image, downloaded at startup                            |
| `PICFIT_OPTIONS_FALLBACK_IMAGE_STATUS_CODE`          | `options.fallback_image.status_code`          | Status of the fallback image response, `200` by default                     |
| `PICFIT_OPTIONS_CACHE_CONTROL`                       | `options.cache_control`                       | [`Cache-Control`](#display) of `display`, `must-revalidate` by default      |
| `PICFIT_OPTIONS_SIGNATURE_ALGORITHMS`                | `options.signature_algorithms`                | [Signature algorithms](#request-signing) accepted: `sha256,sha1` by default |
| `PICFIT_OPTIONS_MIMETYPE_DETECTOR`                   | `options.mimetype_detector`                   | `extension` (default), `sniff` or `fastimage`                               |
| `PICFIT_OPTIONS_DEFAULT_USER_AGENT`                  | `options.default_user_agent`                  | `User-Agent` used to fetch sources                                          |

</details>

### Examples

<details>
<summary><b>Images on the file system, keys in memory</b></summary>

```json
{
  "port": 3001,
  "storage": {
    "src": {
      "type": "fs",
      "location": "/path/to/directory/"
    }
  },
  "kvstore": {
    "type": "cache"
  }
}
```

Images are read from `/path/to/directory/`, and generated images are uploaded
there asynchronously. A key is stored in memory so that a request is
processed only once.

</details>

<details>
<summary><b>Images on Amazon S3, keys in Redis, sharded filenames</b></summary>

```json
{
  "port": 3001,
  "kvstore": {
    "type": "redis",
    "redis": {
      "host": "127.0.0.1",
      "port": 6379,
      "password": "",
      "db": 0
    }
  },
  "storage": {
    "src": {
      "type": "s3",
      "access_key_id": "[ACCESS_KEY_ID]",
      "secret_access_key": "[SECRET_ACCESS_KEY]",
      "bucket_name": "[BUCKET_NAME]",
      "region": "[REGION_NAME]",
      "location": "path/to/directory",
      "endpoint": "[protocol://service-code.region-code.amazonaws.com]"
    }
  },
  "shard": {
    "width": 1,
    "depth": 2,
    "restonly": true
  }
}
```

Images are loaded from and stored in the bucket `[BUCKET_NAME]` at
`path/to/directory`. Keys are stored in Redis, for which you should enable
[persistence](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/).

`[REGION_NAME]` is an AWS region such as `eu-west-1`. Generated images are
uploaded with the `public-read` ACL.

Filenames are sharded, which is useful with the file system storage:

- `depth`: number of directories (`2`)
- `width`: number of characters per directory (`1`)
- `restonly`: the filename does not repeat the characters of the sharding path

`06102586671300cd02ae90f1faa16897.png` becomes
`0/6/102586671300cd02ae90f1faa16897.png`, or
`0/6/06102586671300cd02ae90f1faa16897.png` with `restonly: false`.

</details>

<details>
<summary><b>Images on DigitalOcean Spaces</b></summary>

The `dos3` storage takes the same options as `s3`, with a DigitalOcean region
(`nyc3`, `ams3`, `sfo3`, `sgp1`, `fra1`, `syd1`…).

</details>

<details>
<summary><b>Sources on the file system, results on Amazon S3, keys in Redis Cluster</b></summary>

```json
{
  "port": 3001,
  "kvstore": {
    "type": "redis-cluster",
    "redis-cluster": {
      "addrs": ["127.0.0.1:6379"],
      "password": ""
    }
  },
  "storage": {
    "src": {
      "type": "fs",
      "location": "path/to/directory"
    },
    "dst": {
      "type": "s3",
      "access_key_id": "[ACCESS_KEY_ID]",
      "secret_access_key": "[SECRET_ACCESS_KEY]",
      "bucket_name": "[BUCKET_NAME]",
      "region": "[REGION_NAME]",
      "location": "path/to/directory",
      "endpoint": "[protocol://service-code.region-code.amazonaws.com]"
    }
  }
}
```

</details>

<details>
<summary><b>Sources over HTTP, results on Amazon S3, prefixed keys in Redis</b></summary>

```json
{
  "port": 3001,
  "kvstore": {
    "type": "redis",
    "redis": {
      "host": "127.0.0.1",
      "port": 6379,
      "password": "",
      "db": 0
    },
    "prefix": "dummy:"
  },
  "storage": {
    "src": {
      "type": "http+fs",
      "base_url": "http://media.example.com",
      "location": "path/to/directory"
    },
    "dst": {
      "type": "s3",
      "access_key_id": "[ACCESS_KEY_ID]",
      "secret_access_key": "[SECRET_ACCESS_KEY]",
      "bucket_name": "[BUCKET_NAME]",
      "region": "[REGION_NAME]",
      "location": "path/to/directory"
    }
  }
}
```

Sources are loaded over HTTP from `base_url`, results are stored on S3 and
keys are stored in Redis with the prefix `dummy:`.

</details>

<details>
<summary><b>Keys in Redis with replicas</b></summary>

```json
{
  "port": 3001,
  "kvstore": {
    "type": "redis-roundrobin",
    "redis-roundrobin": {
      "addrs": [
        "redis://127.0.0.1:6379?db=0",
        "redis://127.0.0.1:6380?db=0"
      ]
    }
  }
}
```

</details>

## Usage

Replace the URL of your images with a picfit URL:

```html
<img src="https://www.example.com/images/logo.png">
```

becomes

```html
<img src="http://localhost:3001/display?url=https%3A%2F%2Fwww.example.com%2Fimages%2Flogo.png&w=100&h=100&op=resize&upscale=0">
```

which downloads the image and resizes it to 100x100.

### Parameters

```
http://localhost:3001/{method}?url={url}&path={path}&op={operation}&w={width}&h={height}&...
```

| Parameter | Description                                                                                                         |
| --------- | ------------------------------------------------------------------------------------------------------------------- |
| `method`  | `display`, `redirect` or `get`, see [Methods](#methods)                                                             |
| `url`     | URL of the source image (not required when `path` is given)                                                        |
| `url_b64` | URL of the source image in URL-safe base64, with or without padding, instead of `url`: it needs no escaping and proxies cannot alter it |
| `path`    | Path of the source image in the source storage                                                                     |
| `op`      | Operation to perform, see [Operations](#operations)                                                                 |
| `w`       | Width; with `0` the ratio is computed from `h`                                                                     |
| `h`       | Height; with `0` the ratio is computed from `w`                                                                    |
| `upscale` | Images smaller than the requested size are upscaled; `0` disables it                                               |
| `fmt`     | Output format, the source format by default, see [Formats](#formats)                                               |
| `q`       | Quality of the output                                                                                              |
| `deg`     | Rotation degree: `90`, `180` or `270`                                                                              |
| `pos`     | Flip direction: `h` or `v`                                                                                         |
| `filter`  | Filter of the `effect` operation: `blur`                                                                           |
| `focal`   | Point a thumbnail keeps in view, see [Thumbnail](#thumbnail)                                                        |
| `gravity` | Part of the image kept by `thumbnail`, or position of the image in the padding of `fit`                            |
| `extend`  | `1` pads the result of `fit` to the exact requested size                                                           |
| `bg`      | Color of the padding added by `extend`: `RRGGBB` or `RRGGBBAA`                                                     |
| `dpr`     | Device pixel ratio, between `0` and `5`, which multiplies `w` and `h`: `w=100&dpr=2` returns a 200 pixels wide image |
| `preset`  | Named sets of parameters, separated by commas, see [Presets](#presets)                                             |
| `max_bytes` | Maximum size of the result in bytes: the quality is lowered until the result fits, down to `10`, for JPEG, WebP, AVIF and JPEG XL. When even the lowest quality is too large, the smallest result is returned |
| `filename` | File name of the `Content-Disposition` header of `display`, without extension: the extension of the output format is appended |
| `attachment` | `1` asks the browser to download the image (`Content-Disposition: attachment`) instead of displaying it. `filename` and `attachment` are not part of the cache key |
| `sig`     | Signature of the query string, see [Request signing](#request-signing)                                             |

### Source storage

An image stored in the source storage at `path/to/file.png` is loaded with:

```
http://localhost:3001/display?path=path/to/file.png&op=resize&w=100&h=100
```

or with the short form:

```
http://localhost:3001/display/resize/100x100/path/to/file.png
```

### Multiple operations

Operations can be chained. The first one is described with the regular
parameters, the next ones by additional `op` parameters whose options are
separated by `+`, each as `name:value`. Operations are applied in order.

A smart thumbnail followed by a rotation:

```
http://localhost:3001/display?path=photo.jpg&op=thumbnail&w=200&h=200&gravity=smart&op=op:rotate+deg:90
```

<img src="docs/examples/multiple.jpg" alt="thumbnail then rotation" width="160">

### Presets

A preset is a named set of parameters, written as a query string:

```json
{
  "options": {
    "presets": {
      "thumb": "op=thumbnail&w=200&h=200&gravity=smart",
      "webp": "fmt=webp&q=80"
    }
  }
}
```

`/display?url=...&preset=thumb` is the same as
`/display?url=...&op=thumbnail&w=200&h=200&gravity=smart`.

- Several presets are separated by commas: `preset=thumb,webp`. A preset
  overrides the presets before it.
- The parameters of the request override the presets: `preset=thumb&w=100`.
- Preset names are case insensitive. A preset cannot set `url`, `path`, `sig`,
  `force` or `preset`. An unknown preset returns `400 Bad Request`.
- The signature of a signed request covers the `preset` parameter, not its
  content. The cache key covers the content: changing a preset generates new
  images.

With `only_presets`, a request can only have `url` (or `url_b64`) or `path`,
`preset`, `sig`, `force`, `filename` and `attachment`: the images generated are
limited to the presets, even without signing the requests.

```json
{
  "options": {
    "only_presets": true,
    "presets": {"thumb": "op=thumbnail&w=200&h=200"}
  }
}
```

### Client Hints

With `enable_client_hints`, picfit reads the
[Client Hints](https://developer.mozilla.org/en-US/docs/Web/HTTP/Client_hints)
sent by browsers:

- `Sec-CH-DPR` (or `DPR`) is used as `dpr` when the request has none.
- `Sec-CH-Width` (or `Width`), the width in physical pixels the image is
  displayed at, is used as `w` when the request has neither `w` nor `h`. The
  device pixel ratio is not applied again.

```json
{
  "options": {
    "enable_client_hints": true
  }
}
```

Responses carry `Accept-CH` and `Vary` headers for these hints, so that a CDN
stores a version per value. Browsers send the hints to another origin only
when the page delegates them, for example with
`<meta http-equiv="Delegate-CH" content="sec-ch-dpr https://picfit.example.com; sec-ch-width https://picfit.example.com">`,
and `Sec-CH-Width` only for images with a `sizes` attribute. The DPR is
rounded to two decimals and capped to `5`.

### Fallback image

`display` can return a fallback image when the source cannot be retrieved: a
missing file, an unreachable URL or an error status. The fallback image goes
through the requested operations and format; it is not stored and is served
with `Cache-Control: no-cache`.

```json
{
  "options": {
    "fallback_image": {
      "path": "/etc/picfit/placeholder.png",
      "status_code": 404
    }
  }
}
```

- `path` is a file on the local file system, read at startup.
- `url` is the URL of the image when `path` is empty, downloaded once at
  startup. Its format comes from its `Content-Type`, or else from its
  extension.
- `status_code` is the status of the response, `200` by default.

A URL refused by the [source URL restrictions](#source-url-restrictions) keeps
its error. `get` and `redirect` are not concerned since they return the
location of a stored image.

## Operations

| `op`        | Description                                                  |
| ----------- | ------------------------------------------------------------ |
| `noop`      | Keeps the image as is                                        |
| `resize`    | Resizes to `w` x `h`; a `0` dimension keeps the aspect ratio |
| `thumbnail` | Resizes and crops to exactly `w` x `h`                       |
| `fit`       | Scales down to fit in `w` x `h`, optionally padded           |
| `flip`      | Flips horizontally or vertically                             |
| `rotate`    | Rotates by `deg` degrees                                     |
| `effect`    | Applies a `filter`                                           |
| `flat`      | Draws images on the result of the previous operation         |

The examples below use this 600x400 photo, stored as `photo.jpg` in the
source storage:

<img src="docs/examples/photo.jpg" alt="Source photo" width="300">

### Resize

Resizes the image to `w` x `h`. When one of them is `0` or missing, it is
computed to keep the aspect ratio; when both are given, the image is
stretched.

- `w`, `h`: size of the image

<table>
  <tr>
    <th><code>op=resize&amp;w=300</code></th>
    <th><code>op=resize&amp;w=200&amp;h=200</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/resize.jpg" alt="resize w=300" width="300"></td>
    <td><img src="docs/examples/resize-wh.jpg" alt="resize w=200 h=200" width="200"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=resize&w=300
/display/resize/300x0/photo.jpg
```

### Thumbnail

Scales the image and crops it to exactly the requested width and height.

- `w`, `h`: size of the thumbnail
- `focal`: point of the image to keep in view, `x,y` from `0` (left, top) to
  `1` (right, bottom); the center by default
- `gravity`: part of the image kept when there is no `focal`, `center` by
  default: `north`, `south`, `east`, `west`, `northeast`, `northwest`,
  `southeast`, `southwest`, `smart` (the most interesting area, detected by
  libvips), `entropy` (the area with the most details) or `face` (the faces,
  see [Face detection](#face-detection))

The part kept is the largest one of the requested shape, as centered on the
focal point as the image allows. `smart` and `entropy` require the `vips`
backend.

<table>
  <tr>
    <th>default (<code>center</code>)</th>
    <th><code>gravity=west</code></th>
    <th><code>gravity=smart</code></th>
    <th><code>focal=0.7,0.3</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/thumbnail.jpg" alt="thumbnail" width="160"></td>
    <td><img src="docs/examples/thumbnail-west.jpg" alt="thumbnail gravity=west" width="160"></td>
    <td><img src="docs/examples/thumbnail-smart.jpg" alt="thumbnail gravity=smart" width="160"></td>
    <td><img src="docs/examples/thumbnail-focal.jpg" alt="thumbnail focal=0.7,0.3" width="160"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=thumbnail&w=200&h=200&gravity=smart
/display?path=photo.jpg&op=thumbnail&w=200&h=200&focal=0.7,0.3
```

#### Face detection

`gravity=face` keeps the faces of the image in view, once enabled:

```json
{
  "engine": {
    "face_detection": {
      "enabled": true
    }
  }
}
```

```
/display?url=https://example.com/team.jpg&op=thumbnail&w=200&h=200&gravity=face
```

A 300x100 banner of a [photo](docs/examples/portrait.jpg):

<table>
  <tr>
    <th>default (<code>center</code>)</th>
    <th><code>gravity=smart</code></th>
    <th><code>gravity=face</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/thumbnail-portrait-center.jpg" alt="banner gravity=center" width="240"></td>
    <td><img src="docs/examples/thumbnail-portrait-smart.jpg" alt="banner gravity=smart" width="240"></td>
    <td><img src="docs/examples/thumbnail-portrait-face.jpg" alt="banner gravity=face" width="240"></td>
  </tr>
</table>

```
/display?path=portrait.jpg&op=thumbnail&w=300&h=100&gravity=face
```

<sub>Photo: Sultan Alneyadi in the cupola of the International Space Station,
NASA (iss069e010671), public domain.</sub>

- The faces are detected by [pigo](https://github.com/esimov/pigo), in pure
  Go, on a copy of the image reduced to 512 pixels: about 50 ms per image,
  whatever its size. Nothing leaves the server and nothing is stored but the
  generated images.
- The thumbnail is centered on all the faces when they fit in it, else on as
  many of the largest ones as fit.
- Without faces, `gravity=face` is `gravity=smart` when the `vips` backend
  handles the image, `center` otherwise. An image is never refused for lack
  of faces.
- `min_score` is the confidence of a detection, `5` by default: lower to find
  more faces, raise to avoid false ones.
- pigo finds faces seen from the front; it misses most profiles, faces
  hidden by sunglasses or a mask, and faces smaller than a twentieth of the
  image. The first frame of an animation is used.
- `gravity=face` applies to `thumbnail`, and to the first operation only of
  [multiple operations](#multiple-operations). Without `engine.face_detection`
  it returns `400 Bad Request`. [`/info`](#info) returns the faces detected.

### Fit

Scales the image down to fit in the requested width and height, keeping its
aspect ratio. It never scales the image up.

- `w`, `h`: maximum size of the image
- `extend`: `1` pads the result to exactly `w` x `h`
- `bg`: color of the padding, `RRGGBB` or `RRGGBBAA`; transparent by default
  for formats with an alpha channel, white for JPEG and BMP
- `gravity`: position of the image in the padding, `center` by default

<table>
  <tr>
    <th><code>op=fit&amp;w=200&amp;h=200</code></th>
    <th><code>op=fit&amp;w=200&amp;h=200&amp;extend=1&amp;bg=1f2937</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/fit.jpg" alt="fit" width="200"></td>
    <td><img src="docs/examples/fit-extend.jpg" alt="fit with extend" width="200"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=fit&w=200&h=200&extend=1&bg=1f2937
```

### Flip

- `pos`: `h` flips horizontally (left to right), `v` vertically (top to bottom)

<table>
  <tr>
    <th><code>op=flip&amp;pos=h</code></th>
    <th><code>op=flip&amp;pos=v</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/flip-h.jpg" alt="flip horizontally" width="300"></td>
    <td><img src="docs/examples/flip-v.jpg" alt="flip vertically" width="300"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=flip&pos=h
```

### Rotate

- `deg`: rotation degree, `90`, `180` or `270`, counterclockwise

<table>
  <tr>
    <th><code>op=rotate&amp;deg=90</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/rotate.jpg" alt="rotate 90 degrees" width="200"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=rotate&deg=90
```

### Effect

- `filter`: `blur`

<table>
  <tr>
    <th><code>op=effect&amp;filter=blur</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/effect.jpg" alt="blur effect" width="300"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=effect&filter=blur
```

### Flat

Draws one or more images on the result of the previous operation. It can only
be used with [multiple operations](#multiple-operations).

- `path`: foreground image path in the source storage, can be repeated
- `pos`: destination rectangle `x0.y0.x1.y1`, in percent of the background
  (from `0` to `100`); the foreground is resized to fit in it and centered
- `color`: foreground color in hex (without `#`), transparent by default

<table>
  <tr>
    <th><code>op=resize&amp;w=300&amp;h=200&amp;op=op:flat+path:logo.png+pos:75.60.95.95</code></th>
  </tr>
  <tr>
    <td><img src="docs/examples/flat.jpg" alt="flat with a logo" width="300"></td>
  </tr>
</table>

```
/display?path=photo.jpg&op=resize&w=300&h=200&op=op:flat+path:logo.png+pos:75.60.95.95
```

See [docs/flat.md](docs/flat.md) for several foreground images.

## Methods

### Display

Returns the image, for use in an `img` tag. The generated image is stored
asynchronously in the destination storage. `Content-Type` and
`Last-Modified` headers are set so that the response can be cached.

The `Cache-Control` header is `must-revalidate` by default. Generated images
do not change for a given URL, so a CDN can keep them for long:

```json
{
  "options": {
    "cache_control": "public, max-age=31536000, immutable"
  }
}
```

A request whose `If-None-Match` header holds the `ETag` of the image, or with
an `If-Modified-Since` header, is answered `304 Not Modified` without the image
while its key is in the key/value store. The `ETag` identifies the parameters
of the image, not its content: after replacing a source under the same path,
[delete](#deletion) its images or change the URL.

Identical requests received while their image is processed share this
processing: the source is downloaded and transformed once. The processing
stops when no request waits for it.

#### Source in the body

A caller which holds the source already (it has just read it, to copy it into
the source storage) can send it in the body of a `POST /display`, with the
parameters of a `GET`, signed alike: picfit transforms it without reading the
source storage nor a URL. The generated image is stored under the key of the
same `GET`, which then finds it.

```
POST /display?path=images/a1b2&op=thumbnail&w=800&h=600&sig=…
Content-Type: image/png

<the source's bytes>
```

It is off by default (`options.enable_display_body`). The signature of a `GET`
signs its `POST` alike: anyone who reads a signed URL, in a web page for
instance, could replace the image stored under its key. `POST /display` is
therefore kept to the [allowed IP addresses](#ip-address-restriction), like the
other admin endpoints: set `options.allowed_ip_addresses`, or restrict it in
your reverse proxy. The body is refused beyond the max source file size
(`options.max_source_file_size`), as the sources read.

### Redirect

Generates the image synchronously, then redirects to it. The first request is
slower; the next ones are fast since the generated filename is kept in the
key/value store.

### Get

Generates the image synchronously, then returns its information:

```json
{
  "filename": "a661f8d197a42d21d0190d33e629e4.png",
  "path": "cache/6/7/a661f8d197a42d21d0190d33e629e4.png",
  "url": "https://ds9xhxfkunhky.cloudfront.net/cache/6/7/a661f8d197a42d21d0190d33e629e4.png"
}
```

`url` is only returned when the destination storage has a `base_url`.

### Info

Returns the dimensions, the format and the number of frames of a source
without processing it, once enabled with `enable_info`:

```json
{
  "options": {
    "enable_info": true
  }
}
```

`http://localhost:3001/info?url=https://example.com/image.webp` (or
`?path=...`) returns:

```json
{
  "width": 100,
  "height": 75,
  "format": "webp",
  "mimetype": "image/webp",
  "frames": 37,
  "faces": [{"x": 0.83, "y": 0.45, "width": 0.1, "height": 0.4, "score": 7.96}],
  "size": 175940
}
```

Requests are signed like the other methods; the
[source URL restrictions](#source-url-restrictions) and
`max_source_file_size` apply. `faces` is only returned with
[face detection](#face-detection): the faces of the upright image, the most
confident first, their center (`x`, `y`) and size as fractions of the width
and the height of the image.

### Upload

`POST /upload` stores a file in the source storage. It is disabled by
default, see [Upload](#upload-1).

### Delete

`DELETE /{path}` deletes an image. It is disabled by default, see
[Deletion](#deletion).

### Errors

Expected errors are answered with a status, unexpected ones with `500` and
reported to [Sentry](#sentry).

| Status                     | Cause                                                                                                      |
| -------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `400 Bad Request`          | An invalid parameter (the response tells which one), or a source over the [source limits](#source-limits) |
| `401 Unauthorized`         | An invalid signature                                                                                       |
| `404 Not Found`            | The source does not exist                                                                                  |
| `422 Unprocessable Entity` | The source cannot be decoded or transformed, or exceeds the maximum dimensions                             |
| `502 Bad Gateway`          | The source cannot be retrieved: network error, error status, unavailable storage                           |
| `503 Service Unavailable`  | The processing exceeded `transform_timeout`, or the key/value store is unavailable                         |
| `504 Gateway Timeout`      | The source download exceeded `source_timeout`                                                              |

A request whose client left before the response is logged with the `499`
status.

## Formats

| Format     | Keyword        | Read | Write | Notes                                                       |
| ---------- | -------------- | :--: | :---: | ----------------------------------------------------------- |
| JPEG       | `jpg`, `jpeg`  |  ✓   |   ✓   |                                                             |
| PNG        | `png`          |  ✓   |   ✓   |                                                             |
| GIF        | `gif`          |  ✓   |   ✓   | Animations preserved                                        |
| BMP        | `bmp`          |  ✓   |   ✓   |                                                             |
| WebP       | `webp`         |  ✓   |   ✓   | Animations preserved                                        |
| AVIF       | `avif`         |  ✓   |   ✓   |                                                             |
| JPEG XL    | `jxl`          |  ✓   |   ✓   | `vips` backend, enabled in `untrusted_formats`              |
| HEIC, HEIF |                |  ✓   |       | `vips` backend, requires `libheif-plugin-libde265`          |
| TIFF       |                |  ✓   |       | `vips` backend                                              |
| ICO        |                |  ✓   |       | Converted from its largest image, PNG or bitmap, every backend |
| SVG        |                |  ✓   |       | `vips` backend, enabled in `untrusted_formats`; no external resources loaded |

Formats picfit cannot write are converted to the `fmt` parameter, or to
`engine.default_format` (`png` by default).

Animated GIF and WebP sources keep their frames with the `vips` backend when
the output is GIF or WebP, for `resize`, `thumbnail` and `fit`. `extend`, the
`smart` and `entropy` gravities and the other operations use the first frame.

### Automatic format

picfit can serve the most efficient format each client supports, as told by
its `Accept` header, when the request has no `fmt` parameter:

```json
{
  "engine": {
    "auto_formats": ["avif", "webp"]
  }
}
```

The first format of the list explicitly accepted by the client is used
(`image/*` does not count), the source format otherwise. The format is part of
the cache key and responses carry a `Vary: Accept` header, so that a CDN
stores a version per format. Animated GIF sources keep their format.
`auto_formats` is ignored when `engine.format` is set.

## Image engine

### Quality

The quality can be set globally, `95` by default:

```json
{
  "engine": {
    "quality": 70
  }
}
```

`jpeg_quality` and `webp_quality` set it per format, the `q` parameter of a
request overrides them all. `png_compression` is the zlib level of PNG, from
`1` (fastest) to `9` (smallest), the encoder default when unset.

```json
{
  "engine": {
    "quality": 80,
    "jpeg_quality": 85,
    "webp_quality": 75,
    "png_compression": 6
  }
}
```

### Encoder effort

`avif_effort` (`0` to `9`) and `webp_effort` (`0` to `6`) trade CPU for
smaller files. They apply to the `vips` backend. `webp_effort` is `4` by
default, the libvips default. `avif_effort` is `2` by default, lower than the
libvips default `4`, which takes about 3 times longer for files 7% smaller.

```json
{
  "engine": {
    "avif_effort": 4,
    "webp_effort": 6
  }
}
```

Encoding a 6000x4000 JPEG to an 800 px wide image, one request at a time, with libvips 8.16:

| Setting           | Time    | Size    |
| ----------------- | ------- | ------- |
| `avif_effort: 4`  | 593 ms  | 24.3 kB |
| `avif_effort: 2`, default | 216 ms  | 26.0 kB |
| `avif_effort: 0`  | 168 ms  | 34.9 kB |
| `webp_effort: 6`  | 220 ms  | 23.6 kB |
| `webp_effort: 4`, default | 208 ms  | 24.2 kB |
| `webp_effort: 0`  | 176 ms  | 31.7 kB |

The times include the download, decoding and resizing of the source.

### Format

The output format can be forced globally:

```json
{
  "engine": {
    "format": "png"
  }
}
```

Otherwise the format is, in order: the `fmt` parameter, the
[automatic format](#automatic-format), the source format, then
`engine.default_format`.

### Backends

Operations are handled by backends, tried by ascending `weight` among those
accepting the output content type. A backend that does not support an
operation hands it to the next one.

| Backend    | Description                                                                                                                                                                                                                                    |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `vips`     | [libvips](https://www.libvips.org/), the fastest and least memory hungry. Handles JPEG, PNG, WebP, AVIF, GIF and JXL outputs for every operation but `flat` with GIF, reads HEIC, TIFF, JXL and SVG, keeps animation frames. AVIF requires libvips built with libheif and an AV1 encoder (aom or rav1e). |
| `goimage`  | Pure Go, handles every operation and format                                                                                                                                                                                                    |
| `gifsicle` | Animated GIF `resize` and `thumbnail`, requires the `gifsicle` binary                                                                                                                                                                          |

Without `backends`, only `goimage` is used.

```json
{
  "engine": {
    "backends": {
      "vips": {
        "weight": 0,
        "mimetypes": ["image/jpeg", "image/png", "image/webp", "image/avif"],
        "concurrency": 1
      },
      "gifsicle": {
        "weight": 1,
        "mimetypes": ["image/gif"]
      },
      "goimage": {
        "weight": 2,
        "mimetypes": ["image/jpeg", "image/png", "image/webp", "image/avif", "image/gif", "image/bmp"]
      }
    }
  }
}
```

`concurrency` is the number of libvips threads per image; `0` uses the
libvips default (one per core). `1` gives a better throughput when picfit
serves concurrent requests.

`fast_jpeg_shrink`, enabled by default, decodes JPEG sources at the smallest
scale libjpeg offers above the output size, 1/2, 1/4 or 1/8. libvips alone
keeps a factor of at least 2 for its final resize, which decodes up to 4 times
more pixels for a slightly sharper result: `"fast_jpeg_shrink": false` restores
it. Measured on photos, the output is as close to a Lanczos
reference (SSIM 0.996 or more against 0.997), and requests are faster:

| Source → output            | `false` | `true` (default)   |
| -------------------------- | ------- | ------------------ |
| 6000x4000 → 800 px wide    | 18 req/s, 162 ms CPU | 19 req/s, 141 ms CPU |
| 6000x4000 → 300x300 crop   | 22 req/s, 128 ms CPU | 26 req/s, 105 ms CPU |
| 1920x1280 → 400 px wide    | 134 req/s, 18 ms CPU | 163 req/s, 14 ms CPU |

(8 concurrent requests on 3 cores.)

```json
{
  "engine": {
    "backends": {
      "vips": {
        "mimetypes": ["image/jpeg", "image/png", "image/webp"],
        "fast_jpeg_shrink": false
      }
    }
  }
}
```

libvips does not consider its SVG and JPEG XL codecs safe for untrusted input,
so picfit blocks them unless they are listed in `untrusted_formats`:

```json
{
  "engine": {
    "backends": {
      "vips": {
        "mimetypes": ["image/jpeg", "image/png", "image/webp", "image/jxl"],
        "untrusted_formats": ["svg", "jxl"]
      }
    }
  }
}
```

## Security

### Request signing

To prevent third parties from using your picfit instance, set `secret_key`:
every request must then carry a `sig` parameter, the hexadecimal HMAC-SHA256
or HMAC-SHA1 of the query string (without the leading `?` and without `sig`)
with your secret key. Parameters are sorted by key and URL-encoded.

Both algorithms are accepted by default; the length of the signature tells
them apart (64 characters with SHA-256, 40 with SHA-1).
`signature_algorithms` restricts them, for example once every client uses
SHA-256:

```json
{
  "secret_key": "abcdef",
  "options": {
    "signature_algorithms": ["sha256"]
  }
}
```

```python
import hashlib
import hmac
from urllib.parse import urlencode


def signed_query(key: str, params: dict) -> str:
    query = urlencode(sorted(params.items()), doseq=True)
    sig = hmac.new(key.encode(), query.encode(), hashlib.sha256).hexdigest()
    return f"{query}&sig={sig}"


print(signed_query("abcdef", {"w": 100, "h": 100, "op": "resize"}))
# h=100&op=resize&w=100&sig=7d368693e947cafa685d33374a27763aa144954db5bd98fa4797fd92ca0eb312
```

To check your implementation, use the `signature` command:

```console
$ picfit signature --key=abcdef "w=100&h=100&op=resize"
Query String: w=100&h=100&op=resize
Signature: 954eec9dfa9390f8f4264e15bb95f5f54e6fe953
Signed Query String: w=100&h=100&op=resize&sig=954eec9dfa9390f8f4264e15bb95f5f54e6fe953
```

`--algorithm=sha256` signs with HMAC-SHA256.

The order of the parameters in the URL does not matter: the signature is
always computed on the parameters sorted by key.

Client libraries such as [picfit-go](https://github.com/ulule/picfit-go)
generate signed URLs for you.

### Source URL restrictions

`/display`, `/get` and `/redirect` fetch the address given in `url`. Nothing
is blocked unless you opt in, so a deployment that fetches images from a
private or loopback address keeps working.

```json
{
  "options": {
    "block_private_networks": true,
    "allowed_source_hosts": [
      "images.example.com",
      "*.cdn.example.com"
    ]
  }
}
```

**`block_private_networks`** (default `false`) refuses connections to
loopback, private, link-local and unspecified addresses, and to the well-known
metadata addresses those ranges do not already include (`169.254.169.254` is
link-local; `100.100.100.200` is listed explicitly). Enable it when clients you
do not trust can set `url`.

The check runs in a `net.Dialer` `Control` hook on the address obtained after
DNS resolution, for every connection attempt and every redirect, so a name
rebound to an internal address is still refused. IPv4-mapped IPv6 addresses
are unwrapped. 6to4, Teredo and the well-known NAT64 prefix `64:ff9b::/96` are
checked when they carry a blocked IPv4 address; network-specific NAT64
prefixes are not.

**`allowed_source_hosts`** is an optional list of hostnames or IP addresses.
An empty list does not restrict hosts. Otherwise the `url` host must match an
entry exactly, ignoring case, a trailing dot and any port. An entry starting
with `*.` allows every subdomain: `*.cdn.example.com` allows
`a.cdn.example.com` but not `cdn.example.com`. The allow list does not block
private addresses by itself: combine both options to require a listed host
**and** a public address.

While either option is set, only `http` and `https` URLs are accepted. While
`block_private_networks` is enabled, these fetches ignore `HTTP_PROXY` and
`HTTPS_PROXY`, since the dialer would only see the proxy. Storage backends are
not affected, and `secret_key` remains a separate control.

### Source limits

These options protect picfit from sources too expensive to process. A rejected
source returns `400 Bad Request`.

| Option                         | Description                                                                         |
| ------------------------------ | ----------------------------------------------------------------------------------- |
| `max_source_file_size`         | Maximum size of a source in bytes; it is read up to this size                       |
| `max_animation_frames`         | Maximum number of frames of an animated GIF or WebP                                 |
| `source_timeout`               | Timeout in seconds to download a source from its URL or a `base_url`, `10` by default |
| `max_image_dimensions`         | Maximum `width` and `height` of a source                                            |
| `max_image_pixels`             | Maximum number of pixels (width × height), which drives the memory needed to decode |

```json
{
  "options": {
    "max_source_file_size": 20000000,
    "max_animation_frames": 300,
    "source_timeout": 5,
    "max_image_pixels": 50000000,
    "max_image_dimensions": {
      "width": 20000,
      "height": 20000
    }
  }
}
```

With this configuration a 3746×5630 photo (21 Mpx) is accepted and a
10000×10000 image (100 Mpx) is rejected. A per-side limit also rejects
ordinary portrait or panoramic photos, so prefer `max_image_pixels`, with a
generous `max_image_dimensions` to reject absurd aspect ratios.

Dimensions are read from the image header before any processing; when a limit
is configured, a source whose header cannot be read is rejected, and the
dimensions of HEIC, JPEG XL and SVG sources are read with libvips.

### Allowed sizes

To restrict the sizes picfit generates, list them in `allowed_sizes`. A size
without width or height allows requests that omit it to keep the aspect ratio.

```json
{
  "options": {
    "allowed_sizes": [
      {"width": 1920, "height": 1080},
      {"width": 720, "height": 480},
      {"width": 480}
    ]
  }
}
```

### IP address restriction

Access to the upload, stats, health, delete, pprof and `POST /display`
endpoints can be restricted to a list of IP addresses:

```json
{
  "options": {
    "allowed_ip_addresses": ["127.0.0.1"]
  }
}
```

Without `allowed_ip_addresses`, these endpoints are open to every client once
enabled.

The client IP address is the address of the connection. Behind a reverse
proxy, list the proxy's addresses or CIDR ranges in `trusted_proxies`: the
`X-Forwarded-For` and `X-Real-IP` headers are read only on the requests coming
from them, since any client can send these headers.

```json
{
  "options": {
    "allowed_ip_addresses": ["10.0.0.12"],
    "trusted_proxies": ["10.0.0.0/8"]
  }
}
```

### CORS

```json
{
  "allowed_origins": ["*.example.com"],
  "allowed_methods": ["GET", "HEAD"],
  "allowed_headers": ["Content-Type", "Authorization", "Accept", "Accept-Encoding", "Accept-Language"]
}
```

## Options

### Upload

Upload is disabled by default. **Exposing `/upload` without protection is not
safe**: restrict it, for instance to your local network in your reverse proxy
or with `allowed_ip_addresses`.

```json
{
  "storage": {
    "src": {
      "type": "[STORAGE]"
    }
  },
  "options": {
    "enable_upload": true
  }
}
```

The file field must be named `data`. With [HTTPie](https://httpie.io/):

```sh
http -f POST localhost:3001/upload data@myimage.png
```

The response contains the uploaded image information in JSON.

### Deletion

Deletion is disabled by default:

```json
{
  "options": {
    "enable_delete": true,
    "enable_cascade_delete": true
  }
}
```

Delete an image uploaded at `/foo/bar.png`:

```
DELETE http://localhost:3001/foo/bar.png
```

or one of its generated images:

```
DELETE http://localhost:3001/display/thumbnail/100x100/foo/bar.png
```

With `enable_cascade_delete`, each generated image is linked to its source in
the key/value store, and deleting the source also deletes its generated
images.

### Concurrency limiter

The number of transformations running at the same time is limited, by default
to the number of CPUs available to picfit (`GOMAXPROCS`), and the limit
applies to every operation but `noop`. When all slots are busy, requests wait
until a slot is freed or the request is cancelled: under a load larger than
the CPUs can handle, the latency and the memory stay bounded instead of
growing with every request. The download of the source does not take a slot.

```json
{
  "options": {
    "max_processor_concurrent": 10,
    "max_processor_concurrent_operations": ["resize", "thumbnail", "fit"]
  }
}
```

`max_processor_concurrent: 0` disables the limiter.

### Timeouts

The server closes the connections of the clients too slow to send their
request, and finishes its work before it stops:

| Option                | Default | Description                                                                                 |
| --------------------- | ------- | ------------------------------------------------------------------------------------------- |
| `read_header_timeout` | `10`    | Seconds to receive the headers of a request, `0` to use `read_timeout`                      |
| `read_timeout`        | `60`    | Seconds to receive a whole request, the body of an upload included, `0` for no limit        |
| `idle_timeout`        | `620`   | Seconds an idle keep-alive connection stays open, `0` to use `read_timeout`                 |
| `shutdown_timeout`    | `30`    | Seconds left at shutdown to the requests in progress, and to the images still being stored  |

Raise `read_timeout` if large files are uploaded over slow connections. Keep
`idle_timeout` above the one of your load balancer, which otherwise answers
`502` from time to time.

On `SIGTERM` or `SIGINT`, picfit refuses new connections and waits up to
`shutdown_timeout`; a second signal stops it at once. The orchestrator must
wait as long before killing it: `docker stop` waits 10 seconds by default
(`docker stop -t 30`), Kubernetes 30 (`terminationGracePeriodSeconds`).

### Other options

| Option               | Default          | Description                                                                        |
| -------------------- | ---------------- | ---------------------------------------------------------------------------------- |
| `transform_timeout`  | `10`             | Timeout in seconds of an image transformation                                      |
| `mimetype_detector`  | `extension`      | How the type of a source URL is detected: `extension`, `sniff` or `fastimage`      |
| `default_user_agent` | `picfit/version` | `User-Agent` header used to fetch sources                                          |
| `free_memory_interval` | `10`           | Seconds between the returns to the system of the memory freed by libvips (`malloc_trim`, glibc only), `0` disables them |

## Monitoring

| Option              | Endpoint        | Description                                                        |
| ------------------- | --------------- | ------------------------------------------------------------------ |
| always on           | `/healthcheck`  | Liveness probe                                                     |
| `enable_stats`      | `/sys/stats`    | Response times, status code counts…                                |
| `enable_health`     | `/sys/health`   | Go runtime information (memory, allocations…)                      |
| `enable_prometheus` | `/metrics`      | [Prometheus](https://prometheus.io/) metrics                       |
| `enable_pprof`      | `/debug/pprof/` | [pprof](https://pkg.go.dev/net/http/pprof) profiles                |

These options are set under `options`:

```json
{
  "options": {
    "enable_stats": true,
    "enable_health": true,
    "enable_prometheus": true,
    "enable_pprof": true
  }
}
```

Among the Prometheus metrics:

- `picfit_stage_seconds{stage}`: the duration of each stage of a processing,
  `fetch` (source download), `check` (header and limits), `wait` (concurrency
  limiter), `detect` (faces), `transform` and `store`
- `picfit_face_detections_total{result}`: the [face detections](#face-detection),
  by result: `found`, `none` or `error`
- `picfit_operation_seconds{operation,backend,content_type}`: the duration of
  each operation
- `picfit_source_image_pixels{format}`: the size of the sources
- `picfit_coalesced_requests_total`: the requests which shared the processing
  of an identical request
- `picfit_output_bytes{format}`: the size of the processed images
- `picfit_limiter_slots`, `picfit_limiter_running`, `picfit_limiter_waiting`:
  the [concurrency limiter](#concurrency-limiter) size, the transformations
  holding a slot and those waiting for one. Waiting transformations with idle
  CPUs call for a higher `max_processor_concurrent`

With pprof enabled:

```sh
go tool pprof http://localhost:3001/debug/pprof/heap      # heap profile
go tool pprof http://localhost:3001/debug/pprof/profile   # 30-second CPU profile
go tool pprof http://localhost:3001/debug/pprof/block     # blocking profile
curl -o trace.out "http://localhost:3001/debug/pprof/trace?seconds=5"
```

### Logging

Logs are written to the standard output. The level is `debug` by default:

```json
{
  "logger": {
    "level": "info"
  }
}
```

Levels are `debug`, `info`, `warning` and `error`. `"debug": true` enables
debug mode.

### Sentry

Errors are reported to [Sentry](https://sentry.io/) when a DSN is set:

```json
{
  "sentry": {
    "dsn": "[YOUR_SENTRY_DSN]",
    "tags": {
      "env": "production"
    }
  }
}
```

## Benchmark

picfit against [imgproxy](https://github.com/imgproxy/imgproxy), both built
on libvips 8.18, on the same 3 vCPUs (Intel Xeon 2.1 GHz), one server at a time.
Each request has a unique source URL, so that no request is served from the
work done for another one. Each figure is a 15-second run, after a 3-second
warm-up.

Each cell gives **picfit / imgproxy**; the ratio is picfit's requests per
second over imgproxy's, above 1 when picfit is faster.

| Scenario | Concurrency | Requests/s | Ratio | CPU per request | p95 latency | Peak RSS | Output size |
| --- | --- | --- | --- | --- | --- | --- | --- |
| JPEG 24 MP → 800 px | 1 | 10.1 / 9.8 | 1.04 | 106 / 113 ms | 102 / 107 ms | 197 / 183 MB | 40.1 / 40.3 kB |
|  | 8 | 28.2 / 25.8 | 1.09 | 101 / 113 ms | 318 / 398 ms | 255 / 237 MB | 40.1 / 40.3 kB |
| JPEG 24 MP → 300×300 crop | 1 | 12.8 / 11.6 | 1.10 | 83 / 95 ms | 83 / 92 ms | 164 / 158 MB | 12.7 / 12.9 kB |
|  | 8 | 34.7 / 30.9 | 1.12 | 81 / 94 ms | 259 / 331 ms | 222 / 199 MB | 12.7 / 12.9 kB |
| JPEG 24 MP → WebP 800 px | 1 | 7.6 / 7.3 | 1.04 | 138 / 147 ms | 135 / 142 ms | 191 / 184 MB | 24.0 / 24.2 kB |
|  | 8 | 20.8 / 20.0 | 1.04 | 135 / 148 ms | 429 / 540 ms | 251 / 243 MB | 24.0 / 24.2 kB |
| JPEG 24 MP → AVIF 800 px | 1 | 7.2 / 6.8 | 1.07 | 194 / 158 ms | 144 / 154 ms | 230 / 218 MB | 25.7 / 41.2 kB |
|  | 8 | 14.8 / 18.5 | 0.80 | 191 / 160 ms | 619 / 579 ms | 313 / 291 MB | 25.7 / 41.2 kB |
| JPEG 2.5 MP → 400 px | 1 | 126.7 / 121.4 | 1.04 | 10 / 9 ms | 9 / 9 ms | 117 / 121 MB | 16.0 / 16.1 kB |
|  | 8 | 246.5 / 245.6 | 1.00 | 10 / 11 ms | 41 / 42 ms | 119 / 127 MB | 16.0 / 16.1 kB |
| JPEG 2.5 MP → 300×300 smart crop | 1 | 68.5 / 63.7 | 1.07 | 17 / 16 ms | 16 / 17 ms | 117 / 114 MB | 12.6 / 12.8 kB |
|  | 8 | 86.1 / 69.8 | 1.23 | 26 / 35 ms | 109 / 145 ms | 120 / 122 MB | 12.6 / 12.8 kB |
| PNG 4 MP, alpha → 500 px | 1 | 8.3 / 8.6 | 0.96 | 158 / 142 ms | 134 / 122 ms | 232 / 234 MB | 162.5 / 170.9 kB |
|  | 8 | 18.1 / 20.8 | 0.87 | 155 / 142 ms | 501 / 489 ms | 265 / 308 MB | 162.5 / 170.9 kB |
| WebP 3.8 MP → 600 px | 1 | 24.7 / 21.1 | 1.17 | 52 / 59 ms | 43 / 49 ms | 194 / 179 MB | 17.0 / 17.2 kB |
|  | 8 | 52.6 / 53.6 | 0.98 | 51 / 55 ms | 175 / 200 ms | 207 / 220 MB | 17.0 / 17.2 kB |
| GIF, 37 frames → 200 px | 1 | 2.7 / 2.0 | 1.34 | 461 / 515 ms | 388 / 511 ms | 179 / 182 MB | 861.4 / 860.8 kB |
|  | 8 | 6.2 / 5.1 | 1.21 | 457 / 554 ms | 1444 / 1879 ms | 206 / 234 MB | 861.4 / 860.8 kB |

Output sizes match, but for two formats:

- AVIF: imgproxy's default encoder speed is faster than picfit's
  [effort](#encoder-effort) 2: its files are 60 % bigger, for 20 % less CPU.
- PNG: picfit filters the rows, for files 5 % smaller.

picfit b0e762f (the repository's Docker image) and imgproxy 4.0.27 (its
`ghcr.io/imgproxy/imgproxy` image), December 2026. The quality is 80 for both;
picfit's other settings are the defaults, so the concurrency limiter allows
one transformation per CPU.

### Running the benchmark

[`benchmark/`](benchmark) holds what produced the table: the source images
generator, the load generator, picfit's configuration and the script running
both servers. It needs Linux, Docker, Go, Python 3 with Pillow and numpy, and
4 CPUs: 3 for the servers and 1 for the load generator.

```sh
docker build -t picfit:bench .
sudo python3 benchmark/run.py --picfit-image picfit:bench
```

The script generates the source images on the first run, runs every scenario
with 1 and 8 concurrent requests, writes `benchmark/results.json` and prints
a table. `--cpus`, `--load-cpu`, `--duration` and `--concurrency` change the
set-up; scenario names, such as `jpg24mp_avif800`, run only these. It reads the
servers' CPU time and memory in `/proc`, hence `sudo`.

## Deployment

Run picfit behind a CDN, or behind [Varnish](https://varnish-cache.org/) for
smaller deployments ([example configuration](docs/default.vcl)).

The [Docker image](#docker) is the simplest way to deploy it. Ansible
provisioning files are also available in [`provisioning`](provisioning).

## Ecosystem

### Clients

- [picfit-go](https://github.com/ulule/picfit-go): Go client to generate
  signed URLs

### In production

- [Ulule](https://www.ulule.com): a European crowdfunding platform

### Inspirations

- [pilbox](https://github.com/agschwender/pilbox)
- [thumbor](https://github.com/thumbor/thumbor)
- [trousseau](https://github.com/oleiade/trousseau)

Thanks to these beautiful projects.

## Contributing

Issues and pull requests are welcome on
[GitHub](https://github.com/thoas/picfit/issues).

```sh
make test     # run the tests
make lint     # run the linters
```

## License

picfit is released under the [MIT License](LICENSE).
