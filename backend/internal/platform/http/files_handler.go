package http

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PublicFilesPath is where uploaded files are served, relative to the API
// origin: PublicFilesPath + key.
const PublicFilesPath = "/api/v1/public/files/"

// uploadType is an allowed upload: the content type it is stored and served
// with, and what the first bytes must sniff as (empty: anything but HTML).
type uploadType struct {
	contentType string
	sniff       []string
}

// uploadTypes is the upload allowlist, by lower-case extension. SVG and HTML
// are never allowed: served from the API origin they could run script.
var uploadTypes = map[string]uploadType{
	".jpg":  {"image/jpeg", []string{"image/jpeg"}},
	".jpeg": {"image/jpeg", []string{"image/jpeg"}},
	".png":  {"image/png", []string{"image/png"}},
	".gif":  {"image/gif", []string{"image/gif"}},
	".webp": {"image/webp", []string{"image/webp"}},
	".pdf":  {"application/pdf", []string{"application/pdf"}},
	".csv":  {"text/csv", []string{"text/plain; charset=utf-8", "text/plain; charset=utf-16be", "text/plain; charset=utf-16le"}},
	".txt":  {"text/plain", []string{"text/plain; charset=utf-8", "text/plain; charset=utf-16be", "text/plain; charset=utf-16le"}},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []string{"application/zip"}},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", []string{"application/zip"}},
	".mp3":  {"audio/mpeg", []string{"audio/mpeg"}},
	".wav":  {"audio/wav", []string{"audio/wave"}},
	".ogg":  {"audio/ogg", []string{"application/ogg"}},
}

// keySegment is a tenant or company id usable as a key segment.
var keySegment = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// publicFileKey is tenant/company/object: two ids and a random object name
// with an allowed extension.
var publicFileKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}/[A-Za-z0-9_-]{1,64}/[0-9a-f-]{36}\.[a-z0-9]{2,5}$`)

// publicFileCacheSec: a stored object never changes (every upload gets a new
// random key), so browsers may keep it for a day.
const publicFileCacheSec = 86400

// FilesHandler stores uploads in a Storage and serves them back. An upload
// is stored under tenant/company/<random uuid>.<ext>. The returned url is what
// records store and every page, receipt and email renders: when a signing key
// is configured it carries a permanent HMAC over the key (?sig=), and the key
// names the tenant and company, so the signature is the whole access check.
// It works from any origin (tenant subdomains reach the API on api.<domain>,
// where the Host names no tenant) and needs no cookie or header, which an
// <img> request cannot send cross-origin anyway.
type FilesHandler struct {
	storage  storage.Storage
	maxBytes int64
	signKey  []byte
	// verifyKeys: signKey first, then earlier keys whose URLs still open.
	verifyKeys [][]byte
}

// NewFilesHandler returns a handler storing into s, refusing uploads over
// maxBytes.
func NewFilesHandler(s storage.Storage, maxBytes int64) *FilesHandler {
	if s == nil || maxBytes <= 0 {
		panic("http: NewFilesHandler needs a storage and a positive size limit")
	}
	return &FilesHandler{storage: s, maxBytes: maxBytes}
}

// WithSigningKey enables HMAC signatures on public file URLs: key signs new
// URLs, and URLs signed with key or any of accepted (earlier keys) still open.
// Dropping a key invalidates every stored URL it signed.
func (h *FilesHandler) WithSigningKey(key []byte, accepted ...[]byte) *FilesHandler {
	if h == nil || len(key) == 0 {
		return h
	}
	h.signKey = append([]byte(nil), key...)
	h.verifyKeys = [][]byte{h.signKey}
	for _, k := range accepted {
		if len(k) > 0 && !bytes.Equal(k, key) {
			h.verifyKeys = append(h.verifyKeys, append([]byte(nil), k...))
		}
	}
	return h
}

// AllowedUpload returns nil when filename and sniffed bytes match the public
// upload allowlist. Legacy .xls/.doc are not on the list because they have no
// positive magic-byte check.
func AllowedUpload(filename string, head []byte) error {
	ext := strings.ToLower(path.Ext(filename))
	kind, ok := uploadTypes[ext]
	if !ok {
		return apperr.Validation("this file type is not allowed")
	}
	if !sniffMatches(kind, head) {
		return apperr.Validation("the file content does not match its extension")
	}
	return nil
}

// HandleUpload handles an authenticated multipart upload (field "file") and
// responds with the stored key and its URL.
func (h *FilesHandler) HandleUpload(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "files", "upload")
	scope := tenant.FromContext(r.Context())
	if scope.UserID == "" {
		RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	if !keySegment.MatchString(scope.TenantID) || !keySegment.MatchString(scope.CompanyID) {
		RespondError(w, r, apperr.Forbidden("a tenant and company are required to upload files"))
		return
	}
	// Uploads belong to the company's staff. A store customer's account is in
	// the tenant too, but has no record of its own that takes a file.
	if strings.EqualFold(strings.TrimSpace(scope.Role), "customer") || strings.TrimSpace(scope.CustomerID) != "" {
		RespondError(w, r, apperr.Forbidden("this account cannot upload files"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.maxBytes)
	part, err := uploadPart(r)
	if err != nil {
		RespondError(w, r, err)
		return
	}
	defer part.Close()

	name := part.FileName()
	ext := strings.ToLower(path.Ext(name))
	kind, ok := uploadTypes[ext]
	if !ok {
		RespondError(w, r, apperr.Validation("this file type is not allowed"))
		return
	}
	body := bufio.NewReaderSize(part, 512)
	head, err := body.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		RespondError(w, r, uploadReadError(err))
		return
	}
	if err := AllowedUpload(name, head); err != nil {
		RespondError(w, r, err)
		return
	}

	// Spool to a temporary file: storage gets a seekable body of known size,
	// and memory use stays flat whatever the upload size.
	tmp, err := os.CreateTemp("", "upload-*")
	if err != nil {
		RespondError(w, r, apperr.Internal("upload failed", err))
		return
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	size, err := io.Copy(tmp, body)
	if err != nil {
		RespondError(w, r, uploadReadError(err))
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		RespondError(w, r, apperr.Internal("upload failed", err))
		return
	}

	key := path.Join(scope.TenantID, scope.CompanyID, uuid.New().String()+ext)
	if err := h.storage.Upload(r.Context(), key, tmp, kind.contentType); err != nil {
		logging.LogInfraFailure(r.Context(), "http.files.upload_failed", "http.FilesHandler.HandleUpload", "storage_upload", err)
		RespondError(w, r, apperr.Internal("upload failed", err))
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{
		"key":      key,
		"url":      h.PublicURL(key),
		"filename": name,
		"size":     size,
	})
}

// uploadPart returns the "file" part of a multipart request, streamed: the
// body is never buffered in memory or spilled to disk.
func uploadPart(r *http.Request) (interface {
	io.ReadCloser
	FileName() string
}, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, apperr.Validation("expected a multipart/form-data upload")
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, apperr.Validation("the upload has no file field")
			}
			return nil, uploadReadError(err)
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
		_ = part.Close()
	}
}

func uploadReadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.PayloadTooLarge("file too large")
	}
	return apperr.Validation("invalid multipart upload")
}

func sniffMatches(kind uploadType, head []byte) bool {
	detected := http.DetectContentType(head)
	if len(kind.sniff) == 0 {
		return !strings.HasPrefix(detected, "text/html") && !strings.HasPrefix(detected, "text/xml")
	}
	for _, want := range kind.sniff {
		if detected == want {
			return true
		}
	}
	return false
}

// HandlePublicFile serves a stored upload by key. When HMAC signing is on,
// the request must carry the key's signature. The content type comes from the allowlist, never from the stored
// bytes, and only images, audio and PDFs render inline.
func (h *FilesHandler) HandlePublicFile(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "*")
	kind, ok := uploadTypes[path.Ext(key)]
	if !ok || !publicFileKey.MatchString(key) {
		RespondError(w, r, apperr.NotFoundMsg("file not found"))
		return
	}
	if !h.allowPublicFile(key, r) {
		RespondError(w, r, apperr.NotFoundMsg("file not found"))
		return
	}
	rc, err := h.storage.Download(r.Context(), key)
	if err != nil {
		logging.InfraEvent(r.Context(), slog.LevelInfo, "http.files.download_failed",
			logging.ErrorAttr(err), slog.String("key", key))
		RespondError(w, r, apperr.NotFoundMsg("file not found"))
		return
	}
	defer rc.Close()

	disposition := "attachment"
	if strings.HasPrefix(kind.contentType, "image/") || strings.HasPrefix(kind.contentType, "audio/") {
		disposition = "inline"
	}
	hdr := w.Header()
	hdr.Set("Content-Type", kind.contentType)
	hdr.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(key)}))
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", fmt.Sprintf("private, max-age=%d", publicFileCacheSec))
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if _, err := io.Copy(w, rc); err != nil {
		logging.InfraEvent(r.Context(), slog.LevelWarn, "http.files.download_copy_failed",
			logging.ErrorAttr(err), slog.String("key", key))
	}
}

// PublicURL is the stored, permanent URL of key, relative to the API origin.
func (h *FilesHandler) PublicURL(key string) string {
	base := PublicFilesPath + key
	if h == nil || len(h.signKey) == 0 {
		return base
	}
	return base + "?sig=" + h.fileMAC(key)
}

func unsignedPublicFilesAllowed() bool {
	if strings.TrimSpace(os.Getenv("RAILWAY_ENVIRONMENT")) != "" {
		return false
	}
	rawAppEnv := strings.TrimSpace(os.Getenv("APP_ENV"))
	for _, key := range []string{"GO_ENV", "ENVIRONMENT"} {
		if rawAppEnv == "" {
			rawAppEnv = strings.TrimSpace(os.Getenv(key))
		}
		val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if val == "production" || val == "prod" || val == "staging" || val == "stage" {
			return false
		}
	}
	if rawAppEnv == "" {
		// Unset local unit tests & local dev keep working when no deploy markers are set.
		return true
	}
	env, err := config.ParseEnv(rawAppEnv)
	if err != nil {
		// Fail closed on unrecognized environment strings instead of opening files publicly.
		return false
	}
	return !env.IsProductionLike()
}

func (h *FilesHandler) allowPublicFile(key string, r *http.Request) bool {
	if h == nil || len(h.signKey) == 0 {
		return unsignedPublicFilesAllowed()
	}
	sig := strings.TrimSpace(r.URL.Query().Get("sig"))
	ok := false
	for _, k := range h.verifyKeys {
		want := fileMAC(k, key)
		if len(sig) == len(want) && subtle.ConstantTimeCompare([]byte(sig), []byte(want)) == 1 {
			ok = true
		}
	}
	return ok
}

func (h *FilesHandler) fileMAC(key string) string { return fileMAC(h.signKey, key) }

// fileMAC is domain-separated so a file signature can never stand in for any
// other HMAC made with the same secret.
func fileMAC(secret []byte, key string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = io.WriteString(mac, "public-file\x00"+key)
	return hex.EncodeToString(mac.Sum(nil))
}
