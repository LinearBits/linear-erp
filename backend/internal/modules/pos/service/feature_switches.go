package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The till features an owner switches in Settings → POS. Each is a company
// feature flag the till already reads to load the feature (posFeatureFlags.ts);
// gift cards are also refused as a tender at checkout when off.
const (
	posFlagGiftCards       = "pos_gift_cards"
	posFlagReturns         = "pos_returns"
	posFlagDiscounts       = "pos_discounts"
	posFlagCustomerDisplay = "pos_customer_display"
	posFlagHospitalityMode = "pos_hospitality_mode"
	posFlagSalesperson     = "pos_salesperson"
)

// PosFeatureSwitches are the till features of the company in scope. A nil
// field in a save leaves that switch as it is.
type PosFeatureSwitches struct {
	GiftCards       *bool `json:"gift_cards,omitempty"`
	Returns         *bool `json:"returns,omitempty"`
	Discounts       *bool `json:"discounts,omitempty"`
	CustomerDisplay *bool `json:"customer_display,omitempty"`
	HospitalityMode *bool `json:"hospitality_mode,omitempty"`
	Salesperson     *bool `json:"salesperson,omitempty"`
}

type companyFlagWriter interface {
	SetCompanyFlags(ctx context.Context, flags map[string]bool) error
}

func (f PosFeatureSwitches) patch() map[string]bool {
	out := map[string]bool{}
	for flag, v := range map[string]*bool{
		posFlagGiftCards: f.GiftCards, posFlagReturns: f.Returns,
		posFlagDiscounts: f.Discounts, posFlagCustomerDisplay: f.CustomerDisplay,
		posFlagHospitalityMode: f.HospitalityMode, posFlagSalesperson: f.Salesperson,
	} {
		if v != nil {
			out[flag] = *v
		}
	}
	return out
}

func currentPosFeatureSwitches(ctx context.Context) *PosFeatureSwitches {
	on := func(flag string) *bool { v := features.CompanyFlagEnabled(ctx, flag); return &v }
	return &PosFeatureSwitches{
		GiftCards: on(posFlagGiftCards), Returns: on(posFlagReturns),
		Discounts: on(posFlagDiscounts), CustomerDisplay: on(posFlagCustomerDisplay),
		HospitalityMode: on(posFlagHospitalityMode), Salesperson: on(posFlagSalesperson),
	}
}

// RegisterPosFeatureSwitchFunctions registers getPosFeatureSwitches (pos:view)
// and setPosFeatureSwitches (pos:configure), which writes the company in
// scope's flags only.
func RegisterPosFeatureSwitchFunctions(registry *functions.Registry, flags companyFlagWriter) {
	functions.RegisterTyped(registry, "getPosFeatureSwitches", func(ctx context.Context, _ struct{}) (*PosFeatureSwitches, error) {
		return currentPosFeatureSwitches(ctx), nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setPosFeatureSwitches", func(ctx context.Context, req PosFeatureSwitches) (*PosFeatureSwitches, error) {
		if err := flags.SetCompanyFlags(ctx, req.patch()); err != nil {
			return nil, err
		}
		return currentPosFeatureSwitches(ctx), nil
	}, functions.WithPermission("pos", plugincaps.ActionConfigure))
}
