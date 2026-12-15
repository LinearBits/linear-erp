package seed

import "testing"

func TestValidateModulesSchema(t *testing.T) {
	if err := validateModulesSchema("modules.json", []byte(`[{"id":"m1","code":"sales","name":"Sales"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := validateModulesSchema("modules.json", []byte(`[{"id":"m1"}]`)); err == nil {
		t.Fatal("expected missing code")
	}
	if err := validateModulesSchema("modules.json", []byte(`{`)); err == nil {
		t.Fatal("expected JSON error")
	}
	err := validateModulesSchema("modules.json", []byte(`[{"code":"sales"}]`))
	if err == nil || err.Error() != `modules.json: item at index 0: required field "id" is missing or empty` {
		t.Fatalf("id error = %v", err)
	}
	err = validateModulesSchema("modules.json", []byte(`[{"id":"m1","code":"sales"}]`))
	if err == nil || err.Error() != `modules.json: item "m1" (index 0): required field "name" is missing or empty` {
		t.Fatalf("name error = %v", err)
	}
}

func TestValidateTenantsSchema(t *testing.T) {
	ok := `[{"id":"t1","name":"Tenant"}]`
	if err := validateTenantsSchema("tenants.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	if err := validateTenantsSchema("tenants.json", []byte(`[{"id":"t1"}]`)); err == nil {
		t.Fatal("expected missing name")
	}
}

func TestValidateCompaniesSchema(t *testing.T) {
	ok := `[{"id":"c1","tenant_id":"t1","name":"Co"}]`
	if err := validateCompaniesSchema("companies.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	if err := validateCompaniesSchema("companies.json", []byte(`[{"id":"c1","tenant_id":"t1"}]`)); err == nil {
		t.Fatal("expected missing name")
	}
}

func TestValidateWarehousesSchema(t *testing.T) {
	ok := `[{"id":"w1","name":"Main","code":"MAIN"}]`
	if err := validateWarehousesSchema("warehouses.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	if err := validateWarehousesSchema("warehouses.json", []byte(`[{"id":"w1","name":"Main"}]`)); err == nil {
		t.Fatal("expected missing code")
	}
}

func TestValidateRegistersSchema(t *testing.T) {
	ok := `[{"id":"r1","name":"Reg","code":"R1","tenant_id":"t1","company_id":"c1"}]`
	if err := validateRegistersSchema("registers.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	if err := validateRegistersSchema("registers.json", []byte(`[{"id":"r1","name":"R","code":"R1","tenant_id":"t1"}]`)); err == nil {
		t.Fatal("expected missing company_id")
	}
}

func TestValidateCategoriesAndBrandsSchema(t *testing.T) {
	if err := validateCategoriesSchema("categories.json", []byte(`[{"id":"cat1","name":"Cat","code":"C"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := validateBrandsSchema("brands.json", []byte(`[{"id":"b1","name":"Brand"}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRolesAndTenantModulesSchema(t *testing.T) {
	if err := validateRolesSchema("roles.json", []byte(`[{"id":"role1","name":"Admin"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := validateTenantModulesSchema("tenant_modules.json", []byte(`[{"module_id":"m1"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := validateTenantModulesSchema("tenant_modules.json", []byte(`[{}]`)); err == nil {
		t.Fatal("expected missing module_id")
	}
}

func TestValidateProductsAndVariantsSchema(t *testing.T) {
	if err := validateProductsSchema("products.json", []byte(`[{"id":"p1","name":"Prod"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := validateProductVariantsSchema("variants.json", []byte(`[{"id":"v1","product_id":"p1"}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateSalesSchema(t *testing.T) {
	ok := `[{"id":"s1","tenant_id":"t1","company_id":"c1","register_id":"r1"}]`
	if err := validateSalesSchema("sales.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	if err := validateSalesSchema("sales.json", []byte(`[{"id":"s1","tenant_id":"t1","company_id":"c1"}]`)); err == nil {
		t.Fatal("expected missing register_id")
	}
}

func TestValidateEmployeesSchema(t *testing.T) {
	ok := `[{"id":"e1","full_name":"Alice","tenant_id":"t1","company_id":"c1"}]`
	if err := validateEmployeesSchema("employees.json", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	dup := `[{"id":"e1","full_name":"A","tenant_id":"t1","company_id":"c1","badge_id":"B1"},{"id":"e2","first_name":"B","tenant_id":"t1","company_id":"c1","badge_id":"B1"}]`
	if err := validateEmployeesSchema("employees.json", []byte(dup)); err == nil {
		t.Fatal("expected duplicate badge_id")
	}
	pos := `[{"id":"e3","full_name":"POS","tenant_id":"t1","company_id":"c1","pos_role":"cashier"}]`
	if err := validateEmployeesSchema("employees.json", []byte(pos)); err != nil {
		t.Fatal("warnings only for missing pin should not fail")
	}
}
