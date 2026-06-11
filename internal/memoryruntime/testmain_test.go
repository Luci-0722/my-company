package memoryruntime

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("NOCODE_MEMORY_LOCAL_EMBEDDING", "off")
	os.Exit(m.Run())
}
