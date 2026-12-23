package backend_test

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/mgnsk/evcache/v4/internal/backend"
	. "github.com/mgnsk/evcache/v4/internal/testing"
)

func TestRecordSize(t *testing.T) {
	rt := reflect.TypeOf(backend.Record[int, int]{})
	expected := 2*int(unsafe.Sizeof(int(0))) + int(unsafe.Sizeof(int64(0)))

	Equal(t, int(rt.Size()), expected)
}
