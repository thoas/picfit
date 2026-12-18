package image

import (
	"flag"
	"os"
)

var writeFixture = flag.Bool("fixture", false, "write the test fixtures")

func writeFile(name string, data []byte) error {
	return os.WriteFile(name, data, 0o644)
}
