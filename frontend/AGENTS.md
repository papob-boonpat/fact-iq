# FactIQ Frontend Rules (React + TypeScript)

## Stack & Layout
- React 19 + TypeScript + Vite 8 + Tailwind CSS v4 (`package.json`).
- Key libraries: `react-router-dom` v7, `@tanstack/react-table`, `recharts`, `lucide-react`, `clsx`, `tailwind-merge`.
- Structure under `src/`:
  - `app/` — routing, `AppShell`, `Sidebar`, `TopBar`, `ErrorBoundary`
  - `features/` — `auth`, `machine`, `operators`, `quality`, `reports`, `assistant`
  - `shared/` — `api/` (`client.ts`, `endpoints.ts`, `types.ts`), `charts/`, `config/pilot.ts`, `hooks/`, `lib/`, `ui/`

## Conventions & Constraints
- **API & Auth:** Call backend via `/api/...` (Vite dev proxy -> `:8080`). Never store auth tokens in `localStorage` or `sessionStorage`; sessions use `HttpOnly` cookies.
- **RBAC UI:** Respect `admin` vs `viewer` roles (hide/disable export controls for `viewer`; render masked data as returned by the API).
- **Reuse Shared UI:** Prefer existing components in `src/shared/ui/` and chart helpers in `src/shared/charts/` before creating new primitives.
- **Never** read or modify `dist/` or `node_modules/`.

## Verification
After any frontend edit, run from `frontend/`:
```bash
npm run lint && npm run build
```
(`npm run lint` runs `oxlint`; `npm run build` runs `tsc -b && vite build`.)
