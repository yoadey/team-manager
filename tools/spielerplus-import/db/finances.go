package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ErrFinanceRecordSkipped is returned (wrapped) for a finance record that
// violates a Teamverwaltung constraint (a non-positive amount, mainly -
// transactions/penalties/contributions all CHECK amount > 0). Per the same
// "skipped, not fatal" convention as ErrAbsenceSkipped, callers should log
// and continue rather than abort the run.
var ErrFinanceRecordSkipped = errors.New("finance record skipped")

// InsertTransaction writes one cashbox ledger entry. typ is "income" or
// "expense". contributionID/penaltyAssignmentID, when non-empty, link the
// payment to the contribution/penalty assignment it settled - which is how
// Teamverwaltung derives their paid status (migrations 00018/00020), so a
// due or punishment paid on SpielerPlus shows as paid after the import.
// Not idempotent by itself - callers must consult the local state file
// (State.Transactions), since transactions has no external-id column.
func (s *Store) InsertTransaction(ctx context.Context, teamID, typ, title string, amountCents int64, date time.Time, sourceID, contributionID, penaltyAssignmentID string) (id string, err error) {
	if amountCents <= 0 {
		return "", fmt.Errorf("%w: transaction %q amount must be positive, got %d cents", ErrFinanceRecordSkipped, title, amountCents)
	}
	if s.DryRun {
		return dryRunID, nil
	}

	newID := uuid.NewString()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO transactions (id, team_id, type, title, amount, date, note, contribution_id, penalty_assignment_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(), now())
	`, newID, teamID, typ, title, amountCents, date.Format("2006-01-02"), spielerPlusProvenanceNote(sourceID), nullIfEmpty(contributionID), nullIfEmpty(penaltyAssignmentID))
	if err != nil {
		return "", fmt.Errorf("db: insert transaction %q (%s): %w", title, sourceID, err)
	}
	return newID, nil
}

// spielerPlusProvenanceNote is written into the same free-text note/
// description column each of transactions/contributions/penalty_assignments
// already offers for operator context (transactions.note added by migration
// 00024_transaction_note; contributions.description by
// 00022_contribution_archive_description; penalty_assignments.note has
// existed since 00008_penalty_assignment_note, unused by this importer until
// now), so a treasurer reconciling imported records can trace one back to
// its SpielerPlus source id.
func spielerPlusProvenanceNote(spielerPlusID string) string {
	return "Importiert aus SpielerPlus (ID " + spielerPlusID + ")"
}

// InsertPenalty creates a Teamverwaltung penalty-catalog entry. Not
// idempotent by itself - callers must consult the local state file
// (State.PenaltyCatalog), since penalties has no external-id column.
func (s *Store) InsertPenalty(ctx context.Context, teamID, label string, amountCents int64) (id string, err error) {
	if amountCents <= 0 {
		return "", fmt.Errorf("%w: penalty %q amount must be positive, got %d cents", ErrFinanceRecordSkipped, label, amountCents)
	}
	if s.DryRun {
		return dryRunID, nil
	}

	newID := uuid.NewString()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO penalties (id, team_id, label, amount, updated_at)
		VALUES ($1, $2, $3, $4, now())
	`, newID, teamID, label, amountCents)
	if err != nil {
		return "", fmt.Errorf("db: insert penalty %q: %w", label, err)
	}
	return newID, nil
}

// InsertPenaltyAssignment writes one punishment assigned to a member.
// penaltyID may be "" (no matching catalog entry was found for the
// assignment's reason text) - penalty_assignments.penalty_id is nullable
// for exactly this case, snapshotting amount/label directly instead
// (mirroring what the backend's own CreateAssignment snapshots from the
// catalog entry it looked up, minus the requirement that a catalog entry
// exist at all - this importer writes directly to Postgres, bypassing that
// requirement, same as everywhere else it bypasses the app's services).
// Its paid state is not stored here: since migration
// 00020_penalty_assignment_linked_payment it is derived from income
// transactions linked via transactions.penalty_assignment_id (see
// InsertTransaction). Not idempotent by
// itself - callers must consult the local state file
// (State.PenaltyAssignments), since penalty_assignments has no
// external-id column.
func (s *Store) InsertPenaltyAssignment(ctx context.Context, teamID, userID, penaltyID, sourceID string, amountCents int64, label string, date time.Time) (id string, err error) {
	if amountCents <= 0 {
		return "", fmt.Errorf("%w: penalty assignment (user %s) amount must be positive, got %d cents", ErrFinanceRecordSkipped, userID, amountCents)
	}
	if s.DryRun {
		return dryRunID, nil
	}

	newID := uuid.NewString()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO penalty_assignments (id, team_id, user_id, penalty_id, date, amount, label, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, newID, teamID, userID, nullIfEmpty(penaltyID), date.Format("2006-01-02"), amountCents, label, spielerPlusProvenanceNote(sourceID))
	if err != nil {
		return "", fmt.Errorf("db: insert penalty assignment (team %s, user %s): %w", teamID, userID, err)
	}
	return newID, nil
}

// InsertContribution writes one member's share of a SpielerPlus due as a
// Teamverwaltung contribution (name = the due's name, due_date = the due's
// own date if it has one, archived mirroring the due's archive flag). Its
// paid state is not stored here: Teamverwaltung derives it from income
// transactions linked via transactions.contribution_id (see
// InsertTransaction). Not idempotent by itself - callers must consult the
// local state file (State.Dues), since contributions has no external-id
// column.
func (s *Store) InsertContribution(ctx context.Context, teamID, userID, name, sourceID string, amountCents int64, dueDate time.Time, archived bool) (id string, err error) {
	if amountCents <= 0 {
		return "", fmt.Errorf("%w: contribution %q (user %s) amount must be positive, got %d cents", ErrFinanceRecordSkipped, name, userID, amountCents)
	}
	if s.DryRun {
		return dryRunID, nil
	}

	var dueDateArg any
	if !dueDate.IsZero() {
		dueDateArg = dueDate.Format("2006-01-02")
	}
	newID := uuid.NewString()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO contributions (id, team_id, user_id, name, amount, due_date, description, archived, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
	`, newID, teamID, userID, name, amountCents, dueDateArg, spielerPlusProvenanceNote(sourceID), archived)
	if err != nil {
		return "", fmt.Errorf("db: insert contribution %q (user %s): %w", name, userID, err)
	}
	return newID, nil
}
