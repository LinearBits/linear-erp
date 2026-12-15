package http

import (
	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		panic(err)
	}
	entitywire.ManifestEntities(host.Manifests())
}
