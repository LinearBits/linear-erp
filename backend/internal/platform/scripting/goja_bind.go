package scripting

import (
	"context"
	"errors"
	"fmt"

	"github.com/dop251/goja"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// vmHardeningPrelude neutralizes indirect Function / AsyncFunction /
// GeneratorFunction / AsyncGeneratorFunction constructors reachable via
// prototype chains (e.g. `(function(){}).constructor("...")()`) before user
// code executes, and deletes dangerous global code-eval / reflection builtins.
const vmHardeningPrelude = `(function() {
	"use strict";
	var blocked = function() {
		throw new TypeError("dynamic code evaluation is disabled");
	};
	function lockCtor(proto) {
		if (!proto) return;
		try {
			Object.defineProperty(proto, "constructor", {
				value: blocked,
				writable: false,
				enumerable: false,
				configurable: false
			});
		} catch (_) {}
	}
	lockCtor(Function.prototype);
	try { lockCtor(Object.getPrototypeOf(function*(){})); } catch (_) {}
	try { lockCtor(Object.getPrototypeOf(async function(){})); } catch (_) {}
})();`

var disabledVMGlobals = []string{"eval", "Function", "Reflect", "Proxy"}

func hardenVMGlobals(ctx context.Context, vm *goja.Runtime) error {
	if _, err := vm.RunString(vmHardeningPrelude); err != nil {
		err = fmt.Errorf("harden vm prototypes: %w", err)
		logging.LogInfraFailure(ctx, "scripting.harden.prototypes_failed", "scripting.JSExecutor.Run", "harden_prototypes", err)
		return err
	}
	global := vm.GlobalObject()
	for _, name := range disabledVMGlobals {
		if err := global.Delete(name); err != nil {
			err = fmt.Errorf("disable global %s: %w", name, err)
			logging.LogInfraFailure(ctx, "scripting.harden.global_failed", "scripting.JSExecutor.Run", "disable_"+name, err)
			return err
		}
	}
	return nil
}

func bindVMGlobals(ctx context.Context, vm *goja.Runtime, jsonInput any) error {
	if err := hardenVMGlobals(ctx, vm); err != nil {
		return err
	}
	// goja exposes Go maps BY REFERENCE, so a tenant script doing `json.x = 1` or
	// `delete context.y` would mutate the caller's input / the live shared workflow
	// parameter map in place. Deep-copy before binding so script writes stay
	// contained within the VM and cannot corrupt cross-node state or caller data.
	if err := vm.Set("json", deepCopyForVM(jsonInput)); err != nil {
		err = fmt.Errorf("bind json: %w", err)
		logging.LogInfraFailure(ctx, "scripting.bind.json_failed", "scripting.JSExecutor.Run", "bind_json", err)
		return err
	}
	if err := vm.Set("Math", vm.Get("Math")); err != nil {
		logging.LogInfraFailure(ctx, "scripting.bind.math_failed", "scripting.JSExecutor.Run", "bind_math", err)
		return err
	}
	if err := vm.Set("JSON", vm.Get("JSON")); err != nil {
		logging.LogInfraFailure(ctx, "scripting.bind.json_builtin_failed", "scripting.JSExecutor.Run", "bind_json_builtin", err)
		return err
	}

	if vars, ok := ctx.Value(ContextVariablesKey).(map[string]any); ok {
		if cloned, ok := deepCopyForVM(vars).(map[string]any); ok {
			if err := vm.Set("context", cloned); err != nil {
				err = fmt.Errorf("bind context: %w", err)
				logging.LogInfraFailure(ctx, "scripting.bind.context_failed", "scripting.JSExecutor.Run", "bind_context", err)
				return err
			}
		} else if err := vm.Set("context", map[string]any{}); err != nil {
			err = fmt.Errorf("bind context: %w", err)
			logging.LogInfraFailure(ctx, "scripting.bind.context_failed", "scripting.JSExecutor.Run", "bind_context_empty", err)
			return err
		}
	}
	return nil
}

func startVMInterruptWatchdog(runCtx context.Context, vm *goja.Runtime) {
	safe.Go(runCtx, "erp.scripting.vm_interrupt_watchdog", func(runCtx context.Context) {
		<-runCtx.Done()
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			vm.Interrupt(ErrTimeout)
		} else if runCtx.Err() != nil {
			vm.Interrupt(runCtx.Err())
		}
	})
}
