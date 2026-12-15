package pluginkit

import (
	"fmt"
	"reflect"
)

// GetExtensionAs resolves a module extension and type-checks it as T.
// It returns found=false when the extension is absent or nil, and an error when
// the extension exists but does not implement T.
func GetExtensionAs[T any](container ModuleServices, extensionName string) (T, bool, error) {
	var zero T
	if container == nil {
		return zero, false, nil
	}
	ext, ok := container.GetExtension(extensionName)
	if !ok || ext == nil {
		return zero, false, nil
	}
	svc, ok := ext.(T)
	if !ok {
		expected := reflect.TypeOf((*T)(nil)).Elem()
		return zero, true, fmt.Errorf("GetExtension(%q) returned %T, not %v", extensionName, ext, expected)
	}
	return svc, true, nil
}

// MustExtensionAs resolves a module extension and panics with a module-scoped
// error when the extension exists but does not implement T. It still returns
// found=false when the extension is absent or nil.
func MustExtensionAs[T any](container ModuleServices, moduleName, extensionName string) (T, bool) {
	svc, found, err := GetExtensionAs[T](container, extensionName)
	if err != nil {
		panic(fmt.Errorf("%s: %w", moduleName, err))
	}
	return svc, found
}

// MustModuleServices type-checks an untyped module container and panics with a
// clearer module-scoped wiring error when it is not a ModuleServices value.
func MustModuleServices(container any, moduleName string) ModuleServices {
	ms, ok := container.(ModuleServices)
	if !ok || ms == nil {
		panic(fmt.Errorf("%s: expected ModuleServices, got %T", moduleName, container))
	}
	return ms
}
