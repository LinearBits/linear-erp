package erp

import (
	"strings"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// mcpBlockedEntities excludes security, identity, credential, session, and
// platform-control entities from MCP even for tenant owners or admins.
var mcpBlockedEntities = map[string]bool{
	"user":                 true,
	"userrole":             true,
	"usersession":          true,
	"session":              true,
	"role":                 true,
	"permission":           true,
	"rolepermission":       true,
	"apikey":               true,
	"apitoken":             true,
	"oauthclient":          true,
	"oauthcode":            true,
	"oauthstate":           true,
	"oauthtoken":           true,
	"refreshtoken":         true,
	"oidcprovider":         true,
	"totp":                 true,
	"mfa":                  true,
	"mfadevice":            true,
	"passwordreset":        true,
	"invitation":           true,
	"loginattempt":         true,
	"securityevent":        true,
	"webhooksecret":        true,
	"workflowsecret":       true,
	"integration":          true,
	"integrationsecret":    true,
	"secret":               true,
	"systemsetting":        true,
	"tenantsetting":        true,
	"companysettings":      true,
	"webhookdelivery":      true,
	"webhooklog":           true,
	"webhookdeliveryqueue": true,
	"idempotencyrecord":    true,
	"emailaccount":         true,
	"posdevice":            true,
	"posterminal":          true,
	"tenant":               true,
	"importhistory":        true,
	"entityrevision":       true,
	"entityrevisions":      true,
	"outbox":               true,
	"outboxevent":          true,
	"webhook":              true,
	"webhookendpoint":      true,
}

var mcpReadOnlyEntities = map[string]bool{
	"auditlog":   true,
	"auditentry": true,
}

var mcpBlockedEntitySubstrings = []string{
	"secret",
	"apikey",
	"credential",
	"password",
	"oauth",
	"session",
	"token",
}

func isMCPEntityBlocked(name string) bool {
	norm := entitypolicy.NormalizeEntity(name)
	if norm == "" || mcpBlockedEntities[norm] {
		return true
	}
	for _, sub := range mcpBlockedEntitySubstrings {
		if strings.Contains(norm, sub) {
			return true
		}
	}
	return entitypolicy.IsPlatformOnly(name)
}

func isMCPEntityReadOnly(def entityregistry.EntityDefinition) bool {
	return def.ReadOnly || mcpReadOnlyEntities[entitypolicy.NormalizeEntity(def.CanonicalName)]
}

var mcpSecretTokenCounters = map[string]bool{
	"tokens": true, "tokencount": true, "tokensused": true, "maxtokens": true,
	"inputtokens": true, "outputtokens": true, "totaltokens": true,
}

func isMCPSecretKey(key string) bool {
	raw := strings.ToLower(strings.TrimSpace(key))
	if raw == "" {
		return false
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(raw, "_", ""), "-", "")
	if mcpSecretTokenCounters[norm] {
		return false
	}
	if entitypolicy.IsSecretField(raw) {
		return true
	}
	for _, suffix := range []string{
		"secret", "password", "passwordhash", "hash", "pin", "pinhash", "pinfingerprint",
		"apikey", "accesstoken", "refreshtoken", "sessiontoken", "bottoken", "authtoken",
		"idtoken", "managetoken", "invitationtoken", "resettoken", "privatekey", "clientsecret",
		"webhooksecret", "signingsecret", "totp", "otp", "cvc", "cvv", "ssn",
	} {
		if norm == suffix || strings.HasSuffix(norm, suffix) {
			return true
		}
	}
	return strings.Contains(norm, "secret") || strings.Contains(norm, "password") || strings.Contains(norm, "privatekey")
}

func sanitizeMCPValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return stripMCPSecrets(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = sanitizeMCPValue(item)
		}
		return out
	default:
		return v
	}
}

func stripMCPSecrets(row map[string]any) map[string]any {
	if row == nil {
		return nil
	}
	clean := entitypolicy.WithoutSecretFields(row)
	for k, v := range clean {
		if isMCPSecretKey(k) {
			delete(clean, k)
			continue
		}
		clean[k] = sanitizeMCPValue(v)
	}
	return clean
}

func stripMCPSecretsList(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		out = append(out, stripMCPSecrets(row))
	}
	return out
}

func toMCPClientError(err error) error {
	if err == nil {
		return nil
	}
	if apperr.IsClientStatus(err) {
		return &erpcontract.ClientError{
			Status:  apperr.HTTPStatus(err),
			Message: err.Error(),
		}
	}
	return err
}

func hasInternalKeys(m map[string]any) bool {
	for k := range m {
		if strings.HasPrefix(strings.TrimSpace(k), "__") {
			return true
		}
	}
	return false
}

var mcpGlobalRestrictedColumns = map[string]bool{
	"tenant_id": true, "company_id": true, "created_at": true, "updated_at": true,
	"created_by": true, "created_by_id": true, "updated_by": true, "updated_by_id": true,
	"deleted_at": true, "archived": true, "archived_at": true, "archived_by_id": true, "archive_reason": true,
	"voided_at": true, "voided_by_id": true, "void_reason": true,
	"version": true, "is_service": true, "is_verified": true,
	"last_login_at": true, "current_session": true,
}

func isMCPColumnSecret(name string) bool {
	return isMCPSecretKey(name)
}

// DescribeWorkspaceEntity inspects an entity's table schema, allowed filters,
// lifecycle constraints, and RBAC read/write fields.
