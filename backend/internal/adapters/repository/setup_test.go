package repository

import (
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func init() {
	for _, name := range canonicalCSVEntityNames {
		key := entityKey(name)
		regName := entitypolicy.NormalizeEntity(key)

		isTenant := name == "Tenant" || name == "Module"
		isCompany := !isTenant && name != "UserRole"

		archivable := false
		if regName == "productvariant" || regName == "product" {
			archivable = true
		}

		tableName := regName + "_table"
		if regName == "company" {
			tableName = "companies"
		} else if regName == "product" {
			tableName = "products"
		} else if regName == "productvariant" {
			tableName = "product_variants"
		} else if regName == "employee" {
			tableName = "employees"
		} else if regName == "account" {
			tableName = "chart_of_accounts"
		} else if regName == "taxrule" {
			tableName = "tax_rules"
		}

		entitypolicy.Register(regName, entitypolicy.Behavior{
			TenantScoped:  !isTenant,
			CompanyScoped: isCompany,
			SoftDeletable: true,
			Archivable:    archivable,
		})

		entityregistry.Register(entityregistry.EntityDefinition{
			Name:      regName,
			TableName: tableName,
		})
	}

	entitypolicy.Register("usersession", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, SoftDeletable: true, DefaultActive: true})
	entityregistry.Register(entityregistry.EntityDefinition{Name: "usersession", TableName: "usersession_table"})
}
