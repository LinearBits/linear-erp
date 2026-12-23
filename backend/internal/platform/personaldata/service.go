package personaldata

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/signedlink"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service answers the privacy requests of a company.
type Service struct {
	db        dbpkg.Pool
	tx        dbpkg.TxManager
	companies companyday.CompanyReader
	storage   func() (storage.Storage, error)
	links     signedlink.Signer
	now       func() time.Time
}

// New returns the service on the server's database and file storage.
func New(cfg config.Config, db dbpkg.Pool, tx dbpkg.TxManager, companies companyday.CompanyReader) *Service {
	return &Service{
		db:        db,
		tx:        tx,
		companies: companies,
		storage:   func() (storage.Storage, error) { return storage.ForConfig(cfg) },
		links:     signedlink.New(cfg, "privacy-copies"),
		now:       time.Now,
	}
}

func (s *Service) querier(ctx context.Context) dbpkg.DBTX { return dbpkg.Querier(ctx, s.db) }

// Settings are a company's rules for erasing people.
type Settings struct {
	// CustomerName and EmployeeName stand where the person's name was.
	CustomerName string `json:"customer_name"`
	EmployeeName string `json:"employee_name"`
	// KeepNamesYears is how long an invoice, a payment or a payslip keeps the
	// name it was issued with. 0 replaces it at once.
	KeepNamesYears int `json:"keep_names_years"`
	// AnswerDays is how many days a request may take.
	AnswerDays int `json:"answer_days"`
}

func defaultSettings() Settings {
	return Settings{CustomerName: "Removed customer", EmployeeName: "Former employee", KeepNamesYears: 7, AnswerDays: 30}
}

func (s Settings) replacement(kind pluginkit.PersonKind) string {
	if kind == pluginkit.PersonEmployee {
		return s.EmployeeName
	}
	return s.CustomerName
}

// Settings returns the company's rules, or the usual ones before it set any.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	scope := tenant.FromContext(ctx)
	out := defaultSettings()
	err := s.querier(ctx).QueryRow(ctx, `
		SELECT customer_name, employee_name, keep_names_years, answer_days
		  FROM privacy_settings WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID).
		Scan(&out.CustomerName, &out.EmployeeName, &out.KeepNamesYears, &out.AnswerDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	return out, err
}

const maxReplacementName = 80

// SaveSettings stores the company's rules. They count for the next erasure; one
// that was carried out keeps the rules it was approved under.
func (s *Service) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	in.CustomerName, in.EmployeeName = strings.TrimSpace(in.CustomerName), strings.TrimSpace(in.EmployeeName)
	switch {
	case in.CustomerName == "" || in.EmployeeName == "":
		return Settings{}, apperr.Validation("enter what stands where the name was")
	case len([]rune(in.CustomerName)) > maxReplacementName || len([]rune(in.EmployeeName)) > maxReplacementName:
		return Settings{}, apperr.Validation("the replacement name can have at most 80 characters")
	case in.KeepNamesYears < 0 || in.KeepNamesYears > 30:
		return Settings{}, apperr.Validation("names can be kept for 0 to 30 years")
	case in.AnswerDays < 1 || in.AnswerDays > 365:
		return Settings{}, apperr.Validation("the time to answer is 1 to 365 days")
	}
	scope := tenant.FromContext(ctx)
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		before, err := s.Settings(ctx)
		if err != nil || before == in {
			return err
		}
		if _, err := s.querier(ctx).Exec(ctx, `
			INSERT INTO privacy_settings (tenant_id, company_id, customer_name, employee_name, keep_names_years, answer_days, updated_by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (tenant_id, company_id) DO UPDATE
			   SET customer_name = EXCLUDED.customer_name, employee_name = EXCLUDED.employee_name,
			       keep_names_years = EXCLUDED.keep_names_years, answer_days = EXCLUDED.answer_days,
			       updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
			scope.TenantID, scope.CompanyID, in.CustomerName, in.EmployeeName, in.KeepNamesYears, in.AnswerDays, scope.UserID); err != nil {
			return err
		}
		return s.audit(ctx, "PrivacySettings", scope.CompanyID, "update", map[string]any{"before": before, "after": in})
	})
	return in, err
}

func (s *Service) audit(ctx context.Context, entity, id, action string, details map[string]any) error {
	scope := tenant.FromContext(ctx)
	return audit.Insert(ctx, s.querier(ctx), audit.Entry{
		EntityType: entity, EntityID: id, Action: action, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		UserID: scope.UserID, ImpersonatorID: scope.ImpersonatorID, ImpersonatorRole: scope.ImpersonatorRole,
		Severity: audit.SeverityHigh, Metadata: details,
	})
}

func companyToday(ctx context.Context, companies companyday.CompanyReader, now time.Time) time.Time {
	return companyday.Today(ctx, companies, tenant.FromContext(ctx).CompanyID, now)
}
