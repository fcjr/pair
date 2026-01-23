package version

import (
	"fmt"
)

var Version = "source"

func String() string {
	return fmt.Sprintf("pair version: %s\n", Version)
}
