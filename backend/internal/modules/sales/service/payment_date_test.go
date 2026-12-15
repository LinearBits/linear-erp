package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInsertPaymentCarriesCompletedDate(t *testing.T) {
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	payment := types.Payment{PaymentType: "sale_payment", PaymentMethod: "cash", Direction: "in", Status: "completed", Amount: 10, Currency: "EGP"}
	payment.ID = "payment-1"
	payment.TenantID = "tenant-1"
	payment.CompanyID = "company-1"
	payment.CreatedAt = created
	payment.UpdatedAt = created
	if err := (&DefaultService{}).insertPayment(context.Background(), port, payment); err != nil {
		t.Fatal(err)
	}
	row, err := port.Get(context.Background(), "Payment", payment.ID)
	if err != nil || !conv.ToTime(row["paid_at"]).Equal(created) {
		t.Fatalf("completed payment date = %v, err = %v", row["paid_at"], err)
	}
}
