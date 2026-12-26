package config

const (
	// DefaultFormat is the default image format
	DefaultFormat = "png"

	// DefaultQuality is the default quality for processed images
	DefaultQuality = 95

	// DefaultUserAgent is the default user-agent header to fetch images from URL with.
	// n.b. application version later appended to this.
	DefaultUserAgent = "picfit"

	// DefaultMimetypeDetector method to use
	DefaultMimetypeDetector = "extension"

	// DefaultPort is the default port of the application server
	DefaultPort = 3001

	// DefaultShardWidth is the default shard width
	DefaultShardWidth = 0

	// DefaultShardDepth is the default shard depth
	DefaultShardDepth = 0

	// DefaultShardRestOnly is the default shard rest behaviour
	DefaultShardRestOnly = true

	// DefaultFreeMemoryInterval is the default interval in seconds between the returns of the memory freed by libvips
	DefaultFreeMemoryInterval = 10

	// DefaultTransformTimeout is the default timeout in seconds of an image transformation
	DefaultTransformTimeout = 10

	// DefaultReadHeaderTimeout is the default timeout in seconds to read the headers of a request
	DefaultReadHeaderTimeout = 10

	// DefaultReadTimeout is the default timeout in seconds to read a whole request, its body included
	DefaultReadTimeout = 60

	// DefaultIdleTimeout is the default time in seconds an idle keep-alive connection stays open.
	// It exceeds the one of the usual load balancers (60 seconds for AWS, 600 for Google Cloud):
	// they answer 502 when picfit closes first a connection they are reusing.
	DefaultIdleTimeout = 620

	// DefaultShutdownTimeout is the default time in seconds left at shutdown to the requests
	// and to the images being stored
	DefaultShutdownTimeout = 30
)
