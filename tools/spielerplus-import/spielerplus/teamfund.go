package spielerplus

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// SpielerPlus moved its whole Mannschaftskasse (cashbox ledger, membership
// dues, penalty catalog and assigned punishments) to a new Nuxt SPA under
// /nu/teamfund in late 2026 - the old server-rendered /cashbox,
// /cashbox/dues, /punishment-catalog/index and /punishments/index pages
// now all redirect there. The SPA reads its data from a JSON:API-style
// REST backend, confirmed from a live session (Nuxt runtime config
// `openFetch.backend.baseURL` plus the endpoint paths in its JS bundle):
//
//	GET {teamfundAPIBase}/v1/teams/{team}/teamfund/transactions?page=N
//	GET {teamfundAPIBase}/v1/teams/{team}/teamfund/dues?is_archived=false|true&page=N
//	GET {teamfundAPIBase}/v1/teams/{team}/teamfund/dues/{due}/members?page=N
//	GET {teamfundAPIBase}/v1/teams/{team}/teamfund/punishment-catalog?is_archived=false|true&page=N
//	GET {teamfundAPIBase}/v1/teams/{team}/teamfund/punishments?page=N
//
// Every list response is `{"data":[{"id","type","attributes":{...}}],
// "meta":{"current_page","last_page","total",...}}`.
//
// Authentication is a short-lived (10 minute) bearer JWT, minted from the
// regular www.spielerplus.de session via GET /auth/refresh-token (which
// returns `{"access_token": ...}` and also rotates the session's
// _identity_token/_identity_refresh_token cookies - the Client's cookie jar
// keeps those current, see SessionCookieHeader). {team} is the active
// team's numeric id from GET /api/user/meta.
//
// This importer only ever issues GETs against this API. In particular it
// never touches POST .../teamfund/ledger, which is not a read but the
// "create a ledger" onboarding call.
const (
	teamfundAPIBase  = "https://teamplus-main.service.spielerplus.de/api"
	tokenRefreshPath = "/auth/refresh-token"
	userMetaPath     = "/api/user/meta"
	// tokenMaxAge re-mints the bearer token a bit before its observed
	// 10-minute lifetime runs out.
	tokenMaxAge = 8 * time.Minute
	// maxAPIPages guards against a pagination loop that never terminates.
	maxAPIPages = 500
)

// TeamfundMember is a member reference inside a teamfund API record. Its ID
// is a teamfund-internal id, unrelated to the /user/view?id= ids the
// HTML pages use - so members can only be matched to the imported roster
// by name (Name, falling back to OriginalName).
type TeamfundMember struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	OriginalName string `json:"original_name"`
}

// TeamfundAllocation links (part of) a transaction to what it paid for.
type TeamfundAllocation struct {
	AmountCents int64 `json:"amount_cents"`
	// SourceType is "due_member" (SourceID = a TeamfundDueMember.ID) or
	// "punishment" (SourceID = a TeamfundPunishment.ID).
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id"`
}

// TeamfundTransaction is one cashbox ledger entry.
type TeamfundTransaction struct {
	ID string
	// Direction is "deposit" or "withdrawal".
	Direction string
	// Type is e.g. "direct", "due", "punishment", "other_income", "mixed".
	Type              string
	AmountCents       int64
	BookingDate       time.Time
	Subject           string
	PurposeText       string
	Member            *TeamfundMember
	IsReversed        bool
	ReversalOfEntryID string
	Allocations       []TeamfundAllocation
}

// TeamfundDue is one membership due ("Beitrag") definition.
type TeamfundDue struct {
	ID          string
	Name        string
	AmountCents int64
	DueDate     time.Time // zero if none
	IsArchived  bool
	Members     []TeamfundDueMember
}

// TeamfundDueMember is one member's status for one due.
type TeamfundDueMember struct {
	ID     string
	Member TeamfundMember
	// Status is "paid", "open" or "exempted".
	Status                 string
	PaidDate               time.Time // zero if none
	CoveringTransactionIDs []string
}

// TeamfundCatalogEntry is one penalty catalog ("Strafenkatalog") entry.
type TeamfundCatalogEntry struct {
	ID string
	// Type is "monetary" or "material" (e.g. "a crate of beer").
	Type        string
	Name        string
	Subject     string
	AmountCents int64
	IsVariable  bool
	IsArchived  bool
}

// TeamfundPunishment is one punishment assigned to a member.
type TeamfundPunishment struct {
	ID             string
	Member         *TeamfundMember
	CatalogEntryID string
	Name           string
	// Kind is "monetary" or "material".
	Kind        string
	Status      string // "paid" or "open"
	AmountCents int64
	Subject     string
	Date        time.Time
}

// Teamfund is everything the importer reads from the teamfund API.
type Teamfund struct {
	Transactions []TeamfundTransaction
	Dues         []TeamfundDue
	Catalog      []TeamfundCatalogEntry
	Punishments  []TeamfundPunishment
}

type apiResource struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Attributes json.RawMessage `json:"attributes"`
}

type apiPage struct {
	Data []apiResource `json:"data"`
	Meta struct {
		CurrentPage int `json:"current_page"`
		LastPage    int `json:"last_page"`
	} `json:"meta"`
}

// parseAPIPage decodes one JSON:API list page.
func parseAPIPage(body []byte) (apiPage, error) {
	var p apiPage
	if err := json.Unmarshal(body, &p); err != nil {
		return p, fmt.Errorf("spielerplus: decode teamfund API page: %w", err)
	}
	return p, nil
}

// apiDate parses the API's dates, which come either as plain "2006-01-02"
// or as RFC 3339 timestamps. Empty input yields the zero time.
func apiDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("unrecognized date %q", s)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

// optString unwraps the API's nullable strings.
func optString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func parseTransaction(r apiResource) (TeamfundTransaction, error) {
	var a struct {
		Direction         string          `json:"direction"`
		Type              string          `json:"type"`
		AmountCents       int64           `json:"amount_cents"`
		BookingDate       string          `json:"booking_date"`
		Subject           *string         `json:"subject"`
		PurposeText       *string         `json:"purpose_text"`
		Member            *TeamfundMember `json:"member"`
		IsReversed        bool            `json:"is_reversed"`
		ReversalOfEntryID *string         `json:"reversal_of_entry_id"`
		Allocations       []apiResource   `json:"allocations"`
	}
	if err := json.Unmarshal(r.Attributes, &a); err != nil {
		return TeamfundTransaction{}, fmt.Errorf("transaction %s: %w", r.ID, err)
	}
	date, err := apiDate(a.BookingDate)
	if err != nil {
		return TeamfundTransaction{}, fmt.Errorf("transaction %s: booking_date: %w", r.ID, err)
	}
	tx := TeamfundTransaction{
		ID:                r.ID,
		Direction:         a.Direction,
		Type:              a.Type,
		AmountCents:       a.AmountCents,
		BookingDate:       date,
		Subject:           strings.TrimSpace(optString(a.Subject)),
		PurposeText:       strings.TrimSpace(optString(a.PurposeText)),
		Member:            a.Member,
		IsReversed:        a.IsReversed,
		ReversalOfEntryID: optString(a.ReversalOfEntryID),
	}
	for _, alloc := range a.Allocations {
		var al TeamfundAllocation
		if err := json.Unmarshal(alloc.Attributes, &al); err != nil {
			return TeamfundTransaction{}, fmt.Errorf("transaction %s: allocation %s: %w", r.ID, alloc.ID, err)
		}
		tx.Allocations = append(tx.Allocations, al)
	}
	return tx, nil
}

func parseDue(r apiResource) (TeamfundDue, error) {
	var a struct {
		Name        string  `json:"name"`
		AmountCents int64   `json:"amount_cents"`
		DueDate     *string `json:"due_date"`
		IsArchived  bool    `json:"is_archived"`
	}
	if err := json.Unmarshal(r.Attributes, &a); err != nil {
		return TeamfundDue{}, fmt.Errorf("due %s: %w", r.ID, err)
	}
	date, err := apiDate(optString(a.DueDate))
	if err != nil {
		return TeamfundDue{}, fmt.Errorf("due %s: due_date: %w", r.ID, err)
	}
	return TeamfundDue{ID: r.ID, Name: strings.TrimSpace(a.Name), AmountCents: a.AmountCents, DueDate: date, IsArchived: a.IsArchived}, nil
}

func parseDueMember(r apiResource) (TeamfundDueMember, error) {
	var a struct {
		Member                 TeamfundMember `json:"member"`
		Status                 string         `json:"status"`
		PaidDate               *string        `json:"paid_date"`
		CoveringTransactionIDs []string       `json:"covering_transaction_ids"`
	}
	if err := json.Unmarshal(r.Attributes, &a); err != nil {
		return TeamfundDueMember{}, fmt.Errorf("due member %s: %w", r.ID, err)
	}
	paid, err := apiDate(optString(a.PaidDate))
	if err != nil {
		return TeamfundDueMember{}, fmt.Errorf("due member %s: paid_date: %w", r.ID, err)
	}
	return TeamfundDueMember{ID: r.ID, Member: a.Member, Status: a.Status, PaidDate: paid, CoveringTransactionIDs: a.CoveringTransactionIDs}, nil
}

func parseCatalogEntry(r apiResource) (TeamfundCatalogEntry, error) {
	var a struct {
		Type        string  `json:"type"`
		Name        string  `json:"name"`
		Subject     *string `json:"subject"`
		AmountCents *int64  `json:"amount_cents"`
		IsVariable  bool    `json:"is_variable"`
		IsArchived  bool    `json:"is_archived"`
	}
	if err := json.Unmarshal(r.Attributes, &a); err != nil {
		return TeamfundCatalogEntry{}, fmt.Errorf("catalog entry %s: %w", r.ID, err)
	}
	e := TeamfundCatalogEntry{ID: r.ID, Type: a.Type, Name: strings.TrimSpace(a.Name), Subject: optString(a.Subject), IsVariable: a.IsVariable, IsArchived: a.IsArchived}
	if a.AmountCents != nil {
		e.AmountCents = *a.AmountCents
	}
	return e, nil
}

func parsePunishment(r apiResource) (TeamfundPunishment, error) {
	var a struct {
		Member         *TeamfundMember `json:"member"`
		CatalogEntryID *string         `json:"catalog_entry_id"`
		Name           string          `json:"name"`
		Kind           string          `json:"punishment_kind"`
		Status         string          `json:"status"`
		AmountCents    *int64          `json:"amount_cents"`
		Subject        *string         `json:"subject"`
		Date           string          `json:"date"`
	}
	if err := json.Unmarshal(r.Attributes, &a); err != nil {
		return TeamfundPunishment{}, fmt.Errorf("punishment %s: %w", r.ID, err)
	}
	date, err := apiDate(a.Date)
	if err != nil {
		return TeamfundPunishment{}, fmt.Errorf("punishment %s: date: %w", r.ID, err)
	}
	p := TeamfundPunishment{ID: r.ID, Member: a.Member, CatalogEntryID: optString(a.CatalogEntryID), Name: strings.TrimSpace(a.Name), Kind: a.Kind, Status: a.Status, Subject: optString(a.Subject), Date: date}
	if a.AmountCents != nil {
		p.AmountCents = *a.AmountCents
	}
	return p, nil
}

// teamfundAuth holds the minted bearer token and the teamfund team id.
type teamfundAuth struct {
	mu       sync.Mutex
	token    string
	mintedAt time.Time
}

// ErrTeamfundUnauthorized is returned when the teamfund API rejects even a
// freshly minted token.
var ErrTeamfundUnauthorized = errors.New("spielerplus: teamfund API rejected the session (401) even after minting a fresh token - capture a fresh session cookie")

// mintToken fetches a fresh bearer token for the teamfund API from the
// regular www.spielerplus.de session (see the package-level comment above).
func (c *Client) mintToken() (string, error) {
	c.throttle()
	req, err := http.NewRequest(http.MethodGet, c.baseURL+tokenRefreshPath, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("spielerplus: GET %s: %w", tokenRefreshPath, err)
	}
	defer resp.Body.Close()
	if strings.Contains(resp.Request.URL.Path, "/site/login") {
		return "", ErrNotAuthenticated
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("spielerplus: GET %s: unexpected status %s", tokenRefreshPath, resp.Status)
	}
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("spielerplus: decode %s response: %w", tokenRefreshPath, err)
	}
	if body.AccessToken == "" {
		return "", fmt.Errorf("spielerplus: %s returned no access_token", tokenRefreshPath)
	}
	return body.AccessToken, nil
}

func (c *Client) bearer(forceRefresh bool) (string, error) {
	c.tf.mu.Lock()
	defer c.tf.mu.Unlock()
	if !forceRefresh && c.tf.token != "" && time.Since(c.tf.mintedAt) < tokenMaxAge {
		return c.tf.token, nil
	}
	tok, err := c.mintToken()
	if err != nil {
		return "", err
	}
	c.tf.token, c.tf.mintedAt = tok, time.Now()
	return tok, nil
}

// apiGet issues an authenticated GET against rawURL, re-minting the token
// once on a 401.
func (c *Client) apiGet(rawURL string) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.bearer(attempt > 0)
		if err != nil {
			return nil, err
		}
		c.throttle()
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", browserUserAgent)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "de")
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("spielerplus: GET %s: %w", rawURL, err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("spielerplus: read %s: %w", rawURL, err)
		}
		switch {
		case resp.StatusCode == http.StatusUnauthorized && attempt == 0:
			continue
		case resp.StatusCode == http.StatusUnauthorized:
			return nil, ErrTeamfundUnauthorized
		case resp.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("spielerplus: GET %s: unexpected status %s", rawURL, resp.Status)
		}
		return body, nil
	}
	return nil, ErrTeamfundUnauthorized
}

// FetchTeamfundTeamID returns the active team's numeric id as used by the
// teamfund API (GET /api/user/meta's "teamId").
func (c *Client) FetchTeamfundTeamID() (string, error) {
	body, err := c.apiGet(c.baseURL + userMetaPath)
	if err != nil {
		return "", err
	}
	var meta struct {
		TeamID json.Number `json:"teamId"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return "", fmt.Errorf("spielerplus: decode %s: %w", userMetaPath, err)
	}
	if meta.TeamID == "" {
		return "", fmt.Errorf("spielerplus: %s has no teamId", userMetaPath)
	}
	return meta.TeamID.String(), nil
}

// apiList fetches every page of a teamfund list endpoint.
func (c *Client) apiList(teamID, path string, query url.Values) ([]apiResource, error) {
	var out []apiResource
	for page := 1; page <= maxAPIPages; page++ {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("page", fmt.Sprint(page))
		u := fmt.Sprintf("%s/v1/teams/%s/teamfund%s?%s", c.teamfundBase, url.PathEscape(teamID), path, q.Encode())
		body, err := c.apiGet(u)
		if err != nil {
			return nil, err
		}
		p, err := parseAPIPage(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, p.Data...)
		if p.Meta.LastPage == 0 || p.Meta.CurrentPage >= p.Meta.LastPage {
			return out, nil
		}
	}
	return nil, fmt.Errorf("spielerplus: %s: more than %d pages", path, maxAPIPages)
}

// FetchTeamfund reads the team's whole cashbox from the teamfund API:
// transactions, dues (active and archived, each with every member's
// status), the penalty catalog (active and archived) and all punishments.
func (c *Client) FetchTeamfund() (*Teamfund, error) {
	teamID, err := c.FetchTeamfundTeamID()
	if err != nil {
		return nil, err
	}
	tf := &Teamfund{}

	txRes, err := c.apiList(teamID, "/transactions", nil)
	if err != nil {
		return nil, err
	}
	for _, r := range txRes {
		tx, err := parseTransaction(r)
		if err != nil {
			return nil, err
		}
		tf.Transactions = append(tf.Transactions, tx)
	}

	for _, archived := range []string{"false", "true"} {
		dueRes, err := c.apiList(teamID, "/dues", url.Values{"is_archived": {archived}})
		if err != nil {
			return nil, err
		}
		for _, r := range dueRes {
			due, err := parseDue(r)
			if err != nil {
				return nil, err
			}
			memRes, err := c.apiList(teamID, "/dues/"+url.PathEscape(due.ID)+"/members", nil)
			if err != nil {
				return nil, err
			}
			for _, mr := range memRes {
				dm, err := parseDueMember(mr)
				if err != nil {
					return nil, err
				}
				due.Members = append(due.Members, dm)
			}
			tf.Dues = append(tf.Dues, due)
		}

		catRes, err := c.apiList(teamID, "/punishment-catalog", url.Values{"is_archived": {archived}})
		if err != nil {
			return nil, err
		}
		for _, r := range catRes {
			e, err := parseCatalogEntry(r)
			if err != nil {
				return nil, err
			}
			tf.Catalog = append(tf.Catalog, e)
		}
	}

	pRes, err := c.apiList(teamID, "/punishments", nil)
	if err != nil {
		return nil, err
	}
	for _, r := range pRes {
		p, err := parsePunishment(r)
		if err != nil {
			return nil, err
		}
		tf.Punishments = append(tf.Punishments, p)
	}
	return tf, nil
}
