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

- **Operations**: resize, thumbnail (with focal point and smart crop), fit with
  padding, flip, rotate, blur, overlays, chainable in a single request.
- **Formats**: JPEG, PNG, GIF, WebP, AVIF, BMP and JPEG XL output; HEIC, TIFF
  and SVG input; animated GIF and WebP are preserved.
- **Responsive images**: automatic format negotiation (`Accept` header),
  device pixel ratio and Client Hints.
- **Fast backends**: [libvips](https://www.libvips.org/), pure Go and gifsicle.
- **Storages**: file system, Amazon S3, DigitalOcean Spaces, Google Cloud
  Storage, through [gostorages](https://github.com/ulule/gostorages).
- **Key/value stores**: in-memory cache, Redis, Redis Cluster and Redis with
  replicas, through [gokvstores](https://github.com/ulule/gokvstores).
- **Security**: signed URLs, SSRF protection, source size and dimension limits,
  allowed sizes, IP restrictions.
- **Operations-friendly**: Prometheus metrics, Sentry, pprof, health checks,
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
for every tag. They ship libvips, the HEIC and AVIF codecs and gifsicle.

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

### Environment variables

Every setting can be given by an environment variable, which wins over the
configuration file: `PICFIT_` followed by its key in upper case, dots and
dashes replaced by underscores. Lists are comma-separated; lists of objects
(`options.allowed_sizes`…) and maps (`sentry.tags`) are given in JSON. Without
a configuration file, the settings come from the environment alone.

```sh
PICFIT_SECRET_KEY=s3cr3t
PICFIT_PORT=3001
PICFIT_KVSTORE_TYPE=cache
PICFIT_STORAGE_SRC_TYPE=s3
PICFIT_STORAGE_SRC_BUCKET_NAME=images
PICFIT_STORAGE_DST_LOCATION=thumbnails
PICFIT_ALLOWED_ORIGINS=https://a.example.com,https://b.example.com
PICFIT_KVSTORE_REDIS_CLUSTER_ADDRS=10.0.0.1:6379,10.0.0.2:6379
PICFIT_OPTIONS_ALLOWED_SIZES='[{"width": 100, "height": 100}, {"width": 400}]'
PICFIT_SENTRY_TAGS='{"env": "production"}'
```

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
      "acl": "[ACL]",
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

`[ACL]` is one of `private`, `public-read`, `public-read-write`,
`authenticated-read`, `bucket-owner-read`, `bucket-owner-full-control`.
`[REGION_NAME]` is an AWS region such as `eu-west-1`.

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
    "redis": {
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
      "acl": "[ACL]",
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
      "acl": "[ACL]",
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

A resize followed by a rotation:

```
http://localhost:3001/display?path=path/to/file.png&op=resize&w=100&h=100&op=op:rotate+deg:180
```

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
- `status_code` is the status of the response, `200` by default.

A URL refused by the [source URL restrictions](#source-url-restrictions) keeps
its error. `get` and `redirect` are not concerned since they return the
location of a stored image.

## Operations

| `op`        | Description                                                         |
| ----------- | ------------------------------------------------------------------- |
| `noop`      | Keeps the image as is                                               |
| `resize`    | Resizes to `w` x `h`; a `0` dimension keeps the aspect ratio        |
| `thumbnail` | Resizes and crops to exactly `w` x `h`                              |
| `fit`       | Scales down to fit in `w` x `h`, optionally padded                  |
| `flip`      | Flips horizontally or vertically                                    |
| `rotate`    | Rotates by `deg` degrees                                            |
| `effect`    | Applies a `filter`                                                  |
| `flat`      | Draws images on the result of the previous operation                |

### Thumbnail

Scales the image and crops it to the requested width and height.

- `w`, `h`: size of the thumbnail
- `focal`: point of the image to keep in view, `x,y` from `0` (left, top) to
  `1` (right, bottom); the center by default
- `gravity`: part of the image kept when there is no `focal`, `center` by
  default: `north`, `south`, `east`, `west`, `northeast`, `northwest`,
  `southeast`, `southwest`, `smart` (the most interesting area, detected by
  libvips) or `entropy` (the area with the most details)

The part kept is the largest one of the requested shape, as centered on the
focal point as the image allows: `focal=0.3,0.6` keeps a face on the left of a
landscape in a square thumbnail. `smart` and `entropy` require the `vips`
backend.

### Fit

Scales the image down to fit in the requested width and height, keeping its
aspect ratio. It never scales the image up.

- `w`, `h`: maximum size of the image
- `extend`: `1` pads the result to exactly `w` x `h`
- `bg`: color of the padding, `RRGGBB` or `RRGGBBAA`; transparent by default
  for formats with an alpha channel, white for JPEG and BMP
- `gravity`: position of the image in the padding, `center` by default

`/display?path=photo.jpg&op=fit&w=400&h=400&extend=1&bg=ffffff` returns a
400x400 image with the photo centered on a white background.

### Flip

- `pos`: `h` flips horizontally (left to right), `v` vertically (top to bottom)

### Rotate

- `deg`: rotation degree

### Effect

- `filter`: `blur`

### Flat

Draws one or more images on the result of the previous operation. It can only
be used with [multiple operations](#multiple-operations).

- `path`: foreground image path, can be repeated
- `pos`: destination rectangle
- `color`: foreground color in hex (without `#`), transparent by default

See [docs/flat.md](docs/flat.md) for details.

## Methods

### Display

Returns the image, for use in an `img` tag. The generated image is stored
asynchronously in the destination storage. `Content-Type` and
`Last-Modified` headers are set so that the response can be cached.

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

### Upload

`POST /upload` stores a file in the source storage. It is disabled by
default, see [Upload](#upload-1).

### Delete

`DELETE /{path}` deletes an image. It is disabled by default, see
[Deletion](#deletion).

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

`jpeg_quality`, `webp_quality` and `png_compression` set it per format.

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
every request must then carry a `sig` parameter, the hexadecimal HMAC-SHA1 of
the query string (without the leading `?` and without `sig`) with your secret
key. Parameters are sorted by key and URL-encoded.

```python
import hashlib
import hmac
from urllib.parse import urlencode


def signed_query(key: str, params: dict) -> str:
    query = urlencode(sorted(params.items()), doseq=True)
    sig = hmac.new(key.encode(), query.encode(), hashlib.sha1).hexdigest()
    return f"{query}&sig={sig}"


print(signed_query("abcdef", {"w": 100, "h": 100, "op": "resize"}))
# h=100&op=resize&w=100&sig=954eec9dfa9390f8f4264e15bb95f5f54e6fe953
```

To check your implementation, use the `signature` command:

```console
$ picfit signature --key=abcdef "w=100&h=100&op=resize"
Query String: w=100&h=100&op=resize
Signature: 954eec9dfa9390f8f4264e15bb95f5f54e6fe953
Signed Query String: w=100&h=100&op=resize&sig=954eec9dfa9390f8f4264e15bb95f5f54e6fe953
```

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
| `source_timeout`               | Timeout in seconds to download a source from its URL, `10` by default               |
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

Access to the upload, stats, health, delete and pprof endpoints can be
restricted to a list of IP addresses:

```json
{
  "options": {
    "allowed_ip_addresses": ["127.0.0.1"]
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

Heavy operations can be limited in number running at the same time. When all
slots are busy, requests wait until a slot is freed or the request is
cancelled.

```json
{
  "options": {
    "max_processor_concurrent": 10,
    "max_processor_concurrent_operations": ["resize", "thumbnail", "fit"]
  }
}
```

### Other options

| Option               | Default          | Description                                                                        |
| -------------------- | ---------------- | ---------------------------------------------------------------------------------- |
| `transform_timeout`  | `10`             | Timeout in seconds of an image transformation                                      |
| `mimetype_detector`  | `extension`      | How the type of a source URL is detected: `extension`, `sniff` or `fastimage`      |
| `default_user_agent` | `picfit/version` | `User-Agent` header used to fetch sources                                          |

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
