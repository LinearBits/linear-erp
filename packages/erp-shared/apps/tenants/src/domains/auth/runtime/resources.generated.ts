/** Permission resources, maintained by hand to match backend/internal/platform/authcore/rbac_catalog.generated.go. */

import { GENERATED_CANONICAL_ACTIONS, normalizeGeneratedAction } from '../../../../../../shared/rbac/actionAliases.generated';

export { normalizeGeneratedAction };

export const GENERATED_ACTIONS = Object.fromEntries(
  GENERATED_CANONICAL_ACTIONS.map((a) => [a, a])
) as Record<string, string>;

export const GENERATED_RESOURCES = {
  "accesscontrol": {
    "key": "accesscontrol",
    "label": "accesscontrol"
  },
  "account": {
    "key": "account",
    "label": "account"
  },
  "accountspayable": {
    "key": "accountspayable",
    "label": "accountspayable"
  },
  "accountsreceivable": {
    "key": "accountsreceivable",
    "label": "accountsreceivable"
  },
  "appointments": {
    "key": "appointments",
    "label": "appointments"
  },
  "approvalworkflow": {
    "key": "approvalworkflow",
    "label": "approvalworkflow"
  },
  "assetcategories": {
    "key": "assetcategories",
    "label": "assetcategories"
  },
  "auditlog": {
    "key": "auditlog",
    "label": "auditlog"
  },
  "b2bcontracts": {
    "key": "b2bcontracts",
    "label": "b2bcontracts"
  },
  "b2btiers": {
    "key": "b2btiers",
    "label": "b2btiers"
  },
  "batch": {
    "key": "batch",
    "label": "batch"
  },
  "benefitenrollments": {
    "key": "benefitenrollments",
    "label": "benefitenrollments"
  },
  "benefitplans": {
    "key": "benefitplans",
    "label": "benefitplans"
  },
  "bookingservices": {
    "key": "bookingservices",
    "label": "bookingservices"
  },
  "brand": {
    "key": "brand",
    "label": "brand"
  },
  "budget": {
    "key": "budget",
    "label": "budget"
  },
  "cashiersession": {
    "key": "cashiersession",
    "label": "cashiersession"
  },
  "cashmovement": {
    "key": "cashmovement",
    "label": "cashmovement"
  },
  "category": {
    "key": "category",
    "label": "category"
  },
  "comment": {
    "key": "comment",
    "label": "comment"
  },
  "commissionentries": {
    "key": "commissionentries",
    "label": "commissionentries"
  },
  "commissionrules": {
    "key": "commissionrules",
    "label": "commissionrules"
  },
  "company": {
    "key": "company",
    "label": "company"
  },
  "costcenter": {
    "key": "costcenter",
    "label": "costcenter"
  },
  "coupon": {
    "key": "coupon",
    "label": "coupon"
  },
  "customfield": {
    "key": "customfield",
    "label": "customfield"
  },
  "customer": {
    "key": "customer",
    "label": "customer"
  },
  "customergroup": {
    "key": "customergroup",
    "label": "customergroup"
  },
  "customersegment": {
    "key": "customersegment",
    "label": "customersegment"
  },
  "customersubscriptions": {
    "key": "customersubscriptions",
    "label": "customersubscriptions"
  },
  "dashboard": {
    "key": "dashboard",
    "label": "dashboard"
  },
  "department": {
    "key": "department",
    "label": "department"
  },
  "depreciationentries": {
    "key": "depreciationentries",
    "label": "depreciationentries"
  },
  "depreciationschedules": {
    "key": "depreciationschedules",
    "label": "depreciationschedules"
  },
  "document": {
    "key": "document",
    "label": "document"
  },
  "employee": {
    "key": "employee",
    "label": "employee"
  },
  "employeecompensation": {
    "key": "employeecompensation",
    "label": "employeecompensation"
  },
  "endofdayreport": {
    "key": "endofdayreport",
    "label": "endofdayreport"
  },
  "events": {
    "key": "events",
    "label": "events"
  },
  "eventsessions": {
    "key": "eventsessions",
    "label": "eventsessions"
  },
  "exchangerate": {
    "key": "exchangerate",
    "label": "exchangerate"
  },
  "expense": {
    "key": "expense",
    "label": "expense"
  },
  "fixedasset": {
    "key": "fixedasset",
    "label": "fixedasset"
  },
  "forecastmodels": {
    "key": "forecastmodels",
    "label": "forecastmodels"
  },
  "forecastpredictions": {
    "key": "forecastpredictions",
    "label": "forecastpredictions"
  },
  "giftcard": {
    "key": "giftcard",
    "label": "giftcard"
  },
  "goodsreceipt": {
    "key": "goodsreceipt",
    "label": "goodsreceipt"
  },
  "importhistory": {
    "key": "importhistory",
    "label": "importhistory"
  },
  "integration": {
    "key": "integration",
    "label": "integration"
  },
  "invoice": {
    "key": "invoice",
    "label": "invoice"
  },
  "issuedtickets": {
    "key": "issuedtickets",
    "label": "issuedtickets"
  },
  "jobapplications": {
    "key": "jobapplications",
    "label": "jobapplications"
  },
  "jobpostings": {
    "key": "jobpostings",
    "label": "jobpostings"
  },
  "journalentry": {
    "key": "journalentry",
    "label": "journalentry"
  },
  "knowledgebase": {
    "key": "knowledgebase",
    "label": "knowledgebase"
  },
  "landedcost": {
    "key": "landedcost",
    "label": "landedcost"
  },
  "leaverequest": {
    "key": "leaverequest",
    "label": "leaverequest"
  },
  "loyaltyaccounts": {
    "key": "loyaltyaccounts",
    "label": "loyaltyaccounts"
  },
  "loyaltyledgers": {
    "key": "loyaltyledgers",
    "label": "loyaltyledgers"
  },
  "loyaltyprogram": {
    "key": "loyaltyprogram",
    "label": "loyaltyprogram"
  },
  "members": {
    "key": "members",
    "label": "members"
  },
  "membershiptiers": {
    "key": "membershiptiers",
    "label": "membershiptiers"
  },
  "module": {
    "key": "module",
    "label": "module"
  },
  "notification": {
    "key": "notification",
    "label": "notification"
  },
  "operation": {
    "key": "operation",
    "label": "operation"
  },
  "payment": {
    "key": "payment",
    "label": "payment"
  },
  "payrollrun": {
    "key": "payrollrun",
    "label": "payrollrun"
  },
  "payslip": {
    "key": "payslip",
    "label": "payslip"
  },
  "performancegoals": {
    "key": "performancegoals",
    "label": "performancegoals"
  },
  "performancereviews": {
    "key": "performancereviews",
    "label": "performancereviews"
  },
  "pos": {
    "key": "pos",
    "label": "pos"
  },
  "posconfiguration": {
    "key": "posconfiguration",
    "label": "posconfiguration"
  },
  "pricelist": {
    "key": "pricelist",
    "label": "pricelist"
  },
  "product": {
    "key": "product",
    "label": "product"
  },
  "productattribute": {
    "key": "productattribute",
    "label": "productattribute"
  },
  "productvariant": {
    "key": "productvariant",
    "label": "productvariant"
  },
  "project": {
    "key": "project",
    "label": "project"
  },
  "promotion": {
    "key": "promotion",
    "label": "promotion"
  },
  "purchaseorder": {
    "key": "purchaseorder",
    "label": "purchaseorder"
  },
  "quotation": {
    "key": "quotation",
    "label": "quotation"
  },
  "receipt": {
    "key": "receipt",
    "label": "receipt"
  },
  "receipttemplate": {
    "key": "receipttemplate",
    "label": "receipttemplate"
  },
  "register": {
    "key": "register",
    "label": "register"
  },
  "report": {
    "key": "report",
    "label": "report"
  },
  "reservations": {
    "key": "reservations",
    "label": "reservations"
  },
  "return": {
    "key": "return",
    "label": "return"
  },
  "rfq": {
    "key": "rfq",
    "label": "rfq"
  },
  "rmaitems": {
    "key": "rmaitems",
    "label": "rmaitems"
  },
  "rmarequests": {
    "key": "rmarequests",
    "label": "rmarequests"
  },
  "role": {
    "key": "role",
    "label": "role"
  },
  "sale": {
    "key": "sale",
    "label": "sale"
  },
  "salesorder": {
    "key": "salesorder",
    "label": "salesorder"
  },
  "schedules": {
    "key": "schedules",
    "label": "schedules"
  },
  "securitydashboard": {
    "key": "securitydashboard",
    "label": "securitydashboard"
  },
  "serialnumber": {
    "key": "serialnumber",
    "label": "serialnumber"
  },
  "shifts": {
    "key": "shifts",
    "label": "shifts"
  },
  "stockadjustment": {
    "key": "stockadjustment",
    "label": "stockadjustment"
  },
  "stockcount": {
    "key": "stockcount",
    "label": "stockcount"
  },
  "stocklevel": {
    "key": "stocklevel",
    "label": "stocklevel"
  },
  "stockmovement": {
    "key": "stockmovement",
    "label": "stockmovement"
  },
  "stocktransfer": {
    "key": "stocktransfer",
    "label": "stocktransfer"
  },
  "supportarticles": {
    "key": "supportarticles",
    "label": "supportarticles"
  },
  "supportcases": {
    "key": "supportcases",
    "label": "supportcases"
  },
  "systemsetting": {
    "key": "systemsetting",
    "label": "systemsetting"
  },
  "tablelayouts": {
    "key": "tablelayouts",
    "label": "tablelayouts"
  },
  "task": {
    "key": "task",
    "label": "task"
  },
  "taxentries": {
    "key": "taxentries",
    "label": "taxentries"
  },
  "taxreport": {
    "key": "taxreport",
    "label": "taxreport"
  },
  "taxzones": {
    "key": "taxzones",
    "label": "taxzones"
  },
  "template": {
    "key": "template",
    "label": "template"
  },
  "tenant": {
    "key": "tenant",
    "label": "tenant"
  },
  "tenantmodule": {
    "key": "tenantmodule",
    "label": "tenantmodule"
  },
  "ticketcomments": {
    "key": "ticketcomments",
    "label": "ticketcomments"
  },
  "tickets": {
    "key": "tickets",
    "label": "tickets"
  },
  "tickettypes": {
    "key": "tickettypes",
    "label": "tickettypes"
  },
  "timesheetentries": {
    "key": "timesheetentries",
    "label": "timesheetentries"
  },
  "timesheets": {
    "key": "timesheets",
    "label": "timesheets"
  },
  "tipentries": {
    "key": "tipentries",
    "label": "tipentries"
  },
  "trainingcourses": {
    "key": "trainingcourses",
    "label": "trainingcourses"
  },
  "trainingenrollments": {
    "key": "trainingenrollments",
    "label": "trainingenrollments"
  },
  "unitofmeasure": {
    "key": "unitofmeasure",
    "label": "unitofmeasure"
  },
  "user": {
    "key": "user",
    "label": "user"
  },
  "userrole": {
    "key": "userrole",
    "label": "userrole"
  },
  "usersession": {
    "key": "usersession",
    "label": "usersession"
  },
  "vendor": {
    "key": "vendor",
    "label": "vendor"
  },
  "vendorcontracts": {
    "key": "vendorcontracts",
    "label": "vendorcontracts"
  },
  "vendorquotation": {
    "key": "vendorquotation",
    "label": "vendorquotation"
  },
  "warehouse": {
    "key": "warehouse",
    "label": "warehouse"
  },
  "widgetbuilder": {
    "key": "widgetbuilder",
    "label": "widgetbuilder"
  },
  "widgetcatalog": {
    "key": "widgetcatalog",
    "label": "widgetcatalog"
  },
  "workflow": {
    "key": "workflow",
    "label": "workflow"
  },
  "workflowlogic": {
    "key": "workflowlogic",
    "label": "workflowlogic"
  }
} as const;

export const GENERATED_RESOURCE_ALIASES: Record<string, string> = {
  "dashboard": "dashboard",
  "products": "product",
  "package": "product",
  "packages": "product",
  "sales": "sale",
  "customers": "customer",
  "invoices": "invoice",
  "employees": "employee",
  "payments": "payment",
  "returns": "return",
  "reports": "report",
  "categories": "category",
  "brands": "brand",
  "suppliers": "vendor",
  "warehouses": "warehouse",
  "departments": "department",
  "registers": "register",
  "journals": "journalentry",
  "templates": "template",
  "users": "user",
  "companies": "company",
  "tenants": "tenant",
  "roles": "role",
  "modules": "module",
  "promotions": "promotion",
  "coupons": "coupon",
  "notifications": "notification",
  "comments": "comment",
  "documents": "document",
  "projects": "project",
  "tasks": "task",
  "salesorder": "salesorder",
  "sales_orders": "salesorder",
  "sales_deliveries": "salesdelivery",
  "sales_delivery": "salesdelivery",
  "sales_order": "salesorder",
  "productvariant": "productvariant",
  "product_variants": "productvariant",
  "product_variant": "productvariant",
  "stock_movements": "stockmovement",
  "stock_movement": "stockmovement",
  "stock_adjustments": "stockadjustment",
  "stock_adjustment": "stockadjustment",
  "goods_receipts": "goodsreceipt",
  "goods_receipt": "goodsreceipt",
  "payroll_runs": "payrollrun",
  "payroll_run": "payrollrun",
  "payslips": "payslip",
  "payslip": "payslip",
  "leave_requests": "leaverequest",
  "leave_request": "leaverequest",
  "employee_compensation": "employeecompensation",
  "cashier_sessions": "cashiersession",
  "cashier_session": "cashiersession",
  "cash_movements": "cashmovement",
  "cash_movement": "cashmovement",
  "user_roles": "userrole",
  "user_role": "userrole",
  "user_sessions": "usersession",
  "user_session": "usersession",
  "audit_logs": "auditlog",
  "audit_log": "auditlog",
  "accounts": "account",
  "vendors": "vendor",
  "chart_of_accounts": "account",
  "system_settings": "systemsetting",
  "integrations": "integration",
  "tenant_modules": "tenantmodule",
  "stock_levels": "stocklevel",
  "stock_level": "stocklevel",
  "customer_segments": "customersegment",
  "customer_segment": "customersegment",
  "product_attributes": "productattribute",
  "product_attribute": "productattribute",
  "batch_tracking": "batch",
  "batchtracking": "batch",
  "serial_numbers": "serialnumber",
  "stock_transfers": "stocktransfer",
  "stock_transfer": "stocktransfer",
  "stock_counts": "stockcount",
  "stock_count": "stockcount",
  "posterminalconfig": "posconfiguration",
  "pos_configuration": "posconfiguration",
  "receipt_templates": "receipttemplate",
  "end_of_day_reports": "endofdayreport",
  "endofdaysnapshot": "endofdayreport",
  "end_of_day_snapshot": "endofdayreport",
  "end_of_day_snapshots": "endofdayreport",
  "price_lists": "pricelist",
  "price_list": "pricelist",
  "custom_field": "customfield",
  "custom_fields": "customfield",
  "customer_groups": "customergroup",
  "customer_group": "customergroup",
  "loyalty_programs": "loyaltyprogram",
  "loyalty_program": "loyaltyprogram",
  "gift_cards": "giftcard",
  "gift_card": "giftcard",
  "purchase_orders": "purchaseorder",
  "purchase_order": "purchaseorder",
  "purchaseorderitem": "purchaseorder",
  "purchase_order_items": "purchaseorder",
  "rfqs": "rfq",
  "vendor_quotations": "vendorquotation",
  "accounts_receivable": "accountsreceivable",
  "accounts_payable": "accountspayable",
  "general_ledger": "account",
  "generalledger": "account",
  "trial_balance": "journalentry",
  "trialbalance": "journalentry",
  "profit_loss": "journalentry",
  "profitloss": "journalentry",
  "cash_flow": "journalentry",
  "cashflow": "journalentry",
  "balance_sheet": "journalentry",
  "balancesheet": "journalentry",
  "tax_reports": "taxreport",
  "tax_report": "taxreport",
  "fixed_assets": "fixedasset",
  "fixed_asset": "fixedasset",
  "cost_centers": "costcenter",
  "cost_center": "costcenter",
  "exchange_rates": "exchangerate",
  "exchange_rate": "exchangerate",
  "knowledge_base": "knowledgebase",
  "access_control": "accesscontrol",
  "security_dashboard": "securitydashboard",
  "import_history": "importhistory",
  "approval_workflows": "approvalworkflow",
  "approvals": "approvalworkflow",
  "approval_chains": "workflow",
  "approvalchain": "workflow",
  "approvalchains": "workflow",
  "automations": "workflow",
  "automation": "workflow",
  "workflows": "workflow",
  "workflowlogic": "workflowlogic",
  "workflow_logic": "workflowlogic",
  "unit_of_measure": "unitofmeasure",
  "landed_cost": "landedcost",
  "landed_costs": "landedcost",
  "budgets": "budget",
  "expenses": "expense",
  "quotations": "quotation",
  "receipts": "receipt",
  "purchasing": "purchaseorder",
  "accounting": "account",
  "inventory": "stocklevel",
  "finance": "account",
  "hr": "employee",
  "attendance": "employee",
  "settings": "systemsetting",
  "operations": "operation",
  "b2b_contracts": "b2bcontracts",
  "b2bcontract": "b2bcontracts",
  "b2b_tiers": "b2btiers",
  "b2btier": "b2btiers",
  "booking_services": "bookingservices",
  "bookingservice": "bookingservices",
  "appointment": "appointments",
  "asset_categories": "assetcategories",
  "assetcategory": "assetcategories",
  "benefit_enrollments": "benefitenrollments",
  "benefit_plans": "benefitplans",
  "benefitenrollment": "benefitenrollments",
  "benefitplan": "benefitplans",
  "commission_entries": "commissionentries",
  "commission_rules": "commissionrules",
  "commissionentry": "commissionentries",
  "commissionrule": "commissionrules",
  "customer_subscriptions": "customersubscriptions",
  "customersubscription": "customersubscriptions",
  "depreciation_entries": "depreciationentries",
  "depreciation_schedules": "depreciationschedules",
  "depreciationentry": "depreciationentries",
  "depreciationschedule": "depreciationschedules",
  "event": "events",
  "event_sessions": "eventsessions",
  "eventsession": "eventsessions",
  "forecast_models": "forecastmodels",
  "forecast_predictions": "forecastpredictions",
  "forecastmodel": "forecastmodels",
  "forecastprediction": "forecastpredictions",
  "issued_tickets": "issuedtickets",
  "issuedticket": "issuedtickets",
  "job_applications": "jobapplications",
  "job_postings": "jobpostings",
  "jobapplication": "jobapplications",
  "jobposting": "jobpostings",
  "loyalty_accounts": "loyaltyaccounts",
  "loyalty_ledgers": "loyaltyledgers",
  "loyaltyaccount": "loyaltyaccounts",
  "loyaltyledger": "loyaltyledgers",
  "member": "members",
  "membership_tiers": "membershiptiers",
  "membershiptier": "membershiptiers",
  "performance_goals": "performancegoals",
  "performance_reviews": "performancereviews",
  "performancegoal": "performancegoals",
  "performancereview": "performancereviews",
  "po": "pos",
  "reservation": "reservations",
  "rma_items": "rmaitems",
  "rma_requests": "rmarequests",
  "rmaitem": "rmaitems",
  "rmarequest": "rmarequests",
  "schedule": "schedules",
  "shift": "shifts",
  "support_articles": "supportarticles",
  "support_cases": "supportcases",
  "supportarticle": "supportarticles",
  "supportcase": "supportcases",
  "table_layouts": "tablelayouts",
  "tablelayout": "tablelayouts",
  "tax_entries": "taxentries",
  "taxentry": "taxentries",
  "tax_zones": "taxzones",
  "taxzone": "taxzones",
  "ticket": "tickets",
  "ticket_comments": "ticketcomments",
  "ticket_types": "tickettypes",
  "ticketcomment": "ticketcomments",
  "tickettype": "tickettypes",
  "timesheet": "timesheets",
  "timesheet_entries": "timesheetentries",
  "timesheetentry": "timesheetentries",
  "tip_entries": "tipentries",
  "tipentry": "tipentries",
  "training_courses": "trainingcourses",
  "training_enrollments": "trainingenrollments",
  "trainingcourse": "trainingcourses",
  "trainingenrollment": "trainingenrollments",
  "vendor_contracts": "vendorcontracts",
  "vendorcontract": "vendorcontracts",
  "widget_builder": "widgetbuilder",
  "widget_catalog": "widgetcatalog"
};
