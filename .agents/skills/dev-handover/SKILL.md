---
name: dev-handover
description: >-
  Run final verification checks, audit git diff for secrets or unintended changes,
  and update DEV_LOG.md when finishing a feature, non-trivial bug fix, or schema/API change.
---

# Development Handover & Verification Checklist (FactIQ)

1. **Run Full Verification**
   - Backend (if touched): `cd backend && go test ./... && go vet ./...`
   - Frontend (if touched): `cd frontend && npm run lint && npm run build`

2. **Audit Changes**
   - Run `git status` and `git diff --stat` to confirm no unintended files (`dist/`, `.env`, `FactIQ – iSmart OEE-light.html`) were modified.
   - Verify no credentials, tokens, or internal IPs from `.env` or `factiq_phase_1_dev_spec.md` appear in the diff.

3. **Update `DEV_LOG.md` (Only when warranted)**
   - Update `DEV_LOG.md` only for completed features, non-trivial bug fixes, or DB schema/API contract changes.
   - Keep the entry brief: Date, Summary, Decision / Root Cause (why), and Next Steps. Never append logs to `AGENTS.md` or `CLAUDE.md`.
