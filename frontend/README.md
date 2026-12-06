# FactIQ frontend

React + TypeScript + Vite. See the [root README](../README.md) for setup.

```
src/
  app/        router, layout, error boundary
  features/   one folder per business area (auth, machine, operators, quality, reports, assistant)
  shared/     API client, hooks, UI components, charts, utilities
```

Rules:

- `features` may import from `shared`, never from `app`. `shared` imports from neither.
- All HTTP goes through `shared/api`; load page data with `useApiQuery` and render it inside `QueryBoundary`.
- Use the colour tokens in `index.css` instead of hex values.
