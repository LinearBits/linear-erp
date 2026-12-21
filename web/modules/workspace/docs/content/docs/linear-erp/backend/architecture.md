---
sidebar_position: 2
---

# Backend Architecture

The Linear ERP backend is a modular monolith written in Go. One program holds all the modules, and automated checks keep them apart.

## Technology Stack

- **Language**: Go
- **Database**: PostgreSQL, with row-level security to keep each workspace's records apart
- **API**: JSON over HTTP, with WebSockets for live updates
- **Architecture**: Modular monolith

## The Modules Directory

The business logic lives in `backend/internal/modules` in the `linear-erp` repository. It holds 55 modules, such as `sales`, `inventory`, `finance` and `payroll`. Each module belongs to one of eight suites: kernel, commerce, supply, finance, people, crmops, analytics and automation.

A module can contain:

- **Service**: business rules.
- **Repository**: database access.
- **Handlers**: API endpoints.
- **Domain and types**: the data the module works with.

Modules never import one another. When one needs something from another, it uses a small interface or an event. Automated checks fail when a change breaks this rule.

## Background Work

Goroutines handle work that should not hold up a request, such as events, scheduled jobs and webhook deliveries.
