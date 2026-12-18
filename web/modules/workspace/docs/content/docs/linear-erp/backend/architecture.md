---
sidebar_position: 2
---

# Backend Architecture

The Linear ERP backend is a modular monolith written in Go, designed to scale into microservices if necessary.

## Technology Stack

- **Language**: Go (Golang)
- **Database**: PostgreSQL (assuming based on standard patterns)
- **API**: REST/gRPC
- **Architecture**: Modular Monolith

## The Modules Directory

The core of the business logic lives in `backend/internal/modules` in the `linear-erp` repository.
There are over 80 independent modules (e.g., `auth`, `crm`, `billing`, `inventory`).

Each module typically encapsulates:

- **Service Layer**: Business logic.
- **Repository Layer**: Database interactions.
- **Handlers**: API endpoints.

This ensures strict boundaries and prevents tight coupling across domain boundaries.

## Concurrency and Performance

Go's lightweight goroutines are used extensively for background tasks, event processing, and high-throughput API requests.
