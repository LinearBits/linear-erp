package coderevision

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// coderevisionManifest registers the coderevision module in the plugin
// catalogue so it participates in per-tenant gating, permission auto-
// registration and the plugin catalogue exposed to the frontend.
//
// Code revision is a platform-internal compliance subsystem (two-person
// approval for config/logic changes) that every tenant needs, so it is
// marked Core (cannot be disabled per tenant) and is not tenant-optional.
var coderevisionManifest = pluginkit.New("coderevision").
	Title("Code Revision & Approval").
	Description("Two-person approval workflow for configuration and logic changes. Stores revisions, enforces submit→approve→publish lifecycle, and writes an immutable audit trail.").
	Core().
	Requires(pluginkit.Capability(plugincaps.CapAuthorization)).
	Routes("/code-revisions").
	Perm(revisionResource, "view", "create", "approve", "publish").
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return coderevisionManifest }

var _ pluginkit.Plugin = (*Module)(nil)
