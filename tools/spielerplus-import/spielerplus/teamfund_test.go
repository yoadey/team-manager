package spielerplus

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Fixtures mirror the shape of live teamfund API responses (JSON:API,
// captured Dec 2026), with made-up values.
const txPage1 = `{"data":[
 {"id":"tx1","type":"transactions","attributes":{"direction":"deposit","type":"due","amount_cents":4000,"booking_date":"2025-11-12","subject":"Teamkasse","purpose_text":null,"is_reversed":false,"reversal_of_entry_id":null,
  "member":{"id":"m1","name":"Anna Beispiel","original_name":"Anna B.","avatar":null,"left_team_at":null,"roles":[]},
  "allocations":[
   {"id":"al1","type":"transaction_allocations","attributes":{"amount_cents":2000,"entry_id":"e1","source_id":"dm1","source_type":"due_member","subject":null}},
   {"id":"al2","type":"transaction_allocations","attributes":{"amount_cents":2000,"entry_id":"e1","source_id":"dm2","source_type":"due_member","subject":null}}]}}],
 "meta":{"current_page":1,"last_page":2,"total":2,"per_page":1}}`

const txPage2 = `{"data":[
 {"id":"tx2","type":"transactions","attributes":{"direction":"withdrawal","type":"direct","amount_cents":1500,"booking_date":"2026-01-03T10:00:00+01:00","subject":null,"purpose_text":"Schminke","is_reversed":false,"reversal_of_entry_id":null,"member":null,"allocations":[]}}],
 "meta":{"current_page":2,"last_page":2,"total":2,"per_page":1}}`

const duesActive = `{"data":[{"id":"d1","type":"dues","attributes":{"name":"Teamkasse1","amount_cents":2000,"due_date":"2026-10-17","is_archived":false,"is_used":true}}],"meta":{"current_page":1,"last_page":1}}`

const dueMembers = `{"data":[
 {"id":"dm1","type":"due_member_statuses","attributes":{"status":"paid","paid_date":"2025-11-12","allocated_cents":2000,"covering_transaction_ids":["tx1"],"member":{"id":"m1","name":"Anna Beispiel","original_name":null}}},
 {"id":"dm3","type":"due_member_statuses","attributes":{"status":"exempted","paid_date":null,"allocated_cents":0,"covering_transaction_ids":[],"member":{"id":"m2","name":"Ben","original_name":null}}}],
 "meta":{"current_page":1,"last_page":1}}`

const catalog = `{"data":[
 {"id":"c1","type":"punishment_catalog_entries","attributes":{"type":"monetary","name":"Zu spät","subject":null,"amount_cents":200,"is_variable":false,"is_archived":false,"has_assignments":true}},
 {"id":"c2","type":"punishment_catalog_entries","attributes":{"type":"material","name":"Kuchen","subject":"Kuchen","amount_cents":null,"is_variable":false,"is_archived":false,"has_assignments":false}}],
 "meta":{"current_page":1,"last_page":1}}`

const punishments = `{"data":[
 {"id":"p1","type":"punishments","attributes":{"member":{"id":"m1","name":"Anna Beispiel"},"catalog_entry_id":"c1","name":"Zu spät","punishment_kind":"monetary","status":"open","amount_cents":200,"subject":null,"date":"2026-03-01"}}],
 "meta":{"current_page":1,"last_page":1}}`

const emptyPage = `{"data":[],"meta":{"current_page":1,"last_page":1}}`

func TestFetchTeamfund_EndToEnd(t *testing.T) {
	var mints, unauthorizedOnce int32
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/refresh-token", func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&mints, 1)
		http.SetCookie(w, &http.Cookie{Name: "_identity_refresh_token", Value: fmt.Sprintf("rotated%d", n), Domain: ".spielerplus.de"})
		fmt.Fprintf(w, `{"access_token":"tok%d"}`, n)
	})
	mux.HandleFunc("/api/user/meta", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer tok") {
			t.Errorf("user/meta without bearer token")
		}
		fmt.Fprint(w, `{"id":"u1","teamId":505295,"userName":"x"}`)
	})
	mux.HandleFunc("/v1/teams/505295/teamfund/transactions", func(w http.ResponseWriter, r *http.Request) {
		// The first call pretends the token expired, to exercise re-minting.
		if atomic.CompareAndSwapInt32(&unauthorizedOnce, 0, 1) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"message":"Unauthenticated."}`)
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET only", r.Method)
		}
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, txPage2)
			return
		}
		fmt.Fprint(w, txPage1)
	})
	mux.HandleFunc("/v1/teams/505295/teamfund/dues", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("is_archived") == "true" {
			fmt.Fprint(w, emptyPage)
			return
		}
		fmt.Fprint(w, duesActive)
	})
	mux.HandleFunc("/v1/teams/505295/teamfund/dues/d1/members", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, dueMembers) })
	mux.HandleFunc("/v1/teams/505295/teamfund/punishment-catalog", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("is_archived") == "true" {
			fmt.Fprint(w, emptyPage)
			return
		}
		fmt.Fprint(w, catalog)
	})
	mux.HandleFunc("/v1/teams/505295/teamfund/punishments", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, punishments) })

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := NewClient("SID=a; _identity_refresh_token=orig", WithRequestDelay(0))
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	c.teamfundBase = srv.URL

	tf, err := c.FetchTeamfund()
	if err != nil {
		t.Fatalf("FetchTeamfund() error = %v", err)
	}
	if mints != 2 {
		t.Errorf("token minted %d times, want 2 (initial + after the 401)", mints)
	}

	if len(tf.Transactions) != 2 {
		t.Fatalf("transactions = %d, want 2 (paginated)", len(tf.Transactions))
	}
	tx := tf.Transactions[0]
	if tx.Direction != "deposit" || tx.AmountCents != 4000 || tx.Subject != "Teamkasse" || tx.Member == nil || tx.Member.Name != "Anna Beispiel" {
		t.Errorf("tx1 = %+v", tx)
	}
	if !tx.BookingDate.Equal(time.Date(2025, 11, 12, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("tx1 date = %v", tx.BookingDate)
	}
	if len(tx.Allocations) != 2 || tx.Allocations[1].SourceID != "dm2" || tx.Allocations[1].SourceType != "due_member" {
		t.Errorf("tx1 allocations = %+v", tx.Allocations)
	}
	if tx2 := tf.Transactions[1]; tx2.PurposeText != "Schminke" || tx2.Member != nil || !tx2.BookingDate.Equal(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("tx2 = %+v", tx2)
	}

	if len(tf.Dues) != 1 || tf.Dues[0].Name != "Teamkasse1" || tf.Dues[0].AmountCents != 2000 || len(tf.Dues[0].Members) != 2 {
		t.Fatalf("dues = %+v", tf.Dues)
	}
	if dm := tf.Dues[0].Members[0]; dm.Status != "paid" || dm.Member.Name != "Anna Beispiel" || len(dm.CoveringTransactionIDs) != 1 {
		t.Errorf("due member = %+v", dm)
	}
	if len(tf.Catalog) != 2 || tf.Catalog[0].AmountCents != 200 || tf.Catalog[1].Type != "material" || tf.Catalog[1].AmountCents != 0 {
		t.Errorf("catalog = %+v", tf.Catalog)
	}
	if len(tf.Punishments) != 1 || tf.Punishments[0].CatalogEntryID != "c1" || tf.Punishments[0].Status != "open" {
		t.Errorf("punishments = %+v", tf.Punishments)
	}

	// The rotated cookie replaced the original one rather than being sent
	// alongside it (see sessionJar).
	if got := c.SessionCookieHeader(); strings.Contains(got, "=orig") || !strings.Contains(got, "_identity_refresh_token=rotated2") {
		t.Errorf("SessionCookieHeader() = %q, want the rotated refresh token only", got)
	}
}

func TestSessionJar_RotationReplacesAndNotifies(t *testing.T) {
	var notified []string
	c, err := NewClient("SID=a; tok=old", WithRequestDelay(0), WithCookieSink(func(h string) { notified = append(notified, h) }))
	if err != nil {
		t.Fatal(err)
	}
	u := mustURL(t, "https://www.spielerplus.de/auth/refresh-token")
	c.jar.SetCookies(u, []*http.Cookie{{Name: "tok", Value: "new", Domain: ".spielerplus.de"}})
	if got := c.jar.Cookies(u); len(got) != 2 || got[1].Value != "new" {
		t.Errorf("cookies = %v, want SID + tok=new", got)
	}
	if len(notified) != 1 || notified[0] != "SID=a; tok=new" {
		t.Errorf("sink calls = %q", notified)
	}
	// Unchanged value: no notification. Other hosts: never get the session.
	c.jar.SetCookies(u, []*http.Cookie{{Name: "tok", Value: "new"}})
	if len(notified) != 1 {
		t.Errorf("sink called for an unchanged cookie")
	}
	if got := c.jar.Cookies(mustURL(t, "https://teamplus-main.service.spielerplus.de/api")); len(got) != 0 {
		t.Errorf("session cookies leaked to the API host: %v", got)
	}
}

func TestAPIDate(t *testing.T) {
	for in, want := range map[string]string{
		"":                          "0001-01-01",
		"2026-10-17":                "2026-10-17",
		"2026-12-04T23:30:00+01:00": "2026-12-04",
	} {
		got, err := apiDate(in)
		if err != nil || got.Format("2006-01-02") != want {
			t.Errorf("apiDate(%q) = %v, %v; want %s", in, got, err, want)
		}
	}
	if _, err := apiDate("17.10.2026"); err == nil {
		t.Errorf("apiDate accepted a non-API format")
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
