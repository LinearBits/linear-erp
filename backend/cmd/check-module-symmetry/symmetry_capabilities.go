package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func checkDeadCapabilities(root string, deferred []string) []violation {
	plugincapsDir := filepath.Join(root, "internal/platform/plugincaps")
	capRe := regexp.MustCompile(`\b(Cap[A-Za-z0-9_]+)\s+=\s+"([^"]+)"`)
	capByName := map[string]string{}
	entries, err := os.ReadDir(plugincapsDir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(plugincapsDir, entry.Name()))
		if err != nil {
			continue
		}
		for _, match := range capRe.FindAllStringSubmatch(string(data), -1) {
			capByName[match[1]] = match[2]
		}
	}

	modulesDir := filepath.Join(root, "internal/modules")
	providedSet := map[string]bool{}
	providesRe := regexp.MustCompile(`pluginkit\.Capability\(plugincaps\.(Cap[A-Za-z0-9_]+)\)`)
	registerRe := regexp.MustCompile(`Register\(plugincaps\.(Cap[A-Za-z0-9_]+)`)
	bindRe := regexp.MustCompile(`BindCapability\(plugincaps\.(Cap[A-Za-z0-9_]+)`)
	refRegisterRe := regexp.MustCompile(`RegisterCapability\([^,]+,\s*pluginkit\.([A-Za-z0-9_]+Capability)`)
	_ = filepath.Walk(modulesDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			//nolint:nilerr // walk callback skips unreadable entry
			return nil
		}
		//nolint:gosec // G122: internal repo checker walking local source tree.
		b, err := os.ReadFile(path)
		//nolint:nilerr // walk callback skips unreadable entry
		if err != nil {
			return nil
		}
		s := string(b)
		for _, match := range providesRe.FindAllStringSubmatch(s, -1) {
			if capVal, ok := capByName[match[1]]; ok {
				providedSet[capVal] = true
			}
		}
		for _, match := range registerRe.FindAllStringSubmatch(s, -1) {
			if capVal, ok := capByName[match[1]]; ok {
				providedSet[capVal] = true
			}
		}
		for _, match := range bindRe.FindAllStringSubmatch(s, -1) {
			if capVal, ok := capByName[match[1]]; ok {
				providedSet[capVal] = true
			}
		}
		for _, match := range refRegisterRe.FindAllStringSubmatch(s, -1) {
			capName := "Cap" + strings.TrimSuffix(match[1], "Capability")
			if capVal, ok := capByName[capName]; ok {
				providedSet[capVal] = true
			}
		}
		return nil
	})

	deferredSet := toStringSet(deferred)
	skipCaps := map[string]bool{
		"CapWorkflow": true, "CapAuthorization": true,
	}
	var out []violation
	for capName, capVal := range capByName {
		if deferredSet[capVal] {
			continue
		}
		if skipCaps[capName] {
			continue
		}
		if providedSet[capVal] {
			continue
		}
		out = append(out, violation{
			Module: "plugincaps",
			Rule:   "capability.dead",
			Detail: fmt.Sprintf("%s (%q) declared but no module registers or declares Provides for it", capName, capVal),
		})
	}
	return out
}
