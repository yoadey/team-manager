package db

import (
	"context"
	"fmt"
	"log"

	"github.com/google/uuid"

	"github.com/yoadey/team-manager/tools/spielerplus-import/spielerplus"
)

// eventType maps SpielerPlus's event classification onto Teamverwaltung's
// `events.type` CHECK ('training', 'auftritt', 'event') - 'auftritt' is the
// sport-neutral term Teamverwaltung uses for a fixture/competition
// appearance (game/match/tournament), 'event' is the catch-all.
func eventType(t spielerplus.EventType) string {
	switch t {
	case spielerplus.EventTraining:
		return "training"
	case spielerplus.EventGame, spielerplus.EventTournament:
		return "auftritt"
	default:
		return "event"
	}
}

// endTimeNotAfterStart reports whether ev's end time-of-day is not after its
// start time-of-day. Teamverwaltung's start/end times are times of day that
// apply to every day of a (multi-day) event, so events_end_after_start_time
// requires end_time > start_time even when end_date is set - a SpielerPlus
// multi-day event like "Fri 18:00 - Sun 14:00" can't be expressed that way,
// so InsertEvent keeps its start time and date span but drops the end time.
func endTimeNotAfterStart(ev spielerplus.Event) bool {
	if ev.TimeUnknown || ev.Start.IsZero() || ev.End.IsZero() {
		return false
	}
	return ev.End.Format("15:04:05") <= ev.Start.Format("15:04:05")
}

// InsertEvent creates a Teamverwaltung event for teamID from a scraped
// SpielerPlus event, plus its required `event_teams` row. Not idempotent by
// itself - callers must consult the local state file (see mapping.State) to
// avoid re-inserting an event that's already been imported, since `events`
// has no external-id column.
func (s *Store) InsertEvent(ctx context.Context, teamID string, ev spielerplus.Event) (id string, err error) {
	if s.DryRun {
		return dryRunID, nil
	}

	newID := uuid.NewString()
	var startTime, endTime, meetTime, endDate any
	// A page that gave no time information at all has a meaningless
	// midnight Start/End placeholder (see spielerplus.parseDateTime) -
	// leave both columns NULL rather than importing a fake 00:00-02:00 slot.
	if !ev.TimeUnknown {
		if !ev.Start.IsZero() {
			startTime = ev.Start.Format("15:04:05")
		}
		if !ev.End.IsZero() {
			endTime = ev.End.Format("15:04:05")
		}
	}
	if endTimeNotAfterStart(ev) {
		log.Printf("db: event %q (%s): end time %s is not after start time %s on a per-day basis - importing without an end time", ev.Title, ev.ID, endTime, startTime)
		endTime = nil
	}
	if !ev.MeetTime.IsZero() {
		meetTime = ev.MeetTime.Format("15:04:05")
	}
	if !ev.EndDate.IsZero() {
		endDate = ev.EndDate.Format("2006-01-02")
	}

	// Both statements run in one transaction: since migration
	// 00035_event_teams, an event with no matching event_teams row is
	// invisible to its own team (every read/RSVP path scopes via an EXISTS
	// join against it, not events.team_id directly - see design.md) - a
	// partial write here would silently import an event nobody can ever
	// see, with no way to detect or retry it (the caller records this
	// event as done in the local state file right after this call returns
	// successfully).
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("db: insert event %q (%s): begin tx: %w", ev.Title, ev.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO events (id, team_id, type, title, date, end_date, location, meet_time, start_time, end_time, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now(), now())
	`, newID, teamID, eventType(ev.Type), ev.Title, ev.Start.Format("2006-01-02"), endDate, nullIfEmpty(ev.Location), meetTime, startTime, endTime)
	if err != nil {
		return "", fmt.Errorf("db: insert event %q (%s): %w", ev.Title, ev.ID, err)
	}

	_, err = tx.Exec(ctx, `INSERT INTO event_teams (event_id, team_id) VALUES ($1, $2)`, newID, teamID)
	if err != nil {
		return "", fmt.Errorf("db: insert event_teams for %q (%s): %w", ev.Title, ev.ID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("db: insert event %q (%s): commit: %w", ev.Title, ev.ID, err)
	}
	return newID, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
