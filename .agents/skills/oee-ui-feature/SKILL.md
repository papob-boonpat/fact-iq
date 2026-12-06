---
name: oee-ui-feature
description: >-
  Build or update React dashboard pages, charts, and tables in frontend/src/features/.
  Use when adding UI views, Recharts visualizations, or TanStack tables.
---

# Frontend OEE UI Feature Workflow (FactIQ)

1. **Reuse Existing Primitives First**
   - Check `frontend/src/shared/ui/` (`Card`, `DataTable`, `QueryBoundary`, `StatCard`, `Badge`, `PageHeader`, `Select`, `States`) and `frontend/src/shared/charts/` (`GanttTimeline`, `BarList`, `chartTheme`) before creating new UI components.
   - Check `frontend/src/shared/hooks/useApiQuery.ts` and `shared/lib/` (`format.ts`, `csv.ts`, `cn.ts`) for data fetching and formatting.

2. **Auth & RBAC UI Rules**
   - Use `useAuth` from `features/auth/` to check user role (`admin` vs `viewer`).
   - Hide or disable export actions for `viewer` and render API-provided masked names as-is.
   - Never store auth tokens in `localStorage` or `sessionStorage`.

3. **Routing & Navigation**
   - Register new routes/nav items in `frontend/src/app/routes.ts` and `navigation.ts`.
   - **Never** read or grep `FactIQ – iSmart OEE-light.html` unless explicitly asked.

4. **Verify**
   - Run `cd frontend && npm run lint && npm run build` and ensure both `oxlint` and `tsc -b && vite build` pass cleanly.
