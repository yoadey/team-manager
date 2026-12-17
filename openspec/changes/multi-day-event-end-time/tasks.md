## 1. Database

- [x] 1.1 Migration `00038_event_multi_day_end_time.sql`: replace
      `events_end_after_start_time` with the multi-day-aware CHECK (`NOT VALID`
      + `VALIDATE`); Down clears `end_time` on rows the old CHECK would reject,
      then restores it.

## 2. Backend

- [x] 2.1 `validateEventTimeFields` takes whether the event is multi-day;
      `CreateEvent` passes `multiDayEndDate > date`.
- [x] 2.2 `UpdateEvent` no longer pre-checks the start/end pair; the CHECK
      violation (already mapped to `ErrEndTimeBeforeStartTime`) decides.
- [x] 2.3 Error text explains the multi-day exception (no `openapi.yaml`
      change, so no regeneration).
- [x] 2.4 Tests: handler validation (single-day rejected, multi-day accepted),
      repository create/update against the new CHECK (testcontainers; runs in
      CI - additionally verified by hand against Postgres 17: multi-day insert
      OK, single-day / same-day span / clearing the span rejected).

## 3. Frontend

- [x] 3.1 `eventFormSchema.ts`: end-after-start only for single-day events.
- [x] 3.2 `eventTimeRange()` helper; use it in `cards.tsx` and
      `EventDetailSheet.tsx`.
- [x] 3.3 Tests for the schema rule and the helper.

## 4. Verification

- [x] 4.1 `openspec validate multi-day-event-end-time --strict`
- [x] 4.2 Backend: `make lint` (0 issues), `go test` for the handler tests,
      migration up -> down -> up by hand against Postgres 17; the
      Docker-backed `make test` and the migration-rollback/-safety jobs run in
      CI.
- [x] 4.3 Frontend: `npm run lint`, `npm run typecheck`, `npm test` (117 files,
      1738 tests, coverage above floors), `npm run build` + `check:bundle`
