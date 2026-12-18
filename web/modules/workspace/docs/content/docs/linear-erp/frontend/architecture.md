---
sidebar_position: 2
---

# Frontend Architecture

Linear ERP's frontend is built for performance, scalability, and developer experience.

## Technology Stack

- **Framework**: Next.js (React)
- **Language**: TypeScript
- **Styling**: Tailwind CSS
- **State Management**: React Query / Context API (or specific tool used)

## Project Structure

The `linear-erp` folder contains the frontend application:

- `frontend/`: Core Next.js application.
- `shared/`: Shared components, utilities, and types.
- `data/`: API integration and data fetching layers.

## Key Design Patterns

- **Component-Driven**: We build reusable, isolated UI components.
- **Server-Side Rendering (SSR)**: Critical paths use SSR via Next.js to ensure fast First Contentful Paint.
- **Type Safety**: TypeScript is heavily utilized to enforce contracts between the frontend and the Go backend.
