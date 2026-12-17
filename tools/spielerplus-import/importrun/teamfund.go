package importrun

import (
	"context"
	"fmt"
	"strings"

	"github.com/yoadey/team-manager/tools/spielerplus-import/db"
	"github.com/yoadey/team-manager/tools/spielerplus-import/spielerplus"
)

// TeamfundSource is the part of spielerplus.Client the finance import
// needs - an interface so importTeamfund's mapping logic is testable
// without a live API.
type TeamfundSource interface {
	FetchTeamfund() (*spielerplus.Teamfund, error)
}

// memberMatcher joins teamfund API members to the imported roster by name
// (the API's member ids are unrelated to the roster's - see
// spielerplus.TeamfundMember). Matching is exact first, then
// case/whitespace-insensitive.
type memberMatcher struct {
	exact      map[string]string
	normalized map[string]string
}

func normalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func newMemberMatcher(byName map[string]string) memberMatcher {
	m := memberMatcher{exact: byName, normalized: make(map[string]string, len(byName))}
	for name, id := range byName {
		m.normalized[normalizeName(name)] = id
	}
	return m
}

func (m memberMatcher) match(member *spielerplus.TeamfundMember) (string, bool) {
	if member == nil {
		return "", false
	}
	for _, name := range []string{member.Name, member.OriginalName} {
		if name == "" {
			continue
		}
		if id, ok := m.exact[name]; ok {
			return id, true
		}
		if id, ok := m.normalized[normalizeName(name)]; ok {
			return id, true
		}
	}
	return "", false
}

func memberLabel(member *spielerplus.TeamfundMember) string {
	if member == nil {
		return "(none)"
	}
	if member.Name != "" {
		return fmt.Sprintf("%q", member.Name)
	}
	return fmt.Sprintf("%q", member.OriginalName)
}

// importTeamfund imports the cashbox from SpielerPlus's teamfund API, in
// dependency order: dues (as per-member contributions) and the penalty
// catalog + punishments first, then the ledger - so each payment can be
// linked to the contribution/penalty assignment it settled, which is how
// Teamverwaltung derives paid status. Every entity uses the state file for
// idempotency (none has a natural unique key).
func importTeamfund(ctx context.Context, sp TeamfundSource, store *db.Store, opts Options, memberNames map[string]string, summary *Summary) error {
	tf, err := sp.FetchTeamfund()
	if err != nil {
		return fmt.Errorf("fetch teamfund: %w", err)
	}
	return applyTeamfund(ctx, tf, store, opts, newMemberMatcher(memberNames), summary)
}

func applyTeamfund(ctx context.Context, tf *spielerplus.Teamfund, store *db.Store, opts Options, members memberMatcher, summary *Summary) error {
	saveState := func(what string) error {
		if store.DryRun {
			return nil
		}
		if err := opts.State.Save(); err != nil {
			return fmt.Errorf("save state after %s: %w", what, err)
		}
		return nil
	}

	// --- Dues -> one contribution per (due, member). ---
	contributionFor := map[string]string{} // due-member status id -> contributions.id
	paidDues := map[string]bool{}
	for _, due := range tf.Dues {
		for _, dm := range due.Members {
			if dm.Status == "exempted" {
				summary.DuesExempt++
				continue
			}
			if tvID, already := opts.State.Dues[dm.ID]; already {
				contributionFor[dm.ID] = tvID
				summary.DuesSkipped++
				if dm.Status == "paid" {
					paidDues[dm.ID] = true
				}
				continue
			}
			userID, ok := members.match(&dm.Member)
			if !ok {
				summary.DuesSkipped++
				summary.skip("due %q: member %s not matched to the imported roster by name", due.Name, memberLabel(&dm.Member))
				continue
			}
			tvID, err := store.InsertContribution(ctx, opts.TeamID, userID, due.Name, dm.ID, due.AmountCents, due.DueDate, due.IsArchived)
			if err != nil {
				summary.DuesSkipped++
				summary.skip("due %q (member %s): %v", due.Name, memberLabel(&dm.Member), err)
				continue
			}
			summary.DuesCreated++
			contributionFor[dm.ID] = tvID
			if dm.Status == "paid" {
				paidDues[dm.ID] = true
			}
			if !store.DryRun {
				opts.State.Dues[dm.ID] = tvID
			}
			if err := saveState("due " + dm.ID); err != nil {
				return err
			}
		}
	}

	// --- Penalty catalog. ---
	penaltyFor := map[string]string{} // catalog entry id -> penalties.id
	for _, e := range tf.Catalog {
		if tvID, already := opts.State.PenaltyCatalog[e.ID]; already {
			penaltyFor[e.ID] = tvID
			continue
		}
		if e.Type != "monetary" || e.AmountCents <= 0 {
			summary.skip("penalty catalog entry %q: not a fixed money amount (type %q) - Teamverwaltung's catalog only holds fixed amounts, punishments using it are still imported with their own amount", e.Name, e.Type)
			continue
		}
		tvID, err := store.InsertPenalty(ctx, opts.TeamID, e.Name, e.AmountCents)
		if err != nil {
			summary.skip("penalty catalog entry %q: %v", e.Name, err)
			continue
		}
		summary.PenaltyCatalogCreated++
		penaltyFor[e.ID] = tvID
		if !store.DryRun {
			opts.State.PenaltyCatalog[e.ID] = tvID
		}
		if err := saveState("penalty catalog entry " + e.ID); err != nil {
			return err
		}
	}

	// --- Punishments -> penalty assignments. ---
	assignmentFor := map[string]string{} // punishment id -> penalty_assignments.id
	paidPunishments := map[string]bool{}
	for _, p := range tf.Punishments {
		if tvID, already := opts.State.PenaltyAssignments[p.ID]; already {
			assignmentFor[p.ID] = tvID
			summary.PenaltiesSkipped++
			if p.Status == "paid" {
				paidPunishments[p.ID] = true
			}
			continue
		}
		if p.Kind == "material" {
			summary.PenaltiesSkipped++
			summary.skip("punishment %q (member %s): material punishment (%q), Teamverwaltung only tracks money", p.Name, memberLabel(p.Member), p.Subject)
			continue
		}
		userID, ok := members.match(p.Member)
		if !ok {
			summary.PenaltiesSkipped++
			summary.skip("punishment %q: member %s not matched to the imported roster by name", p.Name, memberLabel(p.Member))
			continue
		}
		tvID, err := store.InsertPenaltyAssignment(ctx, opts.TeamID, userID, penaltyFor[p.CatalogEntryID], p.ID, p.AmountCents, p.Name, p.Date)
		if err != nil {
			summary.PenaltiesSkipped++
			summary.skip("punishment %q (member %s): %v", p.Name, memberLabel(p.Member), err)
			continue
		}
		summary.PenaltiesCreated++
		assignmentFor[p.ID] = tvID
		if p.Status == "paid" {
			paidPunishments[p.ID] = true
		}
		if !store.DryRun {
			opts.State.PenaltyAssignments[p.ID] = tvID
		}
		if err := saveState("punishment " + p.ID); err != nil {
			return err
		}
	}

	// --- Ledger. ---
	linkedDues := map[string]bool{}
	linkedPunishments := map[string]bool{}
	for _, tx := range tf.Transactions {
		if tx.IsReversed || tx.ReversalOfEntryID != "" {
			summary.TransactionsSkipped++
			summary.skip("transaction %s (%s): reversed/reversal entry - the pair nets to zero, neither is imported", tx.ID, transactionTitle(tx))
			continue
		}
		var typ string
		switch tx.Direction {
		case "deposit":
			typ = "income"
		case "withdrawal":
			typ = "expense"
		default:
			summary.TransactionsSkipped++
			summary.skip("transaction %s: unknown direction %q", tx.ID, tx.Direction)
			continue
		}

		for i, part := range splitTransaction(tx, typ == "income", contributionFor, assignmentFor) {
			key := tx.ID
			if i > 0 {
				key = fmt.Sprintf("%s:%d", tx.ID, i)
			}
			if _, already := opts.State.Transactions[key]; already {
				summary.TransactionsSkipped++
				markLinked(part, linkedDues, linkedPunishments)
				continue
			}
			tvID, err := store.InsertTransaction(ctx, opts.TeamID, typ, transactionTitle(tx), part.amountCents, tx.BookingDate, tx.ID, part.contributionID, part.assignmentID)
			if err != nil {
				summary.TransactionsSkipped++
				summary.skip("transaction %s (%s): %v", tx.ID, transactionTitle(tx), err)
				continue
			}
			summary.TransactionsCreated++
			if part.contributionID != "" || part.assignmentID != "" {
				summary.TransactionsLinked++
			}
			markLinked(part, linkedDues, linkedPunishments)
			if !store.DryRun {
				opts.State.Transactions[key] = tvID
			}
			if err := saveState("transaction " + key); err != nil {
				return err
			}
		}
	}

	for id := range paidDues {
		if !linkedDues[id] {
			summary.DuesPaidNotLinked++
		}
	}
	for id := range paidPunishments {
		if !linkedPunishments[id] {
			summary.PenaltiesPaidNotLinked++
		}
	}
	return nil
}

// txPart is one Teamverwaltung transaction written for (part of) a
// SpielerPlus ledger entry.
type txPart struct {
	amountCents    int64
	contributionID string
	assignmentID   string
	dueMemberID    string
	punishmentID   string
}

func markLinked(p txPart, dues, punishments map[string]bool) {
	if p.dueMemberID != "" {
		dues[p.dueMemberID] = true
	}
	if p.punishmentID != "" {
		punishments[p.punishmentID] = true
	}
}

// splitTransaction maps one SpielerPlus ledger entry onto Teamverwaltung
// transactions. A Teamverwaltung transaction links to at most one
// contribution or penalty assignment, while a SpielerPlus payment can be
// allocated to several dues/punishments at once - so an income entry with
// allocations is split into one linked transaction per allocation (plus an
// unlinked remainder, if any). Everything else maps 1:1, unlinked.
func splitTransaction(tx spielerplus.TeamfundTransaction, income bool, contributionFor, assignmentFor map[string]string) []txPart {
	if !income || len(tx.Allocations) == 0 {
		return []txPart{{amountCents: tx.AmountCents}}
	}
	var parts []txPart
	var allocated int64
	for _, a := range tx.Allocations {
		if a.AmountCents <= 0 {
			continue
		}
		p := txPart{amountCents: a.AmountCents}
		switch a.SourceType {
		case "due_member":
			p.contributionID, p.dueMemberID = contributionFor[a.SourceID], a.SourceID
		case "punishment":
			p.assignmentID, p.punishmentID = assignmentFor[a.SourceID], a.SourceID
		}
		if p.contributionID == "" && p.assignmentID == "" {
			// Target wasn't imported (e.g. unmatched member) - keep the
			// money, just unlinked.
			p.dueMemberID, p.punishmentID = "", ""
		}
		parts = append(parts, p)
		allocated += a.AmountCents
	}
	if rest := tx.AmountCents - allocated; rest > 0 {
		parts = append(parts, txPart{amountCents: rest})
	}
	if len(parts) == 0 {
		return []txPart{{amountCents: tx.AmountCents}}
	}
	return parts
}

// transactionTitle builds a readable title: the entry's own subject (or
// purpose text), falling back to its type, plus the member it belongs to -
// Teamverwaltung's transactions have no member column, so the name would
// otherwise be lost for unlinked entries.
func transactionTitle(tx spielerplus.TeamfundTransaction) string {
	title := tx.Subject
	if title == "" {
		title = tx.PurposeText
	}
	if title == "" {
		switch {
		case tx.Type == "due":
			title = "Beitrag"
		case tx.Type == "punishment":
			title = "Strafe"
		case tx.Type == "other_income":
			title = "Sonstige Einnahme"
		case tx.Direction == "withdrawal":
			title = "Auszahlung"
		default:
			title = "Einzahlung"
		}
	}
	if tx.Member != nil {
		name := tx.Member.Name
		if name == "" {
			name = tx.Member.OriginalName
		}
		if name != "" && !strings.Contains(title, name) {
			title += " - " + name
		}
	}
	return title
}
