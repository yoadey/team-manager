package importrun

import (
	"reflect"
	"testing"

	"github.com/yoadey/team-manager/tools/spielerplus-import/spielerplus"
)

func TestSplitTransaction(t *testing.T) {
	contributions := map[string]string{"dm1": "c-1", "dm2": "c-2"}
	assignments := map[string]string{"p1": "a-1"}
	alloc := func(typ, id string, cents int64) spielerplus.TeamfundAllocation {
		return spielerplus.TeamfundAllocation{SourceType: typ, SourceID: id, AmountCents: cents}
	}

	tests := []struct {
		name   string
		tx     spielerplus.TeamfundTransaction
		income bool
		want   []txPart
	}{
		{"unallocated", spielerplus.TeamfundTransaction{AmountCents: 500}, true, []txPart{{amountCents: 500}}},
		{"one due", spielerplus.TeamfundTransaction{AmountCents: 2000, Allocations: []spielerplus.TeamfundAllocation{alloc("due_member", "dm1", 2000)}}, true,
			[]txPart{{amountCents: 2000, contributionID: "c-1", dueMemberID: "dm1"}}},
		{"two dues + punishment + remainder", spielerplus.TeamfundTransaction{AmountCents: 5000, Allocations: []spielerplus.TeamfundAllocation{
			alloc("due_member", "dm1", 2000), alloc("due_member", "dm2", 2000), alloc("punishment", "p1", 200)}}, true,
			[]txPart{
				{amountCents: 2000, contributionID: "c-1", dueMemberID: "dm1"},
				{amountCents: 2000, contributionID: "c-2", dueMemberID: "dm2"},
				{amountCents: 200, assignmentID: "a-1", punishmentID: "p1"},
				{amountCents: 800},
			}},
		{"target not imported stays unlinked", spielerplus.TeamfundTransaction{AmountCents: 2000, Allocations: []spielerplus.TeamfundAllocation{alloc("due_member", "dm9", 2000)}}, true,
			[]txPart{{amountCents: 2000}}},
		{"expense is never linked", spielerplus.TeamfundTransaction{AmountCents: 2000, Allocations: []spielerplus.TeamfundAllocation{alloc("due_member", "dm1", 2000)}}, false,
			[]txPart{{amountCents: 2000}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitTransaction(tt.tx, tt.income, contributions, assignments)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("splitTransaction() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTransactionTitle(t *testing.T) {
	m := &spielerplus.TeamfundMember{Name: "Anna Beispiel"}
	tests := []struct {
		tx   spielerplus.TeamfundTransaction
		want string
	}{
		{spielerplus.TeamfundTransaction{Subject: "Teamkasse", Member: m}, "Teamkasse - Anna Beispiel"},
		{spielerplus.TeamfundTransaction{Subject: "Beitrag Anna Beispiel", Member: m}, "Beitrag Anna Beispiel"},
		{spielerplus.TeamfundTransaction{PurposeText: "Schminke"}, "Schminke"},
		{spielerplus.TeamfundTransaction{Type: "due", Member: m}, "Beitrag - Anna Beispiel"},
		{spielerplus.TeamfundTransaction{Type: "direct", Direction: "withdrawal"}, "Auszahlung"},
		{spielerplus.TeamfundTransaction{Type: "direct", Direction: "deposit", Member: &spielerplus.TeamfundMember{OriginalName: "Ben"}}, "Einzahlung - Ben"},
	}
	for _, tt := range tests {
		if got := transactionTitle(tt.tx); got != tt.want {
			t.Errorf("transactionTitle(%+v) = %q, want %q", tt.tx, got, tt.want)
		}
	}
}

func TestMemberMatcher(t *testing.T) {
	m := newMemberMatcher(map[string]string{"Anna Beispiel": "u-anna", "Ben Muster": "u-ben"})
	tests := []struct {
		member *spielerplus.TeamfundMember
		want   string
		ok     bool
	}{
		{&spielerplus.TeamfundMember{Name: "Anna Beispiel"}, "u-anna", true},
		{&spielerplus.TeamfundMember{Name: "anna  beispiel"}, "u-anna", true},
		{&spielerplus.TeamfundMember{Name: "Benni", OriginalName: "Ben Muster"}, "u-ben", true},
		{&spielerplus.TeamfundMember{Name: "Carla"}, "", false},
		{nil, "", false},
	}
	for _, tt := range tests {
		got, ok := m.match(tt.member)
		if got != tt.want || ok != tt.ok {
			t.Errorf("match(%+v) = %q, %v; want %q, %v", tt.member, got, ok, tt.want, tt.ok)
		}
	}
}
