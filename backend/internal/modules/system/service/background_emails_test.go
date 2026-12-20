package service

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// heldSender sends once release is closed.
type heldSender struct {
	release chan struct{}
	sent    atomic.Int32
}

func (s *heldSender) Available() bool { return true }

func (s *heldSender) Send(context.Context, string, string, string) error {
	<-s.release
	s.sent.Add(1)
	return nil
}

type recipientPool struct{ activeCompanyPool }

type recipientRow struct{}

func (recipientRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = "someone@example.test"
	return nil
}

func (recipientPool) QueryRow(context.Context, string, ...any) pgx.Row { return recipientRow{} }

func TestDrainWaitsForBackgroundEmails(t *testing.T) {
	pool := recipientPool{activeCompanyPool{t: t}}
	cfg := platformcfg.Config{AppBaseURL: "https://app.example.test", AppBaseDomain: "example.test"}
	for name, start := range map[string]func(*platformemail.Service){
		"notification": func(mail *platformemail.Service) {
			emailNotification(context.Background(), pluginkit.ServiceDeps{DB: pool, EmailSvc: mail, Config: cfg},
				map[string]any{"auth_user_id": "u1", "type": payslipNotificationType, "title": "Payslip"})
		},
		"workspace welcome": func(mail *platformemail.Service) {
			svc := &DefaultService{dbPool: pool, emailSvc: mail, cfg: cfg}
			svc.sendWorkspaceWelcome(context.Background(), "u1", repository.NewWorkspace{TenantID: "t1", Name: "Shop", Host: "shop.example.test"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			sender := &heldSender{release: make(chan struct{})}
			start(platformemail.NewService(sender))
			ended, cancel := context.WithCancel(context.Background())
			cancel()
			if err := DrainBackgroundEmails(ended); err == nil {
				t.Fatal("drain did not wait for the email being sent")
			}
			close(sender.release)
			if err := DrainBackgroundEmails(context.Background()); err != nil || sender.sent.Load() != 1 {
				t.Fatalf("drain = %v with %d emails sent, want the email sent", err, sender.sent.Load())
			}
		})
	}
}
