package seed

import "testing"

func TestValidateUsersJSON_OK(t *testing.T) {
	err := ValidateUsersJSON([]map[string]any{{
		"id": "u1", "email": "a@b.com", "tenant_id": "t1",
		"password": "not-placeholder",
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateUserRolesJSON_SpecialtyRoles(t *testing.T) {
	for _, role := range []string{
		"accountant", "sales_rep", "inventory_staff", "inventory_clerk",
		"read_only", "inventory_manager",
	} {
		t.Run(role, func(t *testing.T) {
			err := validateUserRolesJSON([]map[string]any{{
				"id": "ur1", "auth_user_id": "u1", "role_type": role,
			}})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestValidateUsersJSON_Errors(t *testing.T) {
	if err := ValidateUsersJSON([]map[string]any{{}}); err == nil {
		t.Fatal()
	}
	if err := ValidateUsersJSON([]map[string]any{{
		"id": "u1", "email": "bad", "tenant_id": "t1",
	}}); err == nil {
		t.Fatal()
	}
}

func TestValidateDeployGradePasswords(t *testing.T) {
	// The development seed tree: every row leaves password empty and relies on env.
	devRows := []map[string]any{
		{"id": "u1", "email": "a@b.com", "password": "", "seed_role": ""},
		{"id": "u2", "email": "demo@b.com", "password": "", "seed_role": "tenant_demo"},
	}

	t.Run("development needs no env password", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		if err := validateDeployGradePasswords(devRows, "", ""); err != nil {
			t.Fatalf("development: %v", err)
		}
	})

	t.Run("production rejects missing env password", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		if err := validateDeployGradePasswords(devRows, "", ""); err == nil {
			t.Fatal("expected error when SEED_DEV_USER_PASSWORD is unset")
		}
	})

	t.Run("production accepts strong SEED_DEV_USER_PASSWORD", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		if err := validateDeployGradePasswords(devRows, "", "Str0ng!Seed#2026"); err != nil {
			t.Fatalf("production with override: %v", err)
		}
	})

	t.Run("production rejects weak SEED_DEV_USER_PASSWORD", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		if err := validateDeployGradePasswords(devRows, "", "short"); err == nil {
			t.Fatal("expected weak override to be rejected")
		}
	})
}
