package xs_test

import (
	"fmt"
	"os"
	"strconv"
	"testing"
)

// TestMain skips the tests in a 32-bit process. Native modules need the
// interpreter's memory to lie above its ceiling, and a 32-bit process has
// no room for that.
func TestMain(m *testing.M) {
	if strconv.IntSize == 32 {
		fmt.Println("skipped: native modules need a 64-bit process")
		os.Exit(0)
	}
	os.Exit(m.Run())
}
