package logic

import (
	"context"
	"net/http"
)

// LogicHTTPDeps bundles callbacks from the workflow handler layer.
type LogicHTTPDeps struct {
	Svc                    LogicService
	VerifyTenant           func(*http.Request) error
	CheckLogicView         func(context.Context) error
	CheckLogicEdit         func(context.Context) error
	CheckLogicPublish      func(context.Context) error
	CheckPlatformLogicRead func(context.Context) error
	// OnlyATable reports whether a rule runs nothing but its table, so that a
	// trial of it reads only what it is given. Nil: none does.
	OnlyATable func(logicKey string) bool
	RespondErr func(http.ResponseWriter, *http.Request, error)
	DecodeJSON func(*http.Request, any) error
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error
}

// LogicHTTP serves tenant and platform logic HTTP endpoints.
type LogicHTTP struct {
	deps LogicHTTPDeps
}

func NewLogicHTTP(deps LogicHTTPDeps) *LogicHTTP {
	return &LogicHTTP{deps: deps}
}
