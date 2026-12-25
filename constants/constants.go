package constants

import (
	"time"
)

var (
	// Version is the compiled version, from the nearest git tag
	Version = "dev"

	// Branch is the compiled branch
	Branch string

	// Revision is the compiled revision
	Revision string

	// LatestCommitMessage is the latest commit message
	LatestCommitMessage string

	// BuildTime is the compiled build time
	BuildTime string

	// Compiler is the compiler used during build
	Compiler string
)

const (
	BottomLeft  = "bottom-left"
	BottomRight = "bottom-right"
	TopLeft     = "top-left"
	TopRight    = "top-right"
)

var StickPositions = []string{
	BottomLeft,
	BottomRight,
	TopLeft,
	TopRight,
}

// Gravities pick the part of the image kept by a crop, or where an image is placed by extend.
const (
	GravityCenter    = "center"
	GravityNorth     = "north"
	GravitySouth     = "south"
	GravityEast      = "east"
	GravityWest      = "west"
	GravityNorthEast = "northeast"
	GravityNorthWest = "northwest"
	GravitySouthEast = "southeast"
	GravitySouthWest = "southwest"
	// GravitySmart keeps the most interesting area, as detected by libvips.
	GravitySmart = "smart"
	// GravityEntropy keeps the area with the most details, as detected by libvips.
	GravityEntropy = "entropy"
	// GravityFace keeps the faces in view, as detected once engine.face_detection is enabled,
	// else the area of GravitySmart.
	GravityFace = "face"
)

var Gravities = []string{
	GravityCenter,
	GravityNorth,
	GravitySouth,
	GravityEast,
	GravityWest,
	GravityNorthEast,
	GravityNorthWest,
	GravitySouthEast,
	GravitySouthWest,
	GravitySmart,
	GravityEntropy,
	GravityFace,
}

const FilterBlur = "blur"

var Filters = []string{
	FilterBlur,
}

const ModifiedTimeFormat = time.RFC1123

const RequestIDCtx = "request-id"
