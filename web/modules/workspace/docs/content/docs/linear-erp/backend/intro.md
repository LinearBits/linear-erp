---
sidebar_position: 1
---

# Backend Documentation

The Linear ERP backend is a Go module that the LinearBits server includes when it is built. It runs in the same process and uses the same PostgreSQL database, so there is no separate ERP server to deploy.

## Overview

These pages describe how the backend is organized and list its modules.

## Architecture

The backend is a modular monolith: one program made of modules with strict boundaries. Read Backend Architecture for the layers, the modules and how they work together.
