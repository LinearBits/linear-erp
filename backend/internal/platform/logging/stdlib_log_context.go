package logging

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

var stdlibLogContexts sync.Map // goroutine ID -> context.Context

func currentGoroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	const prefix = "goroutine "
	stack := string(buf[:n])
	if !strings.HasPrefix(stack, prefix) {
		return 0
	}
	rest := stack[len(prefix):]
	end := strings.IndexByte(rest, ' ')
	if end < 0 {
		return 0
	}
	id, err := strconv.ParseUint(rest[:end], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// PushStdlibLogContext attaches ctx to the current goroutine for stdlib log bridge output.
// Call the returned restore function on defer (typically from HTTP middleware).
func PushStdlibLogContext(ctx context.Context) func() {
	gid := currentGoroutineID()
	if gid == 0 {
		return func() {}
	}
	prev, hadPrev := stdlibLogContexts.Load(gid)
	stdlibLogContexts.Store(gid, ctx)
	return func() {
		if hadPrev {
			stdlibLogContexts.Store(gid, prev)
		} else {
			stdlibLogContexts.Delete(gid)
		}
	}
}

func stdlibLogContext() context.Context {
	gid := currentGoroutineID()
	if gid == 0 {
		return RootContext("logging", "stdlib_bridge")
	}
	if v, ok := stdlibLogContexts.Load(gid); ok {
		if ctx, ok := v.(context.Context); ok && ctx != nil {
			return ctx
		}
	}
	return RootContext("logging", "stdlib_bridge")
}
