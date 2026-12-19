picfit
======

.. image:: docs/logo/picfit-horizontal-light.svg#gh-light-mode-only
    :alt: picfit
    :width: 360

.. image:: docs/logo/picfit-horizontal-dark.svg#gh-dark-mode-only
    :alt: picfit
    :width: 360

picfit is a reusable Go server to manipulate images (resize, thumbnail, etc.).

It will act as a proxy on your storage engine and will be
served ideally behind an HTTP cache system like varnish_.

It supports multiple `storage backends <https://github.com/ulule/gostorages>`_
and multiple `key/value stores <https://github.com/ulule/gokvstores>`_.

Installation
============

Build it
--------

1. Make sure you have a Go language compiler and git installed.
2. Make sure you have the following go system dependencies in your $PATH: bzr, svn, hg, git
3. Ensure your GOPATH_ is properly set.
4. Download it:

::

    git clone https://github.com/thoas/picfit.git

4. Install `libvips <https://www.libvips.org/>`_ >= 8.16 and ``pkg-config``
   (``brew install vips pkg-config`` on macOS, ``apt install libvips-dev`` on Debian trixie)
5. Run ``make build``

You have now a binary version of picfit in the ``bin`` directory which
fits perfectly with your architecture.

picfit has also a Docker integration to built a unix binary without having to install it

::

    make docker-build

Debian and Ubuntu
-----------------

We will provide Debian package when we will be completely stable ;)

Configuration
=============

Configuration should be stored in a readable file and in JSON format, or given by environment
variables (see `below <#environment-variables>`_).

The location of the configuration is specified by --config or the PICFIT_CONFIG_PATH environment variable.

``config.json``

.. code-block:: json

    {
      "kvstore": {
        "type": "[KVSTORE]"
      },
      "storage": {
        "src": {
          "type": "[STORAGE]"
        }
      }
    }

``[KVSTORE]`` can be:

- **redis** - generated keys stored in Redis_, see `below <#store-images-on-amazon-s3-keys-in-redis-and-shard-filename>`_ how you can customize connection parameters
- **cache** - generated keys stored in an in-memory cache
- **redis-cluster** - generated keys stored in `Redis cluster <https://redis.io/topics/cluster-tutorial>`_
- **redis-roundrobin** - generated keys stored in Redis_, using multiple replicas to read keys, picfit will automatically detects a write error and round robin to the primary

``[STORAGE]`` can be:

- **fs** - generated images stored in your File system
- **http+fs** - generated images stored in your File system and loaded using HTTP protocol
- **s3** - generated images stored in Amazon S3
- **dos3** - generated images stored in DigitalOcean S3
- **gcs** - generated images stored in Google Cloud Storage
- **http+s3** - generated images stored in Amazon S3 and loaded using HTTP protocol
- **http+dos3** - generated images stored in DigitalOcean S3 and loaded using HTTP protocol

Environment variables
---------------------

Every setting can also be given by an environment variable, which wins over the configuration
file: ``PICFIT_`` then its key in upper case, its dots and dashes as underscores. A list is
given comma-separated, a list of objects (``options.allowed_sizes``…) or a map
(``sentry.tags``) in JSON. Without a configuration file, the settings come from the
environment variables alone.

.. code-block:: sh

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

Basic
-----

* no key/value store
* no image storage
* images are given in absolute url

``config.json``

.. code-block:: json

    {
      "port": 3001
    }

Images are generated on the fly at each request.

Store images on file system and keys in an in-memory cache
----------------------------------------------------------

* key/value in-memory store
* file system storage

An image is generated from your source storage (``src``) and uploaded
asynchronously to this storage.

A unique key is generated and stored in a in-memory key/value store to process
a request only once.

``config.json``

.. code-block:: json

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

Store images on DigitalOcean S3
-----------------------------------------------------------

It's mostly the same as Amazon S3 storage, the difference are accepted regions
So, regions can be:

- nyc1
- nyc2
- nyc3
- ams2
- ams3
- sfo1
- sfo2
- sgp1
- lon1
- fra1
- tor1
- blr1

Store images on Amazon S3, keys in Redis and shard filename
-----------------------------------------------------------

* key/value store provided by Redis
* Amazon S3 storage
* shard filename

``config.json``

.. code-block:: json

    {
      "kvstore": {
        "type": "redis",
        "redis": {
          "host": "127.0.0.1",
          "port": 6379,
          "password": "",
          "db": 0
        }
      },
      "port": 3001,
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

Keys will be stored on Redis_, (you better need to setup persistence_).

Image files will be loaded and stored on Amazon S3 at the location ``path/to/directory``
in the bucket ``[BUCKET_NAME]``.

``[ACL]`` can be:

- private
- public-read
- public-read-write
- authenticated-read
- bucket-owner-read
- bucket-owner-full-control

``[REGION_NAME]`` can be:

- us-gov-west-1
- us-east-1
- us-west-1
- us-west-2
- eu-west-1
- eu-central-1
- ap-southeast-1
- ap-southeast-2
- ap-northeast-1
- sa-east-1
- cn-north-1

**Filename** will be sharded:

- ``depth`` - 2 directories
- ``width`` - 1 letter for each directory
- ``restonly`` - true, filename won't contain characters in sharding path

Example:

``06102586671300cd02ae90f1faa16897.png`` will become ``0/6/102586671300cd02ae90f1faa16897.jpg``

with restonly=false it would become ``0/6/06102586671300cd02ae90f1faa16897.jpg``

It would be useful if you are using the file system storage backend.

Load images from file system and store them in Amazon S3, keys on Redis cluster
-------------------------------------------------------------------------------

* key/value store provided by Redis cluster
* File system to load images
* Amazon S3 storage to process images

``config.json``

.. code-block:: json

    {
      "kvstore": {
        "type": "redis-cluster",
        "redis": {
          "addrs": [
            "127.0.0.1:6379"
          ],
          "password": "",
        }
      },
      "port": 3001,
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

You will be able to load and store your images from different storages backend.

In this example, images will be loaded from the file system storage
and generated to the Amazon S3 storage.

Keys stored in Redis with multiple replicas
-------------------------------------------

* key/value store provided by Redis with replicas

``config.json``

.. code-block:: json

    {
      "kvstore": {
        "type": "redis-roundrobin",
        "redis-roundrobin": {
          "addrs": [
            "redis://127.0.0.1:6379?db=0",
            "redis://127.0.0.1:6380?db=0"
          ]
        }
      },
      "port": 3001
    }

Load images from storage backend base url, store them in Amazon S3, keys prefixed on Redis
------------------------------------------------------------------------------------------

* key/value store provided by Redis
* File system to load images using HTTP method
* Amazon S3 storage to process images

``config.json``

.. code-block:: json

    {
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
      "port": 3001,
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

In this example, images will be loaded from the file system storage
using HTTP with ``base_url`` option and generated to the Amazon S3 storage.

Keys will be stored on Redis_ using the prefix ``dummy:``.

Running
=======

To run the application, issue the following command:

::

    $ picfit -c config.json

By default, this will run the application on port 3001 and
can be accessed by visiting:

::

    http://localhost:3001

The port number can be configured with ``port`` option in your config file.

To see a list of all available options, run:

::

    $ picfit --help

Usage
=====

General parameters
------------------

Parameters to call the picfit service are:

.. code-block:: html

    <img src="http://localhost:3001/{method}?url={url}&path={path}&w={width}&h={height}&upscale={upscale}&sig={sig}&op={operation}&fmt={format}&q={quality}&deg={degree}&pos={position}&filter={filter}&focal={focal}&gravity={gravity}&extend={extend}&bg={bg}&dpr={dpr}&preset={preset}&max_bytes={max_bytes}&filename={filename}&attachment={attachment}"

- **path** - The filepath to load the image using your source storage
- **operation** - The operation to perform, see Operations_
- **sig** - The signature key which is the representation of your query string and your secret key, see Security_
- **method** - The method to perform, see Methods_
- **url** - The url of the image to generate (not required if ``path`` provided)
- **url_b64** - The url of the image encoded in URL-safe base64, with or without padding, instead of ``url``:
  the url does not need to be escaped in the query string, and proxies cannot alter it
- **width** - The desired width of the image, if ``0`` is provided the service will calculate the ratio with ``height``
- **height** - The desired height of the image, if ``0`` is provided the service will calculate the ratio with ``width``
- **upscale** - If your image is smaller than your desired dimensions, the service will upscale it by default to fit your dimensions, you can disable this behavior by providing ``0``
- **format** - The output format to save the image, by default the format will be the source format (a ``GIF`` image source will be saved as ``GIF``),  see Formats_
- **quality** - The quality to save the image, by default the quality will be the highest possible, it will be only applied on ``JPEG`` format
- **degree** - The degree (``90``, ``180``, ``270``) to rotate the image
- **position** - The position to flip the image
- **filter** - The filter for the effect operation (``blur``)
- **focal** - The point a thumbnail keeps in view when it crops, see Thumbnail_
- **gravity** - The part of the image kept by ``thumbnail``, or where ``fit`` places it with ``extend``, see Thumbnail_
- **extend** - Pads the result of ``fit`` to the exact requested dimensions, see Fit_
- **bg** - The color of the area added by ``extend``, ``RRGGBB`` or ``RRGGBBAA``
- **dpr** - The device pixel ratio, between ``0`` and ``5``, which multiplies ``w`` and ``h``: ``w=100&dpr=2`` generates a 200 pixels wide image for high density screens, see also `Client Hints`_
- **preset** - Named sets of parameters, separated by commas, see Presets_
- **max_bytes** - The maximum size of the result in bytes: the quality is lowered until the result fits,
  down to ``10``, for the JPEG, WebP, AVIF and JPEG XL outputs. When even the lowest quality is too large,
  the smallest result is returned
- **filename** - The file name of the ``Content-Disposition`` header of ``display``, without extension:
  the extension of the output format is appended
- **attachment** - ``1`` asks the browser to download the image (``Content-Disposition: attachment``)
  instead of displaying it. ``filename`` and ``attachment`` are not part of the cache key

To use this service, include the service url as replacement
for your images, for example:

.. code-block:: html

    <img src="https://www.google.fr/images/srpr/logo11w.png" />

will become:

.. code-block:: html

    <img src="http://localhost:3001/display?url=https%3A%2F%2Fwww.google.fr%2Fimages%2Fsrpr%2Flogo11w.png&w=100&h=100&op=resize&upscale=0"

This will retrieve the image used in the ``url`` parameter and resize it
to 100x100.

Using source storage
--------------------

If an image is stored in your source storage at the location ``path/to/file.png``,
then you can call the service to load this file:

.. code-block:: html

    <img src="http://localhost:3001/display?w=100&h=100&path=path/to/file.png&op=resize"

    or

    <img src="http://localhost:3001/display/resize/100x100/path/to/file.png"

Formats
=======

picfit currently supports the following image formats:

- ``image/jpeg`` with the keyword ``jpg`` or ``jpeg``
- ``image/png`` with the keyword ``png``
- ``image/gif`` with the keyword ``gif``
- ``image/bmp`` with the keyword ``bmp``
- ``image/webp`` with the keyword ``webp``
- ``image/avif`` with the keyword ``avif``
- ``image/jxl`` (JPEG XL) with the keyword ``jxl``, with the ``vips`` backend only and
  once enabled in ``untrusted_formats``, see Backends_

The ``vips`` backend also reads these formats, which picfit does not write:
the result uses the ``fmt`` parameter or ``default_format`` (``png`` by default).

- ``image/heic`` and ``image/heif``, photos of recent phones, they require the
  ``libheif-plugin-libde265`` package
- ``image/tiff``
- ``image/vnd.microsoft.icon`` (ICO), converted from its largest image, PNG or bitmap, with every backend
- ``image/svg+xml``, rendered by librsvg which does not load external resources,
  once enabled in ``untrusted_formats``, see Backends_

Animated GIF and WebP sources keep their frames with the ``vips`` backend when
the output is GIF or WebP, for the ``resize``, ``thumbnail`` and ``fit`` operations.
``extend``, the ``smart`` and ``entropy`` gravities and the other operations use the first frame.

Automatic format
----------------

picfit can serve the most efficient format each client supports,
as told by its ``Accept`` header, when the request has no ``fmt`` parameter:

``config.json``

.. code-block:: json

    {
      "engine": {
        "auto_formats": ["avif", "webp"]
      }
    }

The first format of the list explicitly accepted by the client is used (``image/*``
does not count), the source format otherwise. The format is part of the cache key and
responses carry a ``Vary: Accept`` header, so that a CDN stores a version per format.
Animated GIF sources keep their format. ``auto_formats`` is ignored when ``engine.format`` is set.

Presets
-------

A preset is a named set of parameters, written as a query string:

``config.json``

.. code-block:: json

    {
      "options": {
        "presets": {
          "thumb": "op=thumbnail&w=200&h=200&gravity=smart",
          "webp": "fmt=webp&q=80"
        }
      }
    }

``/display?url=...&preset=thumb`` is the same as ``/display?url=...&op=thumbnail&w=200&h=200&gravity=smart``.

- Several presets are separated by commas: ``preset=thumb,webp``. A preset overrides
  the presets before it.
- The parameters of the request override the presets: ``preset=thumb&w=100``.
- Preset names are case insensitive. A preset cannot set ``url``, ``path``, ``sig``,
  ``force`` or ``preset``. An unknown preset returns a ``400 Bad Request``.
- The signature of a signed request covers the ``preset`` parameter, not its content.
  The cache key covers the content: changing a preset generates new images.

With ``only_presets``, a request can only have ``url`` or ``path``, ``preset``, ``sig`` and ``force``:
the images generated are limited to the presets, even without signing the requests.

.. code-block:: json

    {
      "options": {
        "only_presets": true,
        "presets": {"thumb": "op=thumbnail&w=200&h=200"}
      }
    }

Client Hints
------------

With ``enable_client_hints``, picfit reads the `Client Hints
<https://developer.mozilla.org/en-US/docs/Web/HTTP/Client_hints>`__ the browsers send:

- ``Sec-CH-DPR`` (or ``DPR``) is used as ``dpr`` when the request has none.
- ``Sec-CH-Width`` (or ``Width``), the width in physical pixels the image is displayed at,
  is used as ``w`` when the request has no ``w`` and no ``h``. The device pixel ratio
  is not applied again.

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_client_hints": true
      }
    }

Responses carry ``Accept-CH`` and ``Vary`` headers for these hints, so that a CDN stores a
version per value. Browsers send the hints to another origin only when the page delegates them,
for example with ``<meta http-equiv="Delegate-CH" content="sec-ch-dpr https://picfit.example.com; sec-ch-width https://picfit.example.com">``,
and ``Sec-CH-Width`` only for images with a ``sizes`` attribute. The DPR is rounded to two
decimals and capped to ``5``.

Fallback image
--------------

``display`` can return a fallback image when the source cannot be retrieved: a missing file,
an unreachable url or an error status. The fallback image goes through the requested operations
and format, it is not stored and is served with ``Cache-Control: no-cache``.

``config.json``

.. code-block:: json

    {
      "options": {
        "fallback_image": {
          "path": "/etc/picfit/placeholder.png",
          "status_code": 404
        }
      }
    }

- ``path`` is a file on the local filesystem, read at startup.
- ``url`` is the url of the image when ``path`` is empty, downloaded once at startup.
  Its format comes from its ``Content-Type``, or else from its extension.
- ``status_code`` is the status of the response, ``200`` by default.

A url refused by `Source URL restrictions`_ keeps its error, and ``get`` and ``redirect``
are not concerned since they return the location of a stored image.

Operations
==========

Noop
----

This operation will keep the actual size of the image without doing anything.

You have to pass the ``noop`` value to the ``op`` parameter to use this operation.

Resize
------

This operation will able you to resize the image to the specified width and height.

If width or height value is 0, the image aspect ratio is preserved.

-  **w** - The desired image's width
-  **h** - The desired image's height

You have to pass the ``resize`` value to the ``op`` parameter to use this operation.

Thumbnail
---------

Thumbnail scales the image up or down using the specified resample filter,
crops it to the specified width and height and returns the transformed image.

-  **w** - The desired width of the image
-  **h** - The desired height of the image
-  **focal** - The point of the image to keep in view, ``x,y`` from ``0``
   (left, top) to ``1`` (right, bottom); its center by default
-  **gravity** - The part of the image kept by the crop when there is no ``focal``, ``center`` by default:
   ``north``, ``south``, ``east``, ``west``, ``northeast``, ``northwest``, ``southeast``, ``southwest``,
   ``smart`` (the most interesting area, as detected by libvips) or ``entropy`` (the area with the most details)

The part kept is the largest one of the shape asked, as centered on the
focal point as the image allows: ``focal=0.3,0.6`` keeps a face on the left
of a landscape in a square thumbnail. ``smart`` and ``entropy`` require the ``vips`` backend.

You have to pass the ``thumbnail`` value to the ``op`` parameter
to use this operation.

Fit
---

Fit scales the image down to fit in the specified width and height,
keeping its aspect ratio. It never scales the image up.

-  **w** - The maximum width of the image
-  **h** - The maximum height of the image
-  **extend** - ``1`` pads the result to exactly ``w`` x ``h``
-  **bg** - The color of the padding, ``RRGGBB`` or ``RRGGBBAA``: transparent by default
   for the formats with an alpha channel, white for JPEG and BMP
-  **gravity** - Where the image is placed in the padding, ``center`` by default

``/display?path=photo.jpg&op=fit&w=400&h=400&extend=1&bg=ffffff`` returns a 400x400 image,
the photo is centered on a white background.

You have to pass the ``fit`` value to the ``op`` parameter
to use this operation.

Flip
----

Flip flips the image vertically (from top to bottom) or
horizontally (from left to right) and returns the transformed image.

-  **pos** - The desired position to flip the image, ``h`` will flip the image horizontally, ``v`` will flip the image vertically

You have to pass the ``flip`` value to the ``op`` parameter
to use this operation.

Rotate
------

Rotate rotates the image to the desired degree and returns the transformed image.

-  **deg** - The desired degree to rotate the image

You have to pass the ``rotate`` value to the ``op`` parameter
to use this operation.

Flat
----

Flat draws a given image on the image resulted by the previous operation.
Flat can be used only with the [multiple operation system].

- **path** - the foreground image path
- **color** - the foreground color in Hex (without ``#``), default is transparent
- **pos** - the destination rectangle

In order to understand the Flat operation, please read the following `docs <https://github.com/thoas/picfit/blob/main/docs/flat.md>`_.

Effect
------

Add effect to the given image.

-  **filter** - The desired effect : ``blur``

You have to pass the ``effect`` value to the ``op`` parameter
to use this operation.

Methods
=======

Display
-------

Display the image, useful when you are using an ``img`` tag.

The generated image will be stored asynchronously on your
destination storage backend.

A couple of headers (``Content-Type``, ``If-Modified-Since``) will be set
to allow you to use an http cache system.

The ``Cache-Control`` header is ``must-revalidate`` by default. Generated images do not change
for a given url, so a CDN can keep them for long:

.. code-block:: json

    {
      "options": {
        "cache_control": "public, max-age=31536000, immutable"
      }
    }

Identical requests received while their image is processed share this processing:
the source is downloaded and transformed once. The processing stops when no request waits for it.


Redirect
--------

Redirect to an image.

Your file will be generated synchronously then the redirection
will be performed.

The first query will be slower but next ones will be faster because the name
of the generated file will be stored in your key/value store.

Get
---

Retrieve information about an image.

Your file will be generated synchronously then you will get the following information:

* **filename** - Filename of your generated file
* **path** - Path of your generated file
* **url** - Absolute url of your generated file (only if ``base_url`` is available on your destination storage)

The first query will be slower but next ones will be faster because the name
of the generated file will be stored in your key/value store.

Expect the following result:

.. code-block:: json

    {
        "filename":"a661f8d197a42d21d0190d33e629e4.png",
        "path":"cache/6/7/a661f8d197a42d21d0190d33e629e4.png",
        "url":"https://ds9xhxfkunhky.cloudfront.net/cache/6/7/a661f8d197a42d21d0190d33e629e4.png"
    }

Info
----

Returns the dimensions, the format and the number of frames of a source without processing it,
once enabled with ``enable_info``:

.. code-block:: json

    {
      "options": {
        "enable_info": true
      }
    }

``http://localhost:3001/info?url=https://example.com/image.webp`` (or ``?path=...``) returns:

.. code-block:: json

    {
        "width": 100,
        "height": 75,
        "format": "webp",
        "mimetype": "image/webp",
        "frames": 37,
        "size": 175940
    }

The requests are signed like the other methods, the `Source URL restrictions`_ and
``max_source_file_size`` apply.

Errors
------

The expected errors are answered with a status, the unexpected ones with ``500`` and reported to Sentry.

- ``400 Bad Request``: an invalid parameter, the response tells which one, or a source over a `Source limits`_
- ``401 Unauthorized``: an invalid signature
- ``404 Not Found``: the source does not exist
- ``422 Unprocessable Entity``: the source cannot be decoded or transformed, or exceeds the maximum dimensions
- ``502 Bad Gateway``: the source cannot be retrieved: network error, error status, unavailable storage
- ``503 Service Unavailable``: the processing exceeded ``transform_timeout``, or the key/value store is unavailable
- ``504 Gateway Timeout``: the source download exceeded ``source_timeout``

A request whose client left before the response is logged with the ``499`` status.

Upload
------

Upload is disabled by default for security reason.
Before enabling it, you must understand you have to secure yourself
this endpoint like only allowing the /upload route in your nginx
or apache webserver for the local network.

Exposing the **/upload** endpoint without a security mechanism is not **SAFE**.

You can enable it by adding the option and a source
storage to your configuration file.

``config.json``

.. code-block:: json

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

To work properly, the input field must be named "data"

Test it with the excellent httpie_:

::

    http -f POST localhost:3000/upload data@myupload

You will retrieve the uploaded image information in ``JSON`` format.

Multiple operations
===================

Multiple operations can be done on the same image following a given order.

First operation must be described as above then other operation are described in parameters ``op``.
The order of ``op`` parameters is the order used.

Each options of the operation must be described with subparameters separated by
``:`` with the operation name as argument to ``op``.

Example of a resize followed by a rotation:

.. code-block:: html

    <img src="http://localhost:3001/display?w=100&h=100&path=path/to/file.png&op=resize&op=op:rotate+deg:180"

Security
========

Request signing
---------------

In order to secure requests and avoid unknown third parties to
use the service, the application can require a request to provide a signature.
To enable this feature, set the ``secret_key`` option in your config file.

The signature is an hexadecimal digest generated from the client
key and the query string using the HMAC-SHA256 or HMAC-SHA1 message authentication code
(MAC) algorithm. Both are accepted by default, the length of the signature tells them apart
(64 characters with SHA-256, 40 with SHA-1). ``signature_algorithms`` restricts them,
for example once every client uses SHA-256:

.. code-block:: json

    {
      "secret_key": "abcdef",
      "options": {
        "signature_algorithms": ["sha256"]
      }
    }

The below python code provides an implementation example:

.. code-block:: python

    import hashlib
    import hmac
    import six
    import urllib

    def sign(key, *args, **kwargs):
        m = hmac.new(key, None, hashlib.sha256)

        for arg in args:
            if isinstance(arg, dict):
                m.update(urllib.urlencode(arg))
            elif isinstance(arg, six.string_types):
                m.update(arg)

        return m.hexdigest()

The implementation has to sort keys in alphabetical order and encodes query string to generate a proper signature.

The signature is passed to the application by appending the ``sig``
parameter to the query string; e.g.
``w=100&h=100&sig=c9516346abf62876b6345817dba2f9a0c797ef26``.

Note, the application does not include the leading question mark when verifying
the supplied signature. To verify your signature implementation, see the
``signature`` command described in the `Tools`_ section.

Source URL restrictions
-----------------------

``/display``, ``/get`` and ``/redirect`` accept a ``url`` parameter and fetch
that address. Nothing is blocked unless you opt in, so a deployment that
already fetches images from a private or loopback address keeps working.

``options.block_private_networks`` (default ``false``) refuses connections to
loopback, private, link-local, and unspecified addresses, and to the well-known
metadata addresses those ranges do not already include (``169.254.169.254`` is
link-local; ``100.100.100.200`` is listed explicitly). Enable it when clients
you do not trust can set ``url``.

The check runs in a ``net.Dialer`` ``Control`` hook on the address obtained
after DNS resolution, for every connection attempt and every redirect. A name
that first resolves to a public address and is later rebound to an internal
address is still refused. IPv4-mapped IPv6 addresses are unwrapped. 6to4,
Teredo, and the well-known NAT64 prefix ``64:ff9b::/96`` are checked when they
carry a blocked IPv4 address. Network-specific NAT64 prefixes are not.

``options.allowed_source_hosts`` is an optional list of hostnames or IP
addresses. An empty list does not restrict hosts. When it is non-empty, the
``url`` host must match an entry exactly, ignoring case, a trailing dot, and
any port. The allow list does not itself block private addresses: a listed name
that resolves to a private address is fetched unless
``block_private_networks`` is also enabled. When both are set, the host must be
listed and the connected address must not be blocked.

While either option is set, only ``http`` and ``https`` URLs are accepted.
While ``block_private_networks`` is enabled, these fetches do not use
``HTTP_PROXY`` or ``HTTPS_PROXY``, because the proxy would connect to the
target and the dialer would only see the proxy. Storage backends configured
under ``storage`` are not affected. ``secret_key`` remains a separate control.

``config.json``

.. code-block:: json

    {
      "options": {
        "block_private_networks": true,
        "allowed_source_hosts": [
          "images.example.com",
          "*.cdn.example.com"
        ]
      }
    }

An entry starting with ``*.`` allows every subdomain: ``*.cdn.example.com`` allows
``a.cdn.example.com`` but not ``cdn.example.com``.

Source limits
-------------

These options protect picfit from sources too expensive to process. A rejected source
returns a ``400 Bad Request``.

- ``max_source_file_size`` is the maximum size of a source in bytes. The source is read
  up to this size, from a url or a storage.
- ``max_animation_frames`` is the maximum number of frames of an animated GIF or WebP source.
- ``source_timeout`` is the timeout in seconds to download a source from its url,
  ``10`` by default.

``config.json``

.. code-block:: json

    {
      "options": {
        "max_source_file_size": 20000000,
        "max_animation_frames": 300,
        "source_timeout": 5
      }
    }

See also `Max image dimensions`_ and `Maximum image pixels`_. When a limit is configured,
the dimensions of the HEIC, JPEG XL and SVG sources are read with libvips.

Limiting allowed sizes
----------------------

Depending on your use case it may be more appropriate to simply restrict the
image sizes picfit is allowed to generate. See the `Allowed sizes`_ section for
more information on this configuration.

Tools
=====

To verify that your client application is generating correct signatures,
use the command::

    $ picfit signature --key=abcdef "w=100&h=100&op=resize"
    Query String: w=100&h=100&op=resize
    Signature: 6f7a667559990dee9c30fb459b88c23776fad25e
    Signed Query String: w=100&h=100&op=resize&sig=6f7a667559990dee9c30fb459b88c23776fad25e

``--algorithm=sha256`` signs with HMAC-SHA256.

Error reporting
===============

picfit logs events by default in ``stderr`` and ``stdout``. You can implement sentry_
to log errors using raven_.

To enable this feature, set ``sentry`` option in your config file.

``config.json``

.. code-block:: json

    {
      "sentry": {
        "dsn": "[YOUR_SENTRY_DSN]",
        "tags": {
          "foo": "bar"
        }
      }
    }

Debug
=====

Debug is disabled by default.

To enable this feature set ``debug`` option to ``true`` in your config file:

``config.json``

.. code-block:: json

    {
      "debug": true
    }

CORS
====

picfit supports CORS headers customization in your config file.

To enable this feature, set ``allowed_origins``, ``allowed_headers`` and ``allowed_methods``,
for example:

``config.json``

.. code-block:: json

    {
      "allowed_headers": ["Content-Type", "Authorization", "Accept", "Accept-Encoding", "Accept-Language"],
      "allowed_origins": ["*.ulule.com"],
      "allowed_methods": ["GET", "HEAD"]
    }

Image engine
============

Quality
-------

The quality rendering of the image engine can be controlled
globally without adding it at each request:

``config.json``

.. code-block:: json

    {
      "engine": {
        "quality": 70
      }
    }

With this option, each image will be saved in ``70`` quality.

By default the quality is the highest possible: ``95``

Format
------

The format can be forced globally without adding it at each request:

``config.json``

.. code-block:: json

    {
      "engine": {
        "format": "png"
      }
    }

With this option, each image will be forced to be saved in ``.png``.

By default the format will be chosen in this order:

* The ``fmt`` parameter if exists in query string
* The original image format
* The default format provided in the `application <https://github.com/thoas/picfit/blob/master/application/constants.go#L6>`_

Backends
--------

Operations are handled by backends, tried by ascending ``weight`` among those
accepting the output content type. A backend which does not support an operation
hands it to the next one.

* ``vips``: `libvips <https://www.libvips.org/>`_, the fastest and least memory hungry one.
  Handles jpeg, png, webp, avif, gif and jxl outputs for every operation but ``flat`` with gif,
  reads heic, tiff, jxl and svg sources, keeps the frames of animations.
  avif requires libvips built with libheif and an AV1 encoder (aom or rav1e).
  ``concurrency`` is the number of libvips threads per image, ``0`` uses the libvips default
  (one per core). ``1`` gives a better throughput when picfit serves concurrent requests.
* ``goimage``: pure Go, handles every operation and format.
* ``gifsicle``: animated gif ``resize`` and ``thumbnail``, requires the ``gifsicle`` binary.

libvips does not consider its SVG and JPEG XL codecs safe for untrusted input,
picfit blocks them unless they are listed in ``untrusted_formats``:

.. code-block:: json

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

Without ``backends``, only ``goimage`` is used.

``config.json``

.. code-block:: json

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

Options
=======

Deletion
--------

Deletion is disabled by default for security reason, you can enable
it in your config:

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_delete": true
      }
    }

You will be able to delete root image and its children, for example if you upload an image with
the file path `/foo/bar.png`, you can delete the main image on stockage by sending the following HTTP request:


::

   DELETE https://localhost:3001/foo/bar.png

or delete a child:

::

   DELETE https://localhost:3001/display/thumbnail/100x100/foo/bar.png

If you want to delete the main image and cascade its children, you can enable it in your config:

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_delete": true,
        "enable_cascade_delete": true
      }
    }

when a new image will be processed, it will be linked to the main image and stored in the kvstore.

Upload
------

Upload is disabled by default for security reason, you can enable
it in your config:

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_upload": true
      }
    }

Stats
-----

Stats are disabled by default, you can enable them in your config.

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_stats": true
      }
    }

It will store various information about your web application (response time, status code count, etc.).

To access these information, you can visit: http://localhost:3001/sys/stats

Prometheus
----------

With ``enable_prometheus``, metrics are exposed on http://localhost:3001/metrics, among them:

- ``picfit_stage_seconds{stage}``: the duration of each stage of a processing, ``fetch`` (source download),
  ``check`` (header and limits), ``wait`` (concurrency limiter), ``transform`` and ``store``
- ``picfit_operation_seconds{operation,backend,content_type}``: the duration of each operation
- ``picfit_source_image_pixels{format}``: the size of the sources
- ``picfit_coalesced_requests_total``: the requests which shared the processing of an identical request

Health
------

Health is disabled by default, you can enable it in your config.

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_stats": true
      }
    }

It will show various internal information about the Go runtime (memory, allocations, etc.).

To access these information, you can visit: http://localhost:3001/sys/health

Profiler
--------

Profiler is disabled by default, you can enable it in your config.

``config.json``

.. code-block:: json

    {
      "options": {
        "enable_pprof": true
      }
    }

It will start pprof_ then use the pprof tool to look at the heap profile:

::

   go tool pprof http://localhost:3001/debug/pprof/heap

Or to look at a 30-second CPU profile:

::

   go tool pprof http://localhost:3001/debug/pprof/profile

Or to look at the goroutine blocking profile, after calling runtime.SetBlockProfileRate in your program:

::

   go tool pprof http://localhost:3001/debug/pprof/block

Or to collect a 5-second execution trace:

::

   wget http://localhost:3001/debug/pprof/trace?seconds=5

Logging
-------

By default the logger level is `debug`, you can change it in your config:

``config.json``

.. code-block:: json

    {
      "logger": {
        "level": "info"
      }
    }

Levels available are:

* debug
* info
* error
* warning

Allowed sizes
-------------

To restrict the sizes picfit is allowed to generate you may specify the
``allowed_sizes`` option as an array of sizes. Note that if you omit a width or
height from a size it will allow requests that exclude height or width to
preserve aspect ratio.

``config.json``

.. code-block:: json

    {
      "options": {
        "allowed_sizes": [
          {"width": 1920, "height": 1080},
          {"width": 720, "height": 480},
          {"width": 480}
        ]
      }
    }

Max image dimensions
--------------------

To reject source images that exceed a maximum width or height before any
processing takes place, use the ``max_image_dimensions`` option.
When a source image is larger than the configured dimensions the server
returns an error.

``config.json``

.. code-block:: json

    {
      "options": {
        "max_image_dimensions": {
          "width": 8000,
          "height": 8000
        }
      }
    }

Maximum image pixels
--------------------

``max_image_dimensions`` limits each side, which also rejects ordinary portrait
or panoramic photos. ``max_image_pixels`` limits the total number of pixels
(width × height) instead, which is what drives the memory needed to decode an
image. Both options can be combined, for instance a pixel limit with a generous
limit per side to reject absurd aspect ratios.

The dimensions are read from the image header before any processing. When a
limit is configured, a source whose header cannot be read is rejected too.

``config.json``

.. code-block:: json

    {
      "options": {
        "max_image_pixels": 50000000,
        "max_image_dimensions": {
          "width": 20000,
          "height": 20000
        }
      }
    }

With this configuration a 3746×5630 photo (21 Mpx) is accepted, a 10000×10000
image (100 Mpx) is rejected.

Concurrency limiter (semaphore)
-------------------------------

Heavy operations such as ``resize`` or ``thumbnail`` can be expensive.
To limit how many of these operations run concurrently, use
``max_processor_concurrent`` together with
``max_processor_concurrent_operations``.

When all slots are busy, new requests wait until a slot is freed or the
request context is cancelled.

``config.json``

.. code-block:: json

    {
      "options": {
        "max_processor_concurrent": 10,
        "max_processor_concurrent_operations": [
          "resize",
          "thumbnail",
          "fit"
        ]
      }
    }

IP Address restriction
----------------------

You can restrict access to upload, stats, health, delete and pprof endpoints by enabling
restriction in your config:

``config.json``

.. code-block:: json

    {
      "options": {
        "allowed_ip_addresses": [
          "127.0.0.1"
        ]
      }
    }

Deployment
==========

It's recommended that the application run behind a CDN for larger applications
or behind varnish for smaller ones.

Provisioning is handled by Ansible_, you will find files in
the `repository <https://github.com/thoas/picfit/tree/master/provisioning>`_.

You must have Ansible_ installed on your laptop, basically if you have python
already installed you can do ::

    $ pip install ansible

Roadmap
=======

see `issues <https://github.com/thoas/picfit/issues>`_

Don't hesitate to send patch or improvements.


Clients
=======

Client libraries will help you generate picfit urls with your secret key.

* `picfit-go <https://github.com/ulule/picfit-go>`_: a Go client library

In production
=============

- Ulule_: an european crowdfunding platform

Inspirations
============

* pilbox_
* `thumbor <https://github.com/thumbor/thumbor>`_
* `trousseau <https://github.com/oleiade/trousseau>`_

Thanks to these beautiful projects.

.. _GOPATH: http://golang.org/doc/code.html#GOPATH
.. _Redis: http://redis.io/
.. _Redis cluster: https://redis.io/topics/cluster-tutorial
.. _pilbox: https://github.com/agschwender/pilbox
.. _varnish: https://www.varnish-cache.org/
.. _persistence: http://redis.io/topics/persistence
.. _Ansible: http://www.ansible.com/home
.. _Ulule: http://www.ulule.com
.. _sentry: https://github.com/getsentry/sentry
.. _raven: https://github.com/getsentry/raven-go
.. _httpie: https://github.com/jakubroztocil/httpie
.. _pprof: https://blog.golang.org/profiling-go-programs
