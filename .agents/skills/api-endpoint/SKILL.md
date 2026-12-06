---
name: api-endpoint
description: >-
  Add or update a full-stack API endpoint across Go backend (domain, service,
  httpapi) and React frontend (shared/api). Use when implementing new HTTP routes
  or modifying API request/response contracts.
---

# Full-Stack API Endpoint Workflow (FactIQ)

1. **Backend Layers (Keep concerns separated)**
   - `backend/internal/domain/` — Define request/response types and validation.
   - `backend/internal/repository/` — Implement DB queries (read `backend/migrations/` first; never guess column names).
   - `backend/internal/service/` — Implement business logic and apply RBAC/privacy masking (`internal/privacy`).
   - `backend/internal/httpapi/` — Wire route in `router.go` and handler in `handlers.go`. Keep `httpapi` strictly as HTTP transport (no business rules).

2. **Security & Auth Checklist**
   - Never mutate state on `GET` routes (CSRF origin check applies to `POST`/mutations).
   - Enforce `admin` vs `viewer` permissions server-side (e.g., `403` on viewer export, masked operator names for `viewer`).
   - Preserve `HttpOnly` + `SameSite=Strict` session cookie handling.

3. **Frontend API Client**
   - Update `frontend/src/shared/api/types.ts` and `endpoints.ts` to match the Go JSON contract.
   - Call endpoints via `/api/...` using `shared/api/client.ts`.

4. **Verify Both Sides**
   - Backend: `cd backend && go test ./... && go vet ./...`
   - Frontend: `cd frontend && npm run lint && npm run build`
