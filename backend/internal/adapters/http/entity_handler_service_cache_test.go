package http

import (
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEntityHandlerCachesGenericServices(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(testutil.NewMockEntityRepository()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).
		WithRegistry(crud.NewServiceRegistry())

	const calls = 24
	services := make(chan crud.Service, calls)
	var wg sync.WaitGroup
	for range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			services <- h.getService("GenericCacheProbe")
		}()
	}
	wg.Wait()
	close(services)

	var first crud.Service
	for svc := range services {
		if first == nil {
			first = svc
			continue
		}
		if svc != first {
			t.Fatal("concurrent generic service lookups returned different instances")
		}
	}
}
