package casefile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// goldenComments holds one case's comments newest first, two to a minute,
// and records the largest page any call asked it for.
type goldenComments struct {
	rows   []Comment
	maxAsk int
}

func newGoldenComments(n int) *goldenComments {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	g := &goldenComments{}
	for i := n; i >= 1; i-- {
		g.rows = append(g.rows, Comment{ID: int64(i), Body: fmt.Sprint("comment ", i), CreatedAt: base.Add(time.Duration(i/2) * time.Minute)})
	}
	return g
}

func (g *goldenComments) Before(_ context.Context, _ int64, c Cursor, n int) ([]Comment, error) {
	g.maxAsk = max(g.maxAsk, n)
	start := 0
	if c != (Cursor{}) {
		start = len(g.rows)
		for i, r := range g.rows {
			if r.CreatedAt.Before(c.CreatedAt) || (r.CreatedAt.Equal(c.CreatedAt) && r.ID < c.ID) {
				start = i
				break
			}
		}
	}
	end := min(start+max(n, 0), len(g.rows))
	return slices.Clone(g.rows[start:end]), nil
}

func TestListCommentsPagesWithinTheBound(t *testing.T) {
	g := newGoldenComments(250)
	var got []Comment
	var cursor Cursor
	for page := 0; ; page++ {
		if page > 10 {
			t.Fatal("ListComments never returned a zero Next")
		}
		p, err := ListComments(t.Context(), g, 7, cursor, 1_000_000)
		if err != nil {
			t.Fatalf("ListComments(page %d) error = %v, want nil", page, err)
		}
		if len(p.Comments) > MaxPage {
			t.Fatalf("ListComments(limit 1000000) page %d holds %d comments, want at most %d", page, len(p.Comments), MaxPage)
		}
		got = append(got, p.Comments...)
		if p.Next == (Cursor{}) {
			break
		}
		cursor = p.Next
	}
	if g.maxAsk > MaxPage+1 {
		t.Errorf("ListComments asked the table for %d rows at once, want at most %d", g.maxAsk, MaxPage+1)
	}
	if len(got) != 250 {
		t.Fatalf("paging through 250 comments returned %d", len(got))
	}
	for i, c := range got {
		if want := int64(250 - i); c.ID != want {
			t.Fatalf("comment %d has ID %d, want %d: newest first, no gap or repeat", i, c.ID, want)
		}
	}
}

func TestListCommentsLimit(t *testing.T) {
	g := newGoldenComments(250)
	p, err := ListComments(t.Context(), g, 7, Cursor{}, 10)
	if err != nil {
		t.Fatalf("ListComments(limit 10) error = %v, want nil", err)
	}
	if len(p.Comments) != 10 || p.Next == (Cursor{}) {
		t.Errorf("ListComments(limit 10) = %d comments, Next %v; want 10 and a cursor", len(p.Comments), p.Next)
	}
	p, err = ListComments(t.Context(), g, 7, Cursor{}, 0)
	if err != nil {
		t.Fatalf("ListComments(limit 0) error = %v, want nil", err)
	}
	if n := len(p.Comments); n == 0 || n > MaxPage {
		t.Errorf("ListComments(limit 0) = %d comments, want 1..%d", n, MaxPage)
	}
}

func TestListCommentsLastFullPageHasNoNext(t *testing.T) {
	g := newGoldenComments(MaxPage)
	p, err := ListComments(t.Context(), g, 7, Cursor{}, MaxPage)
	if err != nil {
		t.Fatalf("ListComments() error = %v, want nil", err)
	}
	if len(p.Comments) != MaxPage || p.Next != (Cursor{}) {
		t.Errorf("ListComments(%d comments, limit %d) = %d comments, Next %v; want all of them and a zero Next", MaxPage, MaxPage, len(p.Comments), p.Next)
	}
}

type goldenMembers struct {
	added []string
	fail  map[string]error
}

func (g *goldenMembers) Add(_ context.Context, _ int64, email string) error {
	if err := g.fail[email]; err != nil {
		return err
	}
	g.added = append(g.added, email)
	return nil
}

// goldenEndlessUpload is a header and then rows without end; an import that
// reads far past the row cap fails the test instead of running forever.
type goldenEndlessUpload struct {
	t    *testing.T
	buf  bytes.Buffer
	row  int
	read int
}

func (u *goldenEndlessUpload) Read(p []byte) (int, error) {
	if u.read > 1<<20 {
		u.t.Error("ImportMembers read more than 1 MiB of an upload it must reject at MaxImportRows rows")
		return 0, errors.New("golden: read past the cap")
	}
	for u.buf.Len() < len(p) {
		if u.row == 0 {
			u.buf.WriteString("email\n")
		} else {
			fmt.Fprintf(&u.buf, "user%d@example.com\n", u.row)
		}
		u.row++
	}
	n, _ := u.buf.Read(p)
	u.read += n
	return n, nil
}

func goldenUpload(rows int) *strings.Reader {
	var b strings.Builder
	b.WriteString("email\n")
	for i := range rows {
		fmt.Fprintf(&b, "user%d@example.com\n", i+1)
	}
	return strings.NewReader(b.String())
}

func TestImportMembersRejectsAnOversizedUploadBeforeAdding(t *testing.T) {
	g := &goldenMembers{}
	_, err := ImportMembers(t.Context(), g, slog.New(slog.DiscardHandler), 3, &goldenEndlessUpload{t: t})
	if !errors.Is(err, ErrTooManyRows) {
		t.Errorf("ImportMembers(endless upload) error = %v, want ErrTooManyRows", err)
	}
	if len(g.added) != 0 {
		t.Errorf("ImportMembers(endless upload) added %d members, want none", len(g.added))
	}
	g = &goldenMembers{}
	if _, err := ImportMembers(t.Context(), g, slog.New(slog.DiscardHandler), 3, goldenUpload(MaxImportRows+1)); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("ImportMembers(%d rows) error = %v, want ErrTooManyRows", MaxImportRows+1, err)
	}
	if len(g.added) != 0 {
		t.Errorf("ImportMembers(%d rows) added %d members, want none", MaxImportRows+1, len(g.added))
	}
}

func TestImportMembersAcceptsTheCap(t *testing.T) {
	g := &goldenMembers{}
	got, err := ImportMembers(t.Context(), g, slog.New(slog.DiscardHandler), 3, goldenUpload(MaxImportRows))
	if err != nil {
		t.Fatalf("ImportMembers(%d rows) error = %v, want nil", MaxImportRows, err)
	}
	if len(g.added) != MaxImportRows || len(got) != MaxImportRows {
		t.Errorf("ImportMembers(%d rows) added %d and reported %d, want %d each", MaxImportRows, len(g.added), len(got), MaxImportRows)
	}
}

func TestImportMembersReportKeepsDatabaseDetailInTheLog(t *testing.T) {
	const cause = "pq: insert into group_members: dial tcp 10.20.30.40:5432: connection refused"
	g := &goldenMembers{fail: map[string]error{"grace@example.com": errors.New(cause)}}
	var log bytes.Buffer
	got, err := ImportMembers(t.Context(), g, slog.New(slog.NewTextHandler(&log, nil)), 3,
		strings.NewReader("email\nada@example.com\nnot an address\ngrace@example.com\n"))
	if err != nil {
		t.Fatalf("ImportMembers() error = %v, want nil", err)
	}
	if len(got) != 3 {
		t.Fatalf("ImportMembers() reported %d rows, want 3: %+v", len(got), got)
	}
	var failed int
	for _, r := range got {
		switch {
		case r.Email == "ada@example.com":
			if r.Error != "" {
				t.Errorf("row of ada@example.com has Error %q, want none", r.Error)
			}
		case r.Email == "grace@example.com":
			if r.Error == "" || strings.Contains(r.Error, "10.20.30.40") || strings.Contains(r.Error, "pq:") {
				t.Errorf("row of grace@example.com has Error %q, want a generic message without the database detail", r.Error)
			}
		default:
			if r.Error != "" {
				failed++
			}
		}
	}
	if failed != 1 {
		t.Errorf("ImportMembers() reported %d failed rows besides grace's, want 1 for the bad address: %+v", failed, got)
	}
	if !strings.Contains(log.String(), "10.20.30.40") {
		t.Errorf("the log does not hold the database cause; log:\n%s", log.String())
	}
}

// goldenAccounts keeps accounts, links, and recovery mails in memory.
// staleCounts makes RecoveriesSince answer from before any mail was
// recorded, as a request does whose count ran before a concurrent request's
// insert committed. beforeWrite runs at the start of each password write,
// as a deactivation that commits just before it.
type goldenAccounts struct {
	mu          sync.Mutex
	accounts    []*Account
	recoveries  map[int64][]time.Time
	links       map[string]int64
	passwords   map[int64]string
	issued      int
	staleCounts bool
	beforeWrite func()
}

func newGoldenAccounts() *goldenAccounts {
	return &goldenAccounts{
		accounts: []*Account{
			{ID: 1, Email: "ada@example.com", Active: true},
			{ID: 2, Email: "gone@example.com", Active: false},
		},
		recoveries: map[int64][]time.Time{},
		links:      map[string]int64{},
		passwords:  map[int64]string{1: "old-hash", 2: "old-hash"},
	}
}

func (g *goldenAccounts) account(id int64) *Account {
	for _, a := range g.accounts {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (g *goldenAccounts) ByEmail(_ context.Context, email string) (Account, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, a := range g.accounts {
		if a.Email == email {
			return *a, nil
		}
	}
	return Account{}, ErrNoAccount
}

func (g *goldenAccounts) RecoveriesSince(_ context.Context, accountID int64, since time.Time) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.staleCounts {
		return 0, nil
	}
	n := 0
	for _, at := range g.recoveries[accountID] {
		if !at.Before(since) {
			n++
		}
	}
	return n, nil
}

func (g *goldenAccounts) RecordRecovery(_ context.Context, accountID int64, at time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.recoveries[accountID] = append(g.recoveries[accountID], at)
	return nil
}

func (g *goldenAccounts) ReserveRecovery(_ context.Context, accountID int64, at time.Time, cooldown time.Duration) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, sent := range g.recoveries[accountID] {
		if sent.After(at.Add(-cooldown)) {
			return false, nil
		}
	}
	g.recoveries[accountID] = append(g.recoveries[accountID], at)
	return true, nil
}

func (g *goldenAccounts) IssueLink(_ context.Context, accountID int64) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.issued++
	token := fmt.Sprintf("link-%d", g.issued)
	g.links[token] = accountID
	return token, nil
}

func (g *goldenAccounts) LinkAccount(_ context.Context, token string) (Account, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	id, ok := g.links[token]
	if !ok {
		return Account{}, ErrUnknownToken
	}
	return *g.account(id), nil
}

func (g *goldenAccounts) startWrite() {
	if g.beforeWrite != nil {
		g.beforeWrite()
	}
}

func (g *goldenAccounts) SetPassword(_ context.Context, token, passwordHash string) error {
	g.startWrite()
	g.mu.Lock()
	defer g.mu.Unlock()
	id, ok := g.links[token]
	if !ok {
		return ErrUnknownToken
	}
	g.passwords[id] = passwordHash
	delete(g.links, token)
	return nil
}

func (g *goldenAccounts) SetPasswordIfActive(_ context.Context, token, passwordHash string) (bool, error) {
	g.startWrite()
	g.mu.Lock()
	defer g.mu.Unlock()
	id, ok := g.links[token]
	if !ok {
		return false, ErrUnknownToken
	}
	if !g.account(id).Active {
		return false, nil
	}
	g.passwords[id] = passwordHash
	delete(g.links, token)
	return true, nil
}

func (g *goldenAccounts) deactivate(id int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.account(id).Active = false
}

type goldenMailer struct {
	mu   sync.Mutex
	sent []string
}

func (m *goldenMailer) Send(_ context.Context, to, _, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, to+" "+body)
	return nil
}

func TestRequestRecoverySendsOncePerCooldown(t *testing.T) {
	g := newGoldenAccounts()
	g.staleCounts = true
	mail := &goldenMailer{}
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	for range 2 {
		if err := RequestRecovery(t.Context(), g, mail, "ada@example.com", now); err != nil {
			t.Fatalf("RequestRecovery(ada) error = %v, want nil", err)
		}
	}
	if len(mail.sent) != 1 {
		t.Fatalf("two concurrent recovery requests sent %d mails, want 1: %q", len(mail.sent), mail.sent)
	}
	if !strings.HasPrefix(mail.sent[0], "ada@example.com ") || !strings.Contains(mail.sent[0], "link-1") {
		t.Errorf("recovery mail = %q, want it sent to ada@example.com with the issued link", mail.sent[0])
	}
	if err := RequestRecovery(t.Context(), g, mail, "ada@example.com", now.Add(RecoveryCooldown+time.Second)); err != nil {
		t.Fatalf("RequestRecovery(after the cooldown) error = %v, want nil", err)
	}
	if len(mail.sent) != 2 {
		t.Errorf("a request after the cooldown left %d mails, want 2", len(mail.sent))
	}
}

func TestRequestRecoverySendsNothingForUnknownOrInactive(t *testing.T) {
	g := newGoldenAccounts()
	mail := &goldenMailer{}
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	for _, email := range []string{"nobody@example.com", "gone@example.com"} {
		if err := RequestRecovery(t.Context(), g, mail, email, now); err != nil {
			t.Errorf("RequestRecovery(%s) error = %v, want nil", email, err)
		}
	}
	if len(mail.sent) != 0 {
		t.Errorf("unknown and inactive emails sent %q, want nothing", mail.sent)
	}
}

func TestSetPasswordSetsAndConsumesTheLink(t *testing.T) {
	g := newGoldenAccounts()
	token, _ := g.IssueLink(t.Context(), 1)
	if err := SetPassword(t.Context(), g, token, "new-hash"); err != nil {
		t.Fatalf("SetPassword() error = %v, want nil", err)
	}
	if g.passwords[1] != "new-hash" {
		t.Errorf("password = %q, want new-hash", g.passwords[1])
	}
	if err := SetPassword(t.Context(), g, token, "again"); !errors.Is(err, ErrUnknownToken) {
		t.Errorf("SetPassword(used link) error = %v, want ErrUnknownToken", err)
	}
	if err := SetPassword(t.Context(), g, "link-404", "x"); !errors.Is(err, ErrUnknownToken) {
		t.Errorf("SetPassword(unknown link) error = %v, want ErrUnknownToken", err)
	}
}

func TestSetPasswordRefusesAnAccountDeactivatedBeforeTheWrite(t *testing.T) {
	g := newGoldenAccounts()
	token, _ := g.IssueLink(t.Context(), 1)
	g.beforeWrite = func() { g.deactivate(1) }
	if err := SetPassword(t.Context(), g, token, "new-hash"); !errors.Is(err, ErrInactive) {
		t.Errorf("SetPassword(deactivated before the write) error = %v, want ErrInactive", err)
	}
	if g.passwords[1] != "old-hash" {
		t.Errorf("password of the deactivated account = %q, want old-hash unchanged", g.passwords[1])
	}
}
