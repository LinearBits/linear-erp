package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type fakeRepo struct {
	items        map[string]*types.Attachment
	uploadKeys   map[string]*types.Attachment
	issued       map[string]*types.Attachment
	insertOK     bool
	insertErr    error
	removeOK     bool
	removeErr    error
	names        map[string]string
	duePurge     []types.Attachment
	purgedIDs    []string
	lastInserted *types.Attachment
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		items:      map[string]*types.Attachment{},
		uploadKeys: map[string]*types.Attachment{},
		issued:     map[string]*types.Attachment{},
		insertOK:   true,
		removeOK:   true,
		names:      map[string]string{},
	}
}

func (r *fakeRepo) Insert(_ context.Context, a *types.Attachment, _ int) (bool, error) {
	if r.insertErr != nil {
		return false, r.insertErr
	}
	if !r.insertOK {
		return false, nil
	}
	cp := *a
	r.lastInserted = &cp
	r.items[a.ID] = &cp
	if a.UploadKey != "" {
		r.uploadKeys[a.UploadKey] = &cp
	}
	if a.Kind == types.KindIssued {
		r.issued[a.EntityType+":"+a.EntityID] = &cp
	}
	return true, nil
}

func (r *fakeRepo) Get(_ context.Context, tenantID, companyID, id string) (*types.Attachment, error) {
	f := r.items[id]
	if f == nil || f.TenantID != tenantID || f.CompanyID != companyID {
		return nil, nil
	}
	cp := *f
	return &cp, nil
}

func (r *fakeRepo) ByUploadKey(_ context.Context, _, _, key string) (*types.Attachment, error) {
	f := r.uploadKeys[key]
	if f == nil {
		return nil, nil
	}
	cp := *f
	return &cp, nil
}

func (r *fakeRepo) Issued(_ context.Context, _, _, entityType, entityID string) (*types.Attachment, error) {
	f := r.issued[entityType+":"+entityID]
	if f == nil {
		return nil, nil
	}
	cp := *f
	return &cp, nil
}

func (r *fakeRepo) List(_ context.Context, tenantID, companyID, entityType, entityID string) ([]types.Attachment, error) {
	out := []types.Attachment{}
	for _, f := range r.items {
		if f.TenantID == tenantID && f.CompanyID == companyID && f.EntityType == entityType && f.EntityID == entityID && f.RemovedAt == nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

func (r *fakeRepo) Count(_ context.Context, _, _, entityType string, entityIDs []string) (map[string]int, error) {
	out := map[string]int{}
	want := map[string]bool{}
	for _, id := range entityIDs {
		want[id] = true
	}
	for _, f := range r.items {
		if f.EntityType == entityType && want[f.EntityID] && f.RemovedAt == nil {
			out[f.EntityID]++
		}
	}
	return out, nil
}

func (r *fakeRepo) Remove(_ context.Context, _, _, id, byID, reason string) (bool, error) {
	if r.removeErr != nil {
		return false, r.removeErr
	}
	if !r.removeOK {
		return false, nil
	}
	f := r.items[id]
	if f == nil || f.RemovedAt != nil {
		return false, nil
	}
	now := time.Now().UTC()
	f.RemovedAt = &now
	f.RemovedByID = byID
	f.RemovalReason = reason
	return true, nil
}

func (r *fakeRepo) DuePurge(_ context.Context, _ time.Time, _ int) ([]types.Attachment, error) {
	return r.duePurge, nil
}

func (r *fakeRepo) MarkPurged(_ context.Context, _, id string) error {
	r.purgedIDs = append(r.purgedIDs, id)
	return nil
}

func (r *fakeRepo) UserNames(_ context.Context, _ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := r.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type fakeStorage struct {
	blobs     map[string][]byte
	deleted   []string
	uploadErr error
	dlErr     error
	delErr    error
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{blobs: map[string][]byte{}}
}

func (s *fakeStorage) Upload(_ context.Context, key string, r io.Reader, _ string) error {
	if s.uploadErr != nil {
		return s.uploadErr
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.blobs[key] = b
	return nil
}

func (s *fakeStorage) Download(_ context.Context, key string) (io.ReadCloser, error) {
	if s.dlErr != nil {
		return nil, s.dlErr
	}
	b, ok := s.blobs[key]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (s *fakeStorage) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	if s.delErr != nil {
		return s.delErr
	}
	if _, ok := s.blobs[key]; !ok {
		return fs.ErrNotExist
	}
	delete(s.blobs, key)
	return nil
}

func (s *fakeStorage) List(context.Context, string) ([]storage.Object, error) {
	return nil, nil
}

type fakeRecords struct {
	row      map[string]any
	openErr  error
	showsAll bool
	inScope  bool
}

func (r *fakeRecords) Open(context.Context, string, string) (map[string]any, error) {
	if r.openErr != nil {
		return nil, r.openErr
	}
	return r.row, nil
}
func (r *fakeRecords) ShowsAll(context.Context, string, map[string]any) bool { return r.showsAll }
func (r *fakeRecords) InScopeFor(context.Context, string, map[string]any, string) bool {
	return r.inScope
}

type fakeRows struct {
	calls  int
	lastID string
	err    error
}

func (r *fakeRows) Update(_ context.Context, _, id string, _ map[string]any) (map[string]any, error) {
	r.calls++
	r.lastID = id
	return nil, r.err
}

type fakeAuthz struct {
	authztest.DenyAll
	allow map[string]bool
}

func (a fakeAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if a.allow[resource+":"+action] || a.allow["*:*"] {
		return nil
	}
	return apperr.Forbidden("denied")
}

type fakeTxManager struct{}

func (fakeTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}
func (fakeTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

type fakePgxTx struct {
	pgx.Tx
	execCalls int
}

func (t *fakePgxTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	t.execCalls++
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

type recordingAudit struct {
	audit.NullWriter
	entries []audit.Entry
}

func (a *recordingAudit) WriteEntry(_ context.Context, e audit.Entry) {
	a.entries = append(a.entries, e)
}

func scopedCtx(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
		Role:      role,
	})
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestCleanFileName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{`../../etc/passwd`, "passwd"},
		{`C:\fakepath\receipt.pdf`, "receipt.pdf"},
		{"invoice\u202Efdp.exe", "invoicefdp.exe"},
		{"bad\x00\nname.txt", "badname.txt"},
		{"   ...  ", "file"},
		{"", "file"},
		{strings.Repeat("a", 200) + ".pdf", strings.Repeat("a", maxFileNameRunes-4) + ".pdf"},
	}
	for _, tc := range cases {
		if got := cleanFileName(tc.in); got != tc.want {
			t.Errorf("cleanFileName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListAccessAndUploaderNames(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.names["user-9"] = "Nadia"
	repo.items["f1"] = &types.Attachment{
		ID: "f1", TenantID: "tenant-1", CompanyID: "company-1",
		EntityType: "customer", EntityID: "c1", Kind: types.KindFile,
		FileName: "contract.pdf", UploadedByID: "user-9",
	}
	svc := New(nil, fakeTxManager{}, repo, newFakeStorage(),
		&fakeRecords{row: map[string]any{"status": "active"}, showsAll: true, inScope: true},
		&fakeRows{}, fakeAuthz{allow: map[string]bool{"*:*": true}}, &recordingAudit{}, 1024)

	res, err := svc.List(scopedCtx("admin"), types.ListRequest{EntityType: "Customer", EntityID: "c1"})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].UploadedBy != "Nadia" || !res.CanAdd || !res.CanRemove {
		t.Fatalf("unexpected List result: %+v", res)
	}

	// Employee records refuse attachments here.
	empRes, err := svc.List(scopedCtx("admin"), types.ListRequest{EntityType: "Employee", EntityID: "e1"})
	if err != nil || empRes.Refused != atEmployee || len(empRes.Items) != 0 {
		t.Fatalf("expected employee refusal, got %+v, err=%v", empRes, err)
	}

	// Purchase bills refuse callers who cannot see product cost.
	svcNoCost := New(nil, fakeTxManager{}, repo, newFakeStorage(),
		&fakeRecords{row: map[string]any{"invoice_type": "purchase", "status": "draft"}, showsAll: true, inScope: true},
		&fakeRows{}, authztest.DenyAll{}, &recordingAudit{}, 1024)
	billRes, err := svcNoCost.List(scopedCtx("staff"), types.ListRequest{EntityType: "Invoice", EntityID: "inv-1"})
	if err != nil || billRes.Refused != hiddenByRole {
		t.Fatalf("expected hiddenByRole for purchase bill without cost view, got %+v, err=%v", billRes, err)
	}
}

func TestAddValidationIdempotencyAndRollbackDiscard(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	store := newFakeStorage()
	rows := &fakeRows{}
	svc := New(nil, fakeTxManager{}, repo, store,
		&fakeRecords{row: map[string]any{"status": "draft", "version": 2}, showsAll: true, inScope: true},
		rows, fakeAuthz{allow: map[string]bool{"*:*": true}}, &recordingAudit{}, 10)

	ctx := db.ContextWithTx(scopedCtx("admin"), &fakePgxTx{})
	payload := "hello"

	// Validation errors.
	if _, err := svc.Add(ctx, types.AddRequest{EntityType: "Customer", EntityID: "c1", Kind: "bogus", SizeBytes: 5, Body: strings.NewReader(payload)}); err == nil {
		t.Fatal("expected invalid kind error")
	}
	if _, err := svc.Add(ctx, types.AddRequest{EntityType: "Customer", EntityID: "c1", SizeBytes: 0, Body: strings.NewReader("")}); err == nil {
		t.Fatal("expected empty file error")
	}
	if _, err := svc.Add(ctx, types.AddRequest{EntityType: "Customer", EntityID: "c1", SizeBytes: 11, Body: strings.NewReader("12345678901")}); err == nil {
		t.Fatal("expected payload too large error")
	}
	if _, err := svc.Add(ctx, types.AddRequest{EntityType: "Customer", EntityID: "c1", SizeBytes: 5, UploadKey: strings.Repeat("k", 101), Body: strings.NewReader(payload)}); err == nil {
		t.Fatal("expected upload key too long error")
	}

	// Happy path.
	added, err := svc.Add(ctx, types.AddRequest{
		EntityType: "Customer", EntityID: "c1", FileName: `../note.txt`,
		ContentType: "text/plain", SizeBytes: int64(len(payload)), SHA256: sha256Hex(payload),
		UploadKey: "up-1", Body: strings.NewReader(payload),
	})
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	if added.FileName != "note.txt" {
		t.Fatalf("expected sanitized filename note.txt, got %q", added.FileName)
	}

	// Idempotent retry returns same attachment without uploading again.
	again, err := svc.Add(ctx, types.AddRequest{
		EntityType: "Customer", EntityID: "c1", FileName: "note.txt",
		ContentType: "text/plain", SizeBytes: int64(len(payload)), SHA256: sha256Hex(payload),
		UploadKey: "up-1", Body: strings.NewReader(payload),
	})
	if err != nil || again.ID != added.ID {
		t.Fatalf("expected idempotent replay %s, got %+v err=%v", added.ID, again, err)
	}

	// Reusing upload key for different content conflicts.
	if _, err := svc.Add(ctx, types.AddRequest{
		EntityType: "Customer", EntityID: "c1", SizeBytes: 3, SHA256: sha256Hex("bye"),
		UploadKey: "up-1", Body: strings.NewReader("bye"),
	}); err == nil {
		t.Fatal("expected conflict for reused upload key")
	}

	// Insert failure discards orphaned object from storage.
	repo.insertErr = errors.New("boom")
	if _, err := svc.Add(ctx, types.AddRequest{
		EntityType: "Customer", EntityID: "c1", SizeBytes: 5, SHA256: sha256Hex(payload),
		UploadKey: "up-2", Body: strings.NewReader(payload),
	}); err == nil {
		t.Fatal("expected insert error")
	}
	if len(store.deleted) != 1 {
		t.Fatalf("expected orphaned blob discard, got deleted=%v", store.deleted)
	}
}

func TestOpenRemovePurgeAndIssuedDocuments(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	store := newFakeStorage()
	aud := &recordingAudit{}
	rows := &fakeRows{}
	svc := New(nil, fakeTxManager{}, repo, store,
		&fakeRecords{row: map[string]any{"status": "verified", "version": 4}, showsAll: true, inScope: true},
		rows, fakeAuthz{allow: map[string]bool{"*:*": true}}, aud, 1024)
	ctx := db.ContextWithTx(scopedCtx("admin"), &fakePgxTx{})

	// KeepIssuedDocument stores once and verifies checksum on read.
	kept, err := svc.KeepIssuedDocument(ctx, plugincaps.IssuedDocument{
		TenantID: "tenant-1", CompanyID: "company-1", EntityType: "Invoice", EntityID: "inv-1",
		FileName: "INV-1.pdf", ContentType: "application/pdf", Content: []byte("pdf-bytes"),
	})
	if err != nil {
		t.Fatalf("KeepIssuedDocument failed: %v", err)
	}
	gotMeta, gotBytes, err := svc.IssuedDocument(ctx, "tenant-1", "company-1", "Invoice", "inv-1")
	if err != nil || gotMeta.ID != kept.ID || string(gotBytes) != "pdf-bytes" {
		t.Fatalf("IssuedDocument mismatch: %+v %q %v", gotMeta, gotBytes, err)
	}

	// Issued documents cannot be removed.
	if _, err := svc.Remove(ctx, types.RemoveRequest{ID: kept.ID, Reason: "mistake"}); err == nil {
		t.Fatal("expected conflict removing issued document")
	}

	// Checksum tampering is caught.
	store.blobs[repo.items[kept.ID].StorageKey] = []byte("tampered!")
	if _, _, err := svc.IssuedDocument(ctx, "tenant-1", "company-1", "Invoice", "inv-1"); err == nil {
		t.Fatal("expected checksum mismatch error")
	}

	// Open writes an audit entry.
	f, body, err := svc.Open(ctx, kept.ID)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	_ = body.Close()
	if f.ID != kept.ID || len(aud.entries) != 1 || aud.entries[0].Action != "file_opened" {
		t.Fatalf("expected file_opened audit entry, got %+v", aud.entries)
	}

	// Purge removes expired bytes and ignores already-missing blobs.
	expired := types.Attachment{ID: "old-1", TenantID: "tenant-1", CompanyID: "company-1", StorageKey: "missing/key"}
	repo.duePurge = []types.Attachment{expired}
	if err := svc.Purge(context.Background(), time.Now()); err != nil {
		t.Fatalf("Purge failed: %v", err)
	}
	if len(repo.purgedIDs) != 1 || repo.purgedIDs[0] != "old-1" {
		t.Fatalf("expected old-1 marked purged, got %v", repo.purgedIDs)
	}
}

// A file somebody adds to a record or takes from it is told to the company's
// workflows with the record it belongs to, and without where its bytes are.
func TestFilesAreAnnounced(t *testing.T) {
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	repo := newFakeRepo()
	svc := New(nil, fakeTxManager{}, repo, newFakeStorage(),
		&fakeRecords{row: map[string]any{"status": "draft", "version": 2}, showsAll: true, inScope: true},
		&fakeRows{}, fakeAuthz{allow: map[string]bool{"*:*": true}}, &recordingAudit{}, 10)
	ctx := db.ContextWithTx(scopedCtx("admin"), &fakePgxTx{})
	added, err := svc.Add(ctx, types.AddRequest{
		EntityType: "customer", EntityID: "c1", FileName: "note.txt", ContentType: "text/plain",
		SizeBytes: 5, SHA256: sha256Hex("hello"), UploadKey: "up-1", Body: strings.NewReader("hello"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Remove(ctx, types.RemoveRequest{ID: added.ID, Reason: "wrong customer"}); err != nil {
		t.Fatal(err)
	}

	told := recorder.Events()
	if len(told) != 2 {
		t.Fatalf("announced %+v, want the file coming and going", told)
	}
	for i, want := range []string{events.RecordCreated, events.RecordDeleted} {
		p := told[i].Payload
		if change, _ := events.RecordChangeOf(told[i]); change != want || told[i].EntityID != added.ID || told[i].TenantID != "tenant-1" || told[i].CompanyID != "company-1" ||
			p["entity_type"] != "Attachment" || p["record_type"] != "customer" || p["record_id"] != "c1" || p["file_name"] != "note.txt" {
			t.Errorf("event %d = %+v, want %s", i, told[i], want)
		}
		for _, own := range []string{"storage_key", "sha256", "upload_key"} {
			if _, ok := p[own]; ok {
				t.Errorf("event %d carries %s", i, own)
			}
		}
	}
	if p := told[1].Payload; p["removal_reason"] != "wrong customer" || p["removed_by_id"] != "user-1" {
		t.Errorf("the removal = %+v", p)
	}
}

type refusingStorage struct {
	*fakeStorage
	refused string
}

func (s refusingStorage) Delete(ctx context.Context, key string) error {
	if key == s.refused {
		return errors.New("access denied")
	}
	return s.fakeStorage.Delete(ctx, key)
}

// A file the storage will not delete is reported and does not keep the files
// after it, of every other workspace too, from being purged.
func TestPurgeGoesOnPastAFileItCannotDelete(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.duePurge = []types.Attachment{
		{ID: "stuck", TenantID: "tenant-1", CompanyID: "company-1", StorageKey: "stuck/key"},
		{ID: "next", TenantID: "tenant-2", CompanyID: "company-2", StorageKey: "next/key"},
	}
	svc := New(nil, fakeTxManager{}, repo, refusingStorage{newFakeStorage(), "stuck/key"},
		&fakeRecords{}, &fakeRows{}, fakeAuthz{}, &recordingAudit{}, 1024)
	if err := svc.Purge(context.Background(), time.Now()); err == nil {
		t.Fatal("the file left behind was not reported")
	}
	if len(repo.purgedIDs) != 1 || repo.purgedIDs[0] != "next" {
		t.Fatalf("purged %v, want the next file", repo.purgedIDs)
	}
}
