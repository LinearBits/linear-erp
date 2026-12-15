// Package workflow is the facade for the workflow automation module.
//
// Other modules reach it through the CapWorkflow capability and the
// logicengine runner and process registries it fills. Do not import internal
// subpackages from other modules.
//
// Package map:
//
//	adapters/        — HTTP/WS handlers, route mounting, transport DTOs
//	canvas/          — canvas plugin repository + validation (node catalog plugins)
//	logic/           — logic-engine shards (bundle, catalog, graph, lifecycle, platform)
//	orchestration/   — run queues, polling helpers; process worker still facade-owned
//	nodes/           — built-in executable node types (catalog stays here for import stability)
//	service/         — domain services (execution, triggers, templates, workflow CRUD)
//	repository/      — persistence adapters
//
// Facade keeps: plugin.go (Caps), module.go (wiring), thin handler/service delegates.
package workflow
