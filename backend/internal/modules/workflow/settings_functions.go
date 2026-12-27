package workflow

import (
	"context"

	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// Settings > Workflow reads the company's business-rule switches and the
// engine's limits from here, and saves the switches. The other workflow
// settings are system_settings rows (platform/workflowsettings), saved with
// the module settings.

// WorkflowRuleSwitches are the logic gates a company's owner may switch:
// pricing rules (pricing.resolve), promotion rules (promotions.apply), and
// loyalty rules (loyalty.calculate).
type WorkflowRuleSwitches struct {
	PricingRules   *bool `json:"pricing_rules,omitempty"`
	PromotionRules *bool `json:"promotion_rules,omitempty"`
	LoyaltyRules   *bool `json:"loyalty_rules,omitempty"`
}

// WorkflowEngineLimits are the platform's safety limits on every run. They
// are the same for every company and are shown, not edited.
type WorkflowEngineLimits struct {
	RunTimeoutSeconds   int `json:"run_timeout_seconds"`
	StepTimeoutSeconds  int `json:"step_timeout_seconds"`
	MaxStepsPerRun      int `json:"max_steps_per_run"`
	MaxItemsPerStep     int `json:"max_items_per_step"`
	MaxEventChainDepth  int `json:"max_event_chain_depth"`
	MaxDelayDays        int `json:"max_delay_days"`
	MaxInlineDelaySecs  int `json:"max_inline_delay_seconds"`
	MaxStepTimeoutSecs  int `json:"max_step_timeout_seconds"`
	EscalationCheckMins int `json:"escalation_check_minutes"`
}

// WorkflowSettingsInfo answers getWorkflowSettingsInfo.
type WorkflowSettingsInfo struct {
	PricingRules   bool                 `json:"pricing_rules"`
	PromotionRules bool                 `json:"promotion_rules"`
	LoyaltyRules   bool                 `json:"loyalty_rules"`
	Limits         WorkflowEngineLimits `json:"limits"`
}

const (
	pricingRulesFlag   = "logic_engine_pricing"
	promotionRulesFlag = "advanced_promotions"
	loyaltyRulesFlag   = "pos_loyalty_program"
	// approvalEscalationScanMinutes is how often overdue approval stages are
	// checked (platform/app jobs: the hourly ERP monitors).
	approvalEscalationScanMinutes = 60
)

type companyFlagWriter interface {
	SetCompanyFlags(ctx context.Context, flags map[string]bool) error
}

func engineLimits() WorkflowEngineLimits {
	policy := wftypes.DefaultRunPolicy()
	return WorkflowEngineLimits{
		RunTimeoutSeconds:   int(policy.RunTimeout.Seconds()),
		StepTimeoutSeconds:  int(policy.NodeTimeout.Seconds()),
		MaxStepsPerRun:      wfexec.MaxNodesPerRun(),
		MaxItemsPerStep:     wfexec.MaxItemsPerNode(),
		MaxEventChainDepth:  workflowtriggers.MaxEventChainDepth(),
		MaxDelayDays:        int(policy.MaxDelay.Hours() / 24),
		MaxInlineDelaySecs:  int(policy.MaxInlineDelay.Seconds()),
		MaxStepTimeoutSecs:  int(policy.MaxNodeTimeout.Seconds()),
		EscalationCheckMins: approvalEscalationScanMinutes,
	}
}

func workflowSettingsInfo(ctx context.Context) *WorkflowSettingsInfo {
	return &WorkflowSettingsInfo{
		PricingRules:   features.LogicKeyEnabled(ctx, "pricing.resolve"),
		PromotionRules: features.LogicKeyEnabled(ctx, "promotions.apply"),
		LoyaltyRules:   features.LogicKeyEnabled(ctx, "loyalty.calculate"),
		Limits:         engineLimits(),
	}
}

// registerSettingsFunctions registers getWorkflowSettingsInfo (who uses
// workflows reads it) and setWorkflowRuleSwitches (workflows:configure).
func registerSettingsFunctions(registry *functions.Registry, flags companyFlagWriter) {
	functions.RegisterTyped(registry, "getWorkflowSettingsInfo", func(ctx context.Context, _ struct{}) (*WorkflowSettingsInfo, error) {
		return workflowSettingsInfo(ctx), nil
	}, functions.WithPermission("workflow", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setWorkflowRuleSwitches", func(ctx context.Context, req WorkflowRuleSwitches) (*WorkflowSettingsInfo, error) {
		patch := map[string]bool{}
		if req.PricingRules != nil {
			patch[pricingRulesFlag] = *req.PricingRules
		}
		if req.PromotionRules != nil {
			patch[promotionRulesFlag] = *req.PromotionRules
		}
		if req.LoyaltyRules != nil {
			patch[loyaltyRulesFlag] = *req.LoyaltyRules
		}
		if err := flags.SetCompanyFlags(ctx, patch); err != nil {
			return nil, err
		}
		rulecache.Forget(ctx)
		return workflowSettingsInfo(ctx), nil
	}, functions.WithPermission("workflow", plugincaps.ActionConfigure))
}

// switchOnOwnRule makes the rule a company publishes count at once: one whose
// switch is off by default goes on with it, unless somebody switched it off.
func (s *Service) switchOnOwnRule(ctx context.Context, logicKey string) error {
	if s.flagSvc == nil {
		return nil
	}
	return s.flagSvc.SwitchOnOwnRule(ctx, logicKey)
}
