---
sidebar_position: 3
---

# Business Functions Reference

Typed domain commands execute at `POST /api/v1/functions/<name>`. Out of **639** entries in `openapi-metadata.json`, **246** are marked read-only (safe for previews and read-only scopes) and **393** perform validated state transitions or postings.

## [`assets`](../linear-erp/backend/modules/assets.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `acquireAsset` | Mutating | `id`, `payment_method` |
| `disposeAsset` | Mutating | `disposal_date`, `id`, `proceeds`, `reason` |
| `activateDepreciationSchedule` | Mutating | `id` |
| `postDepreciationEntry` | Mutating | `id` |
| `runDepreciation` | Mutating | `period` |

## [`attachments`](../linear-erp/backend/modules/attachments.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `listAttachments` | Read-only | `entity_id`, `entity_type` |
| `removeAttachment` | Mutating | `id`, `reason` |

## [`auth`](../linear-erp/backend/modules/auth.md) (52)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `approveRoleChange` | Mutating | `from_role`, `tenant_id`, `to_role`, `user_id` |
| `assignSuperAdmin` | Mutating | `tenantId`, `userEmail`, `user_id` |
| `assignTenantAdmin` | Mutating | `tenantId`, `userEmail`, `user_id` |
| `assignUserRole` | Mutating | `approval_note`, `company_id`, `expires_at`, `is_active`, `is_default`, `role_id`, `role_type`, `scope`, `status`, `tenant_id` (+3) |
| `assignUserRoles` | Mutating | `assignments` |
| `bulkUpdateUserRoles` | Mutating | `updates` |
| `changeEmployeePIN` | Mutating | `employee_id`, `new_pin`, `old_pin`, `self`, `user_id` |
| `createCustomRole` | Mutating | `base_role_type`, `data_scope`, `description`, `field_rules`, `name`, `permissions`, `restrictions` |
| `createPosStaff` | Mutating | `allowed_register_ids`, `allowed_warehouse_ids`, `badge_id`, `company_id`, `employee_id`, `full_name`, `pin`, `pos_role` |
| `createUserWithDetails` | Mutating | `avatar_url`, `badge_id`, `barcode`, `company_id`, `department_name`, `email`, `employee_id`, `employee_number`, `full_name`, `hire_date` (+9) |
| `deleteCustomRole` | Mutating | `role_id` |
| `deleteUser` | Mutating | `user_id` |
| `getAccessReview` | Read-only | — |
| `getCustomRolePermissions` | Read-only | `role_id` |
| `getMySessions` | Read-only | — |
| `getSignedAccessReview` | Read-only | `id` |
| `listBuiltInRoles` | Read-only | — |
| `listCompanyUserSessions` | Read-only | `page`, `search`, `size`, `status` |
| `listPermissionPairs` | Read-only | — |
| `listRoleAssignments` | Read-only | `page`, `role_types`, `search`, `size`, `status` |
| `listUserAccessSummaries` | Read-only | `user_ids` |
| `getPlatformUsers` | Read-only | `filters`, `page`, `query`, `size` |
| `getSetupAdminEligibility` | Read-only | — |
| `getUser` | Read-only | `user_id` |
| `getUserCompanies` | Read-only | `user_id` |
| `getUserRoles` | Read-only | `company_id`, `tenant_id`, `userId`, `user_id` |
| `getUsers` | Read-only | `across_companies`, `company_id`, `filters`, `page`, `query`, `size`, `tenant_id` |
| `previewPermissionPairs` | Read-only | `base_role_type`, `except_assignment_ids`, `permissions`, `restrictions`, `roles`, `user_id` |
| `requestPasswordReset` | Mutating | `app_url`, `email` |
| `removePermissionPair` | Mutating | `first`, `second` |
| `removePosStaff` | Mutating | `employee_id` |
| `revokeUserSessions` | Mutating | `session_ids` |
| `savePermissionPair` | Mutating | `first`, `mode`, `reason`, `second` |
| `signOffAccessReview` | Mutating | `fingerprint`, `note` |
| `revokeUserRole` | Mutating | `assignment_id` |
| `revokeUserRoles` | Mutating | `assignment_ids` |
| `resendVerificationEmail` | Mutating | `app_url`, `email` |
| `resetPasswordWithToken` | Mutating | `new_password`, `token` |
| `updateUserRoleAssignment` | Mutating | `approval_note`, `assignment_id`, `expires_at`, `is_active`, `is_default`, `role_id`, `role_type`, `status`, `valid_from`, `warehouse_ids` |
| `resetUserMFA` | Mutating | `user_id` |
| `resetUserPassword` | Mutating | `new_password`, `user_id` |
| `sendPasswordResetEmail` | Mutating | `user_id` |
| `setupAdmin` | Mutating | — |
| `trackSession` | Mutating | `action`, `company_id`, `employee_id`, `location`, `role_id`, `role_type`, `session_id`, `tenant_id`, `user_agent`, `user_id` |
| `updateCustomRolePermissions` | Mutating | `data_scope`, `field_rules`, `permissions`, `restrictions`, `role_id`, `updated_at` |
| `updatePosStaff` | Mutating | `allowed_register_ids`, `allowed_warehouse_ids`, `badge_id`, `employee_id`, `pos_role` |
| `updateUser` | Mutating | `avatar_url`, `badge_id`, `barcode`, `current_password`, `customer_id`, `department_name`, `email`, `employee_id`, `employee_number`, `full_name` (+11) |
| `validatePermission` | Read-only | `action`, `base_role_type`, `permission`, `resource`, `resource_id`, `role`, `role_id`, `user_id` |
| `validateSecurityAction` | Read-only | `action`, `context`, `userId`, `user_id` |
| `verifyEmail` | Mutating | `token` |
| `verifyEmployeePIN` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `approver_role_filter`, `company_id`, `employee_id`, `pin`, `register_id`, `user_id` |
| `verifyManagerCredentials` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `approver_role_filter`, `company_id`, `email`, `mfa_code`, `password`, `register_id` |

## [`b2b`](../linear-erp/backend/modules/b2b.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `activateContract` | Mutating | `id` |
| `terminateContract` | Mutating | `id`, `reason` |

## [`benefits`](../linear-erp/backend/modules/benefits.md) (1)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `terminateBenefitEnrollment` | Mutating | `end_date`, `id`, `reason` |

## [`billing`](../linear-erp/backend/modules/billing.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `platformListPlans` | Read-only | — |
| `platformSavePlan` | Mutating | `code`, `company_limit`, `create`, `currency`, `description`, `display_order`, `included_modules`, `is_active`, `name`, `people_limit` (+5) |

## [`bookings`](../linear-erp/backend/modules/bookings.md) (12)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `confirmBooking` | Mutating | `id` |
| `cancelBooking` | Mutating | `cancelled_by`, `id`, `reason` |
| `cancelBookingForCustomer` | Mutating | `id`, `reason` |
| `markNoShow` | Mutating | `id` |
| `completeBooking` | Mutating | `batches`, `id`, `serial_numbers`, `warehouse_id` |
| `billBooking` | Mutating | `batches`, `id`, `serial_numbers`, `warehouse_id` |
| `getBookingCancellation` | Read-only | `id` |
| `settleBookingCancellation` | Mutating | `id`, `outcome`, `reason`, `register_id`, `session_id` |
| `listAppointmentMessages` | Read-only | `id` |
| `getBookingPage` | Read-only | — |
| `saveBookingPage` | Mutating | `days_ahead`, `hours`, `link`, `message`, `notice_hours`, `open`, `service_ids`, `slot_minutes`, `staff_ids` |
| `replaceBookingPageLink` | Mutating | — |

## [`budgeting`](../linear-erp/backend/modules/budgeting.md) (4)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `approveBudget` | Mutating | `id` |
| `closeBudget` | Mutating | `id` |
| `approveBudgetLine` | Mutating | `id` |
| `lockBudgetLine` | Mutating | `id` |

## [`catalog`](../linear-erp/backend/modules/catalog.md) (12)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `bulkUpdateProducts` | Mutating | `ids`, `updates` |
| `productEditHistory` | Mutating | `action`, `history_id`, `include_variants`, `product_id`, `variant_id` |
| `duplicateVariant` | Mutating | `variant_id` |
| `importVariantsFromCsv` | Mutating | `company_id`, `variants` |
| `importProducts` | Mutating | `company_id`, `default_warehouse_id`, `dry_run`, `mode`, `products` |
| `validateBarcodesUnique` | Read-only | `barcodes`, `codes`, `company_id`, `currentProductId`, `currentVariantId` |
| `getProductNavigation` | Read-only | `product_id` |
| `getProductQuickStats` | Read-only | `product_id` |
| `lookupBarcode` | Read-only | `barcode`, `company_id`, `first_match` |
| `getProductComponents` | Read-only | `product_id` |
| `setProductComponents` | Mutating | `components`, `product_id`, `variant_id` |
| `getItemUnits` | Read-only | `items` |

## [`collaboration`](../linear-erp/backend/modules/collaboration.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `listMentionableMembers` | Read-only | `ids`, `limit`, `q` |
| `listAssignableMembers` | Read-only | `ids`, `limit`, `q` |

## [`commissions`](../linear-erp/backend/modules/commissions.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `calculateCommission` | Read-only | `employee_id`, `sale_id`, `sale_total`, `sales_channel` |
| `getCommissionPayout` | Read-only | — |
| `approveCommissionEntries` | Mutating | `id`, `ids`, `reason` |
| `markCommissionEntriesPaid` | Mutating | `id`, `ids`, `payment_method`, `reference`, `register_id`, `session_id` |
| `voidCommissionEntries` | Mutating | `id`, `ids`, `reason` |

## [`customers`](../linear-erp/backend/modules/customers.md) (36)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getCustomer` | Read-only | `company_id`, `id`, `tenant_id` |
| `listInteractions` | Read-only | `company_id`, `entity_id`, `entity_type`, `page`, `size`, `tenant_id` |
| `logInteraction` | Mutating | `body`, `channel`, `company_id`, `direction`, `entity_id`, `entity_type`, `follow_up_at`, `metadata`, `outcome`, `performed_by` (+4) |
| `issueGoodwillStoreCredit` | Mutating | `amount`, `company_id`, `customer_id`, `idempotency_key`, `reason` |
| `getCustomerInsights` | Read-only | `days`, `limit` |
| `listCustomerConsents` | Read-only | `customer_id` |
| `recordCustomerConsent` | Mutating | `customer_id`, `granted`, `kind`, `source` |
| `listCustomerContacts` | Read-only | `customer_id` |
| `saveCustomerContact` | Mutating | `customer_id`, `email`, `gets_invoices`, `id`, `name`, `phone`, `role` |
| `removeCustomerContact` | Mutating | `customer_id`, `id` |
| `findDoubleCustomers` | Read-only | — |
| `previewCustomerMerge` | Read-only | `join_id`, `keep_id` |
| `mergeCustomers` | Mutating | `join_id`, `keep_id` |
| `findEnquiryCustomers` | Read-only | `enquiry_id` |
| `convertEnquiry` | Mutating | `customer_id`, `enquiry_id`, `quotation` |
| `settleEnquiry` | Mutating | `enquiry_id`, `outcome`, `reason` |
| `listFollowUps` | Read-only | `days`, `limit`, `mine`, `offset` |
| `finishFollowUp` | Mutating | `id`, `kind`, `next_step`, `next_step_on` |
| `setSegmentRules` | Mutating | `match`, `rules`, `segment_id` |
| `previewSegmentRules` | Read-only | `match`, `rules` |
| `refreshSegment` | Mutating | `segment_id` |
| `listSegmentMembers` | Read-only | `limit`, `offset`, `segment_id` |
| `listSegmentChoices` | Read-only | — |
| `previewCampaign` | Read-only | `segment_id` |
| `previewCampaignMail` | Read-only | `campaign_id` |
| `getCampaignProgress` | Read-only | `campaign_id` |
| `listCampaignPeople` | Read-only | `campaign_id`, `limit`, `offset`, `read`, `status` |
| `sendCampaignTest` | Mutating | `campaign_id` |
| `startCampaign` | Mutating | `campaign_id` |
| `stopCampaign` | Mutating | `campaign_id` |
| `getCustomerPage` | Read-only | — |
| `saveCustomerPage` | Mutating | `message`, `open` |
| `replaceCustomerPageLink` | Mutating | — |
| `sendCustomerPageLink` | Mutating | `customer_id` |
| `listCustomerPageVisits` | Read-only | `customer_id` |
| `endCustomerPageVisits` | Mutating | `customer_id` |

## [`dashboard`](../linear-erp/backend/modules/dashboard.md) (19)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `assignDashboardToRole` | Mutating | `company_id`, `dashboard_key`, `is_default`, `label`, `layout`, `role_id`, `template_id`, `tenant_id`, `user_id` |
| `deleteWidgetInstance` | Mutating | `company_id`, `id`, `tenant_id` |
| `getDashboardData` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getDashboardSales` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getKPIMetrics` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `getSalesAnalytics` | Read-only | `compare_previous`, `date_from`, `date_to`, `granularity`, `product_limit`, `register_id`, `warehouse_id` |
| `getShopDashboard` | Read-only | `recent_limit` |
| `getTopProducts` | Read-only | `company_id`, `limit`, `period`, `tenant_id` |
| `listDashboardTemplates` | Read-only | `company_id`, `dashboard_key`, `page`, `size`, `tenant_id` |
| `listReportDatasets` | Read-only | `company_id`, `tenant_id` |
| `listReportFieldValues` | Read-only | `company_id`, `dataset`, `field`, `limit`, `tenant_id` |
| `listWidgetInstances` | Read-only | `company_id`, `dashboard_key`, `page`, `size`, `tenant_id` |
| `listWidgetTypes` | Read-only | `module_code`, `tenant_id` |
| `queryWidgetData` | Read-only | `company_id`, `config`, `period`, `tenant_id`, `widget_type_key` |
| `queryWidgetsData` | Read-only | `company_id`, `tenant_id`, `widgets` |
| `resolveDashboardForUser` | Read-only | `company_id`, `dashboard_key`, `role_id`, `tenant_id`, `user_id` |
| `runReport` | Read-only | `columns`, `company_id`, `dataset`, `date_field`, `date_from`, `date_to`, `filters`, `limit`, `measures`, `sort` (+1) |
| `saveDashboardTemplate` | Mutating | `company_id`, `dashboard_key`, `id`, `is_default`, `label`, `layout`, `role_id`, `scope`, `tenant_id`, `user_id` |
| `saveWidgetInstance` | Mutating | `company_id`, `config`, `dashboard_definition_id`, `dashboard_key`, `default_height`, `default_size`, `drill_down`, `id`, `is_visible_default`, `tenant_id` (+3) |

## [`edge_functions`](../linear-erp/backend/modules/edge_functions.md) (1)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `edgeFunctionsInvoke` | Mutating | — |

## [`events`](../linear-erp/backend/modules/events.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `scheduleEvent` | Mutating | `id` |
| `publishEvent` | Mutating | `id` |
| `startEvent` | Mutating | `id` |
| `completeEvent` | Mutating | `id` |
| `cancelEvent` | Mutating | `id`, `reason` |

## [`export`](../linear-erp/backend/modules/export.md) (7)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `addImportRows` | Mutating | `id`, `rows` |
| `cancelImport` | Mutating | `id` |
| `checkImport` | Mutating | `id` |
| `createImport` | Mutating | `entity`, `entity_label`, `file_name`, `match_field`, `on_match`, `request_key`, `total_rows` |
| `getImport` | Read-only | `id` |
| `startImport` | Mutating | `id` |
| `undoImport` | Mutating | `id` |

## [`finance`](../linear-erp/backend/modules/finance.md) (83)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `closeFiscalPeriod` | Mutating | `period_id`, `reason` |
| `lockFiscalPeriod` | Mutating | `period_id`, `reason` |
| `reopenFiscalPeriod` | Mutating | `period_id`, `reason` |
| `convertCurrency` | Read-only | `amount`, `from`, `to` |
| `getPostingAccounts` | Read-only | — |
| `setPostingAccount` | Mutating | `account_id`, `symbol` |
| `getCostCenterDefaults` | Read-only | — |
| `setCostCenterDefault` | Mutating | `cost_center_id`, `source_id`, `source_type` |
| `postJournal` | Mutating | `journal_id` |
| `reverseJournal` | Mutating | `journal_id`, `reason`, `reversal_date` |
| `getJournalSchedules` | Read-only | — |
| `setJournalRecurrence` | Mutating | `auto_post`, `end_date`, `frequency`, `journal_id`, `last_amount`, `next_date` |
| `stopJournalRecurrence` | Mutating | `journal_id` |
| `setJournalReversalDate` | Mutating | `journal_id`, `reverse_on` |
| `seedChartOfAccounts` | Mutating | — |
| `getFinanceMetrics` | Read-only | `company_id`, `tenant_id` |
| `getInvoiceMetrics` | Read-only | `invoice_type` |
| `revalueForeignCurrency` | Mutating | `as_of` |
| `importBankStatement` | Mutating | `account_id`, `lines` |
| `getBankReconciliation` | Read-only | `account_id`, `from`, `ledger_offset`, `ledger_search`, `open_only`, `page_size`, `statement_filter`, `statement_offset`, `statement_search`, `to` |
| `matchBankStatementLine` | Mutating | `ledger_id`, `statement_line_id` |
| `unmatchBankStatementLine` | Mutating | `statement_line_id` |
| `matchBankStatementLines` | Mutating | `difference_account_id`, `difference_note`, `ledger_ids`, `statement_line_id` |
| `removeBankStatementLines` | Mutating | `statement_line_ids` |
| `getUnsettledCardSales` | Read-only | `from`, `to` |
| `settleCardClearing` | Mutating | `bank_account_id`, `date`, `fee_account_id`, `idempotency_key`, `ledger_ids`, `notes`, `received_amount`, `reference`, `statement_line_id` |
| `getOnlinePaymentAttempts` | Read-only | `invoice_id`, `needs_review` |
| `markOnlinePaymentReviewed` | Mutating | `id` |
| `refundOnlineInvoicePayment` | Mutating | `amount`, `idempotency_key`, `invoice_id`, `reason` |
| `getOnlineRefundJobs` | Read-only | `status` |
| `retryOnlineRefundJob` | Mutating | `id` |
| `getBankSignOff` | Read-only | `account_id`, `closing_balance`, `earlier_ledger_ids`, `notes`, `opening_balance`, `period_start`, `statement_date` |
| `completeBankSignOff` | Mutating | `account_id`, `closing_balance`, `earlier_ledger_ids`, `notes`, `opening_balance`, `period_start`, `statement_date` |
| `reopenBankSignOff` | Mutating | `reason`, `sign_off_id` |
| `approveExpense` | Mutating | `expense_id` |
| `rejectExpense` | Mutating | `expense_id`, `reason` |
| `reimburseExpense` | Mutating | `expense_id`, `payment_account_id`, `payment_date` |
| `cancelExpense` | Mutating | `expense_id`, `reason` |
| `recordPettyCashExpense` | Mutating | `amount`, `approval_token`, `category`, `description`, `has_receipt`, `idempotency_key`, `notes`, `reference_number`, `session_id`, `supplier_id` (+2) |
| `recordPaidExpense` | Mutating | `amount`, `category`, `cost_center_id`, `description`, `expense_date`, `has_receipt`, `idempotency_key`, `notes`, `payment_account_id`, `payment_method` (+5) |
| `voidPaymentAccounting` | Mutating | `company_id`, `payment_id`, `reason`, `tenant_id` |
| `createSupplierCreditNote` | Mutating | `bill_id`, `date`, `draft`, `idempotency_key`, `lines`, `reason`, `supplier_reference` |
| `previewSupplierCreditNote` | Read-only | `bill_id` |
| `applyCreditNote` | Mutating | `amount`, `credit_note_id`, `date`, `idempotency_key`, `invoice_id` |
| `allocatePayment` | Mutating | `amount`, `date`, `idempotency_key`, `invoice_id`, `payment_id` |
| `applyPaymentToOpenInvoices` | Mutating | `payment_id` |
| `getSubledgerReconciliation` | Read-only | `as_of` |
| `getOpenItems` | Read-only | `as_of`, `party_id`, `side` |
| `transferFunds` | Mutating | `amount`, `currency`, `date`, `fee_account_id`, `fee_amount`, `from_account_id`, `idempotency_key`, `notes`, `received_amount`, `received_currency` (+2) |
| `voidFundTransfer` | Mutating | `reason`, `transfer_id` |
| `getSisterCompanies` | Read-only | — |
| `setSisterCompany` | Mutating | `company_id`, `customer_id`, `supplier_id` |
| `getSisterDocument` | Read-only | `invoice_id` |
| `getSisterDocuments` | Read-only | — |
| `draftSisterBill` | Mutating | `company_id`, `invoice_id` |
| `getSisterPaymentChoices` | Read-only | `company_id` |
| `getSisterPayments` | Read-only | `page` |
| `recordSisterPayment` | Mutating | `account_id`, `amount`, `bill_id`, `company_id`, `currency`, `date`, `idempotency_key`, `kind`, `notes`, `partner_account_id` (+1) |
| `voidSisterPayment` | Mutating | `payment_id`, `reason` |
| `getEInvoice` | Read-only | `invoice_id` |
| `makeEInvoice` | Mutating | `again`, `invoice_id` |
| `getEInvoiceFile` | Read-only | `invoice_id` |
| `getRefundableCredit` | Read-only | `party_id`, `side` |
| `refundCredit` | Mutating | `amount`, `currency`, `date`, `idempotency_key`, `notes`, `party_id`, `payment_account_id`, `reference`, `side`, `source_ids` |
| `getRevenueSchedule` | Read-only | `from`, `invoice_id`, `limit`, `subscription_id` |
| `submitExpenseForApproval` | Mutating | `company_id`, `expense_id`, `tenant_id` |
| `submitTaxReport` | Mutating | `id` |
| `approveTaxReport` | Mutating | `id` |
| `reopenTaxReport` | Mutating | `id`, `reason` |
| `payTaxReturn` | Mutating | `amount`, `id`, `idempotency_key`, `payment_account_id`, `payment_date`, `reference` |
| `reverseTaxPayment` | Mutating | `payment_id`, `reason` |
| `getPaymentWithholding` | Read-only | `amount`, `currency`, `customer_id`, `invoice_id`, `payment_type`, `supplier_id`, `withholding_type_id` |
| `recordWithholdingCertificate` | Mutating | `certificate_date`, `certificate_number`, `payment_id` |
| `getWithholdingReport` | Read-only | `company_id`, `date_from`, `date_to`, `side` |
| `previewCollectionNotice` | Read-only | `customer_id`, `message`, `stage`, `subject`, `to` |
| `sendCollectionNotice` | Mutating | `customer_id`, `message`, `stage`, `subject`, `to` |
| `logCollectionContact` | Mutating | `channel`, `customer_id`, `note`, `outcome`, `promised_date` |
| `getCollectionHistory` | Read-only | `customer_id` |
| `getOpeningBalances` | Read-only | — |
| `saveOpeningBalances` | Mutating | `cutover_date`, `documents`, `lines`, `revision` |
| `discardOpeningBalances` | Mutating | `id` |
| `postOpeningBalances` | Mutating | `accept_difference`, `id`, `revision` |
| `reverseOpeningBalances` | Mutating | `id`, `reason` |

## [`forecasting`](../linear-erp/backend/modules/forecasting.md) (4)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `trainForecastModel` | Mutating | `id` |
| `publishForecast` | Mutating | `id` |
| `getForecastOutlook` | Read-only | `id` |
| `planReplenishment` | Read-only | `cycle_days`, `review_days`, `service_level`, `warehouse_id` |

## [`hr`](../linear-erp/backend/modules/hr.md) (23)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `verifyEmployeeDocument` | Mutating | `id`, `reason`, `version` |
| `rejectEmployeeDocument` | Mutating | `id`, `reason`, `version` |
| `getStaffDatesComingUp` | Read-only | `employee_id`, `within_days` |
| `createLeaveRequest` | Mutating | `employee_id`, `end_date`, `leave_type_id`, `reason`, `start_date` |
| `approveLeaveRequest` | Mutating | `id` |
| `rejectLeaveRequest` | Mutating | `id`, `reason` |
| `cancelLeaveRequest` | Mutating | `id` |
| `previewLeaveRequest` | Read-only | `employee_id`, `end_date`, `leave_type_id`, `reason`, `start_date` |
| `getLeaveReviewDetails` | Read-only | `ids` |
| `getMyLeave` | Read-only | `year` |
| `adjustLeaveBalance` | Mutating | `days`, `employee_id`, `leave_type_id`, `reason`, `year` |
| `clockAttendance` | Mutating | `action` |
| `getMyAttendance` | Read-only | — |
| `getAttendanceNotOnTimesheet` | Read-only | `from`, `to` |
| `getMyEmployeeProfile` | Read-only | — |
| `updateMyEmployeeProfile` | Mutating | `emergency_contact_name`, `emergency_contact_phone`, `phone`, `photo_url` |
| `changeEmployeePay` | Mutating | `effective_from`, `employee_id`, `hourly_rate`, `reason`, `salary`, `salary_type` |
| `changeEmployeeJob` | Mutating | `department_id`, `effective_from`, `employee_id`, `employment_type`, `job_title`, `manager_id`, `reason` |
| `cancelEmployeeChange` | Mutating | `employee_id`, `id` |
| `getEmployeeChanges` | Read-only | `employee_id` |
| `closeEmployeeAccess` | Mutating | `employee_id` |
| `getHRSettings` | Read-only | — |
| `updateHRSettings` | Mutating | `absence_deduction_from`, `commission_pay_name`, `commission_taxable`, `commission_with_payroll`, `employee_number_auto`, `employee_number_digits`, `employee_number_prefix`, `end_of_service_max_months`, `end_of_service_min_years`, `end_of_service_resigned_tiers` (+28) |

## [`inventory`](../linear-erp/backend/modules/inventory.md) (37)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `adjustStock` | Mutating | `adjustment_number`, `adjustment_type`, `batch_number`, `company_id`, `expiry_date`, `id`, `product_id`, `quantity`, `reason`, `serial_numbers` (+4) |
| `getInventoryHubStats` | Read-only | `company_id`, `tenant_id`, `warehouse_id` |
| `getLowStockItems` | Read-only | `by_product`, `limit`, `product_ids` |
| `saveWarehouseLevels` | Mutating | `levels`, `product_id`, `product_variant_id` |
| `reserveStock` | Mutating | `cart_tab_id`, `expires_in_minutes`, `product_id`, `quantity`, `reason`, `register_id`, `reservation_id`, `session_id`, `variant_id`, `warehouse_id` |
| `releaseStockReservation` | Mutating | `cart_tab_id`, `expires_in_minutes`, `product_id`, `quantity`, `reason`, `register_id`, `reservation_id`, `session_id`, `variant_id`, `warehouse_id` |
| `createStockTransfer` | Mutating | `from_warehouse_id`, `id`, `items`, `notes`, `reason`, `receive_now`, `to_warehouse_id`, `transfer_date` |
| `shipStockTransfer` | Mutating | `items`, `transfer_id` |
| `receiveStockTransfer` | Mutating | `items`, `transfer_id` |
| `cancelStockTransfer` | Mutating | `items`, `transfer_id` |
| `createStockCount` | Mutating | `company_id`, `count_type`, `counted_at`, `id`, `items`, `notes`, `snapshot_at`, `status`, `tenant_id`, `warehouse_id` |
| `startStockCount` | Mutating | `bin_prefix`, `category_id`, `count_type`, `id`, `notes`, `warehouse_id` |
| `saveStockCountLines` | Mutating | `lines`, `stock_count_id` |
| `completeStockCount` | Mutating | `blank_lines`, `notes`, `stock_count_id` |
| `reopenStockCount` | Mutating | `stock_count_id` |
| `getStockCountSheet` | Read-only | `after`, `changed_since`, `size`, `stock_count_id` |
| `getStockCountUnits` | Read-only | `product_id`, `product_variant_id`, `stock_count_id` |
| `approveStockCount` | Mutating | `stock_count_id` |
| `cancelStockCount` | Mutating | `stock_count_id` |
| `getWarehouseStock` | Read-only | `page`, `product_id`, `size`, `warehouse_id` |
| `getSellableTracking` | Read-only | `product_id`, `quantity`, `search`, `variant_id`, `warehouse_id` |
| `getProductSupply` | Read-only | `product_ids`, `warehouse_id` |
| `listMakeableItems` | Read-only | `search`, `warehouse_id` |
| `previewMakeItems` | Read-only | `product_id`, `quantity`, `variant_id`, `warehouse_id` |
| `listMadeItems` | Read-only | `limit`, `offset`, `warehouse_id` |
| `makeItems` | Mutating | `batch_number`, `expiry_date`, `id`, `notes`, `parts`, `product_id`, `quantity`, `serial_numbers`, `variant_id`, `warehouse_id` |
| `undoMadeItems` | Mutating | `id`, `reason`, `warehouse_id` |
| `listBatchStock` | Read-only | `batch_ids` |
| `getBatchTrace` | Read-only | `batch_id` |
| `setBatchHold` | Mutating | `action`, `batch_id`, `hold`, `reason` |
| `getCOGSReport` | Read-only | `date_from`, `date_to` |
| `getStockValueAsOf` | Read-only | `as_of` |
| `allocateLandedCosts` | Mutating | `allocation_method`, `bill_reference`, `costs`, `goods_receipt_id`, `id` |
| `reverseLandedCost` | Mutating | `id`, `reason` |
| `listRefusedStockPostings` | Read-only | — |
| `retryRefusedStockPosting` | Mutating | `id`, `lines`, `warehouse_id` |
| `dismissRefusedStockPosting` | Mutating | `id`, `lines`, `warehouse_id` |

## [`invitations`](../linear-erp/backend/modules/invitations.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `acceptInvitation` | Mutating | `full_name`, `password`, `token` |
| `validateInvitationToken` | Read-only | `token` |

## [`loyalty`](../linear-erp/backend/modules/loyalty.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `redeemReward` | Mutating | `customer_id`, `id` |
| `getLoyaltyPointsOutstanding` | Read-only | — |

## [`memberships`](../linear-erp/backend/modules/memberships.md) (7)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `activateMembership` | Mutating | `id` |
| `suspendMembership` | Mutating | `id`, `reason` |
| `quoteMembership` | Read-only | `customer_id`, `id`, `membership_tier_id` |
| `sellMembership` | Mutating | `customer_id`, `idempotency_key`, `member_number`, `membership_tier_id`, `starts_on` |
| `renewMembership` | Mutating | `id`, `idempotency_key`, `membership_tier_id`, `starts_on` |
| `getMembershipPeriods` | Read-only | `id` |
| `moveMembersUp` | Mutating | — |

## [`payroll`](../linear-erp/backend/modules/payroll.md) (33)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `processPayroll` | Mutating | `company_id`, `employee_ids`, `pay_date`, `period_end`, `period_start`, `run_number`, `run_type`, `tenant_id` |
| `getMyPayslips` | Read-only | `year` |
| `getPayrollYearSummary` | Read-only | `year` |
| `getPayrollRegister` | Read-only | `payroll_run_id`, `period_from`, `period_to` |
| `submitPayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `approvePayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `cancelPayrollRun` | Mutating | `company_id`, `payroll_run_id`, `tenant_id` |
| `payPayrollRun` | Mutating | `company_id`, `payment_account_id`, `payment_date`, `payment_id`, `payment_method`, `payroll_run_id`, `payslip_ids`, `reference`, `tenant_id` |
| `markPayslipPaymentFailed` | Mutating | `payslip_id`, `reason`, `return_date`, `return_id` |
| `changePayrollBookingDate` | Mutating | `accrual_date`, `company_id`, `payroll_run_id`, `tenant_id` |
| `remitPayrollLiability` | Mutating | `amount`, `liability`, `payment_account_id`, `payment_date`, `reference`, `remittance_id` |
| `reversePayrollRun` | Mutating | `company_id`, `payroll_run_id`, `reason`, `reversal_date`, `tenant_id` |
| `getPayrollBankFile` | Read-only | `company_id`, `payment_id`, `payroll_run_id`, `tenant_id` |
| `approvePayrollPayItems` | Mutating | `id`, `ids` |
| `cancelPayrollPayItem` | Mutating | `id`, `reason` |
| `importPayrollPayItems` | Mutating | `import_id`, `rows` |
| `getPaidHours` | Read-only | `timesheet_id`, `work_date` |
| `correctPaidHours` | Mutating | `hours`, `reason`, `timesheet_id`, `work_date` |
| `approveEmployeeLoan` | Mutating | `id`, `reason` |
| `rejectEmployeeLoan` | Mutating | `id`, `reason` |
| `cancelEmployeeLoan` | Mutating | `id`, `reason` |
| `rescheduleEmployeeLoan` | Mutating | `id`, `installment_amount`, `next_deduction_date` |
| `payOutEmployeeLoan` | Mutating | `id`, `payment_account_id`, `payment_date`, `payment_method`, `reference` |
| `recordEmployeeLoanRepayment` | Mutating | `amount`, `id`, `payment_account_id`, `payment_date`, `payment_method`, `reference`, `repayment_id` |
| `writeOffEmployeeLoan` | Mutating | `id`, `reason` |
| `reverseEmployeeLoanEntry` | Mutating | `entry_id`, `reason` |
| `getFinalSettlement` | Read-only | `employee_id`, `id`, `reason` |
| `prepareFinalSettlement` | Mutating | `employee_id`, `lines`, `notes` |
| `approveFinalSettlement` | Mutating | `employee_id`, `id`, `reason` |
| `cancelFinalSettlement` | Mutating | `employee_id`, `id`, `reason` |
| `getMyLoans` | Read-only | — |
| `requestMyLoan` | Mutating | `first_deduction_date`, `installment_amount`, `kind`, `principal`, `reason`, `request_id` |
| `withdrawMyLoanRequest` | Mutating | `id`, `reason` |

## [`performance`](../linear-erp/backend/modules/performance.md) (6)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `submitPerformanceReview` | Mutating | `id` |
| `approvePerformanceReview` | Mutating | `id` |
| `rejectPerformanceReview` | Mutating | `id`, `reason` |
| `acknowledgePerformanceReview` | Mutating | `id` |
| `getMyReviews` | Read-only | — |
| `getPerformanceReviewActor` | Read-only | — |

## [`platformadmin`](../linear-erp/backend/modules/platformadmin.md) (12)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getSystemHealth` | Read-only | — |
| `getPlatformMetricsSummary` | Read-only | — |
| `getPlatformTenants` | Read-only | — |
| `getPlatformAuditLogs` | Read-only | `actions`, `before`, `before_id`, `limit`, `since` |
| `getPlatformAccessRows` | Read-only | `entity`, `limit` |
| `platformDeleteTenant` | Mutating | `confirmation_name`, `tenant_id` |
| `platformSetTenantActive` | Mutating | `active`, `tenant_id` |
| `platformRunJob` | Mutating | `job` |
| `getPlatformDeletedWorkspaces` | Read-only | — |
| `getPlatformDeletedWorkspaceContents` | Read-only | `tenant_id` |
| `platformRestoreTenant` | Mutating | `tenant_id` |
| `platformHoldWorkspaceErasure` | Mutating | `hold`, `reason`, `tenant_id` |

## [`pos`](../linear-erp/backend/modules/pos.md) (43)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getPosInitData` | Read-only | `brand_id`, `category_id`, `company_id`, `mode`, `page`, `register_id`, `search`, `size`, `tenant_id` |
| `getPosTerminalConfig` | Read-only | `register_id` |
| `savePosTerminalConfig` | Mutating | `cart_settings`, `display_settings`, `favorite_categories`, `favorite_products`, `keyboard_shortcuts`, `payment_settings`, `register_id` |
| `getProductVariants` | Read-only | `company_id`, `product_id`, `register_id`, `tenant_id` |
| `resolvePosRegisterContext` | Read-only | `company_id`, `register_id`, `tenant_id` |
| `getPosUsers` | Read-only | `company_id`, `page`, `size`, `tenant_id` |
| `adjustRegisterCash` | Mutating | `amount`, `approval_token`, `idempotency_key`, `movement_type`, `notes`, `reason`, `register_id`, `session_id` |
| `getSessions` | Read-only | `cashier_id`, `company_id`, `page`, `register_id`, `size`, `status`, `tenant_id` |
| `recordPosProductClick` | Mutating | `company_id`, `product_id`, `tenant_id` |
| `openPosSession` | Mutating | `approval_token`, `cashier_id`, `opening_balance`, `register_id`, `session_data` |
| `sessionOperations` | Mutating | — |
| `evaluateOverringPolicy` | Read-only | `amount`, `cashier_role`, `operation` |
| `evaluateDiscountApproval` | Read-only | `discount_pct`, `role`, `sale_total` |
| `evaluatePosReturnPolicy` | Read-only | `item_count`, `reason`, `return_value`, `sale_age_days` |
| `evaluatePosCheckoutValidate` | Read-only | `amount_received`, `cart_total`, `channel`, `customer_id`, `item_count`, `payment_amounts`, `payment_method` |
| `evaluatePosSessionOpenPolicy` | Read-only | `cashier_id`, `cashier_role`, `opening_float`, `register_id` |
| `evaluatePosSessionClosePolicy` | Read-only | `counted_cash`, `expected_cash`, `forced`, `recount_confirmed`, `session_id` |
| `requestPosRemoteApproval` | Mutating | `approval_action`, `approval_amount`, `approval_discount_pct`, `approval_resource_id`, `metadata` |
| `decidePosRemoteApproval` | Mutating | `approval_action`, `approval_amount`, `approval_resource_id`, `approver_name`, `decision`, `id`, `reason` |
| `claimPosRemoteApproval` | Mutating | `cancel`, `id` |
| `getPosFeatureSwitches` | Read-only | — |
| `setPosFeatureSwitches` | Mutating | `customer_display`, `discounts`, `gift_cards`, `hospitality_mode`, `returns`, `salesperson` |
| `fireKitchenTicket` | Mutating | `course`, `fired_by_name`, `guest_count`, `items`, `notes`, `order_type`, `register_id`, `sale_id`, `session_id`, `station` (+2) |
| `updateKitchenTicketStatus` | Mutating | `complete`, `status`, `ticket_id` |
| `bumpKitchenTicket` | Mutating | `complete`, `status`, `ticket_id` |
| `recallKitchenTicket` | Mutating | `complete`, `status`, `ticket_id` |
| `getActiveKitchenTickets` | Read-only | `include_served`, `register_id`, `station`, `table_layout_id` |
| `listTableChecks` | Read-only | — |
| `splitCheckBySeat` | Read-only | `currency`, `items`, `mode`, `prices_include_tax`, `seats` |
| `settleKitchenTickets` | Mutating | `mark_served`, `sale_id`, `table_label`, `table_layout_id`, `ticket_ids` |
| `printToShopPrinter` | Mutating | `data`, `host`, `port` |
| `getOnlineOrderPage` | Read-only | — |
| `saveOnlineOrderPage` | Mutating | `category_ids`, `delivery`, `delivery_product_id`, `hours`, `link`, `message`, `min_order`, `open`, `payment`, `prep_minutes` (+4) |
| `replaceOnlineOrderLink` | Mutating | — |
| `listOnlineOrders` | Read-only | `register_id` |
| `acceptOnlineOrder` | Mutating | `minutes`, `order_id`, `register_id`, `session_id` |
| `declineOnlineOrder` | Mutating | `order_id`, `reason`, `register_id`, `session_id` |
| `markOnlineOrderReady` | Mutating | `order_id`, `register_id`, `session_id` |
| `refundOnlineOrder` | Mutating | `order_id`, `register_id`, `session_id` |
| `listOnlineOrderMessages` | Read-only | `order_id`, `register_id` |
| `getOnlineOrderPushConfig` | Read-only | `endpoint` |
| `subscribeOnlineOrderPush` | Mutating | `auth`, `endpoint`, `p256dh`, `register_id`, `user_agent` |
| `unsubscribeOnlineOrderPush` | Mutating | `endpoint` |

## [`promotions`](../linear-erp/backend/modules/promotions.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `launchPromotion` | Mutating | `id` |
| `pausePromotion` | Mutating | `id` |
| `resumePromotion` | Mutating | `id` |
| `expirePromotion` | Mutating | `id` |
| `cancelPromotion` | Mutating | `id` |

## [`purchasing`](../linear-erp/backend/modules/purchasing.md) (10)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `approvePurchaseOrder` | Mutating | `action`, `comments`, `purchase_order_id` |
| `awardRfq` | Mutating | `quotation_id`, `rfq_id` |
| `getPurchaseOrderMetrics` | Read-only | — |
| `getPurchaseOrderApproveOutcomes` | Read-only | `purchase_order_ids` |
| `emailPurchaseOrder` | Mutating | `purchase_order_id`, `to` |
| `getPurchaseOrderPdf` | Read-only | `purchase_order_id` |
| `getReorderPlan` | Read-only | — |
| `draftReorderOrders` | Mutating | `lines`, `request_id` |
| `orderPurchaseRequest` | Mutating | `lines`, `purchase_request_id` |
| `decidePurchaseRequest` | Mutating | `action`, `purchase_request_id`, `reason` |

## [`receiving`](../linear-erp/backend/modules/receiving.md) (4)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `receivePurchaseOrder` | Mutating | `lines`, `notes`, `purchase_order_id`, `receipt_id`, `received_date`, `warehouse_id` |
| `quickReceive` | Mutating | `lines`, `notes`, `receipt_id`, `received_date`, `reference`, `register_id`, `supplier_id`, `warehouse_id` |
| `returnToSupplier` | Mutating | `lines`, `reason`, `receipt_id`, `replace`, `return_id`, `returned_date` |
| `billPurchaseOrder` | Mutating | `due_at`, `invoice_date`, `purchase_order_id`, `supplier_invoice_ref`, `total` |

## [`recruitment`](../linear-erp/backend/modules/recruitment.md) (1)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `hireApplicant` | Mutating | `hire_date`, `id` |

## [`reports`](../linear-erp/backend/modules/reports.md) (25)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getTrialBalance` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getBalanceSheet` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getProfitLoss` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getProfitLossByCostCenter` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getConsolidatedStatements` | Read-only | `company_ids`, `date_from`, `date_to`, `rates` |
| `getCashFlow` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getCashForecast` | Read-only | `collection_slip_days`, `company_id`, `overdue_collection_percent`, `tenant_id`, `weeks` |
| `getCollectionsWorklist` | Read-only | `company_id`, `limit`, `policy`, `tenant_id` |
| `getBillMatching` | Read-only | `company_id`, `limit`, `only_exceptions`, `tenant_id`, `tolerance` |
| `getVendorScorecards` | Read-only | `company_id`, `days`, `limit`, `tenant_id` |
| `getLedgerAnomalies` | Read-only | `company_id`, `days`, `limit`, `tenant_id` |
| `getOrderPromising` | Read-only | `company_id`, `limit`, `tenant_id` |
| `getARAgingReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getAPAgingReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getInventoryValuation` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getTransactionReport` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `getBudgetVsActual` | Read-only | `company_id`, `date_from`, `date_to`, `fiscal_year`, `tenant_id` |
| `getTaxSummary` | Read-only | `company_id`, `date_from`, `date_to`, `tenant_id` |
| `generateTaxReport` | Mutating | `due_date`, `period_end`, `period_start`, `report_type` |
| `listReportSchedules` | Read-only | — |
| `listReportScheduleRuns` | Read-only | `id` |
| `saveReportSchedule` | Mutating | `active`, `frequency`, `id`, `month_day`, `name`, `new`, `period`, `recipients`, `report`, `time` (+2) |
| `setReportScheduleActive` | Mutating | `active`, `id` |
| `deleteReportSchedule` | Mutating | `id` |
| `sendReportSchedule` | Mutating | `id`, `request_id` |

## [`reservations`](../linear-erp/backend/modules/reservations.md) (9)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `confirmReservation` | Mutating | `id` |
| `cancelReservation` | Mutating | `id`, `reason` |
| `markReservationNoShow` | Mutating | `id` |
| `listReservationMessages` | Read-only | `id` |
| `getReservationDeposit` | Read-only | `id` |
| `takeReservationDeposit` | Mutating | `id`, `idempotency_key`, `payment_method`, `register_id`, `session_id` |
| `settleReservationDeposit` | Mutating | `id`, `idempotency_key`, `outcome`, `payment_method`, `reason`, `register_id`, `session_id` |
| `waiveReservationDeposit` | Mutating | `id`, `reason` |
| `undoReservationDeposit` | Mutating | `id`, `idempotency_key`, `reason`, `register_id`, `session_id` |

## [`returns`](../linear-erp/backend/modules/returns.md) (2)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `validateReturn` | Read-only | `approval_token`, `company_id`, `items`, `reason`, `restocking_fee_percent`, `return_window_days`, `sale_id`, `tenant_id` |
| `getReturnMetrics` | Read-only | `from` |

## [`rma`](../linear-erp/backend/modules/rma.md) (10)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `submitRmaRequest` | Mutating | `id` |
| `approveRmaRequest` | Mutating | `id` |
| `rejectRmaRequest` | Mutating | `id`, `reason` |
| `getRmaSource` | Read-only | `id`, `invoice_id`, `sale_id` |
| `createRmaFromDocument` | Mutating | `description`, `id`, `invoice_id`, `lines`, `priority`, `reason`, `sale_id` |
| `linkRmaDocument` | Mutating | `id`, `invoice_id`, `sale_id` |
| `receiveRmaRequest` | Mutating | `id`, `lines` |
| `settleRmaRequest` | Mutating | `approval_token`, `card_refund_confirmed`, `card_refund_reference`, `cash_refund_approval_token`, `id`, `outcome`, `payment_account_id`, `reference`, `refund_method`, `register_id` (+3) |
| `closeRmaRequest` | Mutating | `id`, `reason` |
| `reopenRmaRequest` | Mutating | `id`, `reason` |

## [`sales`](../linear-erp/backend/modules/sales.md) (61)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getSaleTaxRates` | Read-only | — |
| `listSalespeople` | Read-only | — |
| `getShopSetupStatus` | Read-only | — |
| `checkSaleApproval` | Read-only | `amount_received`, `amount_to_account`, `applied_promotions`, `cart_tab_id`, `cashier_name`, `change_given`, `company_id`, `coupon_code`, `coupon_discount`, `currency` (+32) |
| `processSaleTransaction` | Mutating | — |
| `processVoidTransaction` | Mutating | — |
| `settleCustomerDue` | Mutating | — |
| `getRecentSales` | Read-only | `company_id`, `limit`, `page`, `size` |
| `processReturn` | Mutating | `approval_token`, `card_refund_confirmed`, `card_refund_reference`, `cash_refund_approval_token`, `correlation_id`, `exchange_credit`, `idempotency_key`, `items`, `notes`, `queued_at` (+8) |
| `resolveOfflineReturn` | Mutating | `action`, `amount`, `approval_token`, `idempotency_key`, `reason`, `register_id`, `sale_id`, `session_id` |
| `refundExchangeCredit` | Mutating | `approval_token`, `cash_refund_approval_token`, `refund_method`, `register_id`, `return_id`, `session_id` |
| `getSaleExchangeCredit` | Read-only | `sale_id` |
| `discardOfflineSale` | Mutating | `amount`, `approval_token`, `idempotency_key`, `reason`, `register_id`, `session_id` |
| `resolvePrice` | Read-only | `active_price_list_id`, `allowed_price_list_ids`, `channel`, `company_id`, `customer_group_id`, `customer_id`, `default_price_list_id`, `price_list_filter_mode`, `price_list_id`, `product_id` (+4) |
| `resolveBulkPrices` | Read-only | `active_price_list_id`, `channel`, `company_id`, `customer_group_id`, `customer_id`, `default_price_list_id`, `items`, `region`, `tenant_id` |
| `applyPromotions` | Read-only | `channel`, `company_id`, `coupons`, `customer_id`, `items`, `tenant_id`, `total` |
| `calculateLoyaltyPoints` | Read-only | `amount`, `channel`, `company_id`, `customer_id`, `tenant_id` |
| `listPendingRefunds` | Read-only | `page`, `size` |
| `markPendingRefundManual` | Mutating | `note`, `payment_id`, `reference` |
| `listPendingSaleJournals` | Read-only | `limit`, `offset`, `status` |
| `retryPendingSaleJournals` | Mutating | `limit` |
| `depositStoreCredit` | Mutating | `amount`, `company_id`, `customer_id`, `idempotency_key`, `notes`, `payment_method`, `reference`, `register_id`, `session_id` |
| `getOrderDeposits` | Read-only | `quotation_id`, `sales_order_id` |
| `takeOrderDeposit` | Mutating | `amount`, `idempotency_key`, `notes`, `paid_on`, `payment_account_id`, `payment_method`, `quotation_id`, `reference`, `register_id`, `sales_order_id` (+1) |
| `refundOrderDeposit` | Mutating | `amount`, `approval_token`, `date`, `deposit_id`, `idempotency_key`, `payment_account_id`, `payment_method`, `quotation_id`, `reason`, `reference` (+3) |
| `keepOrderDeposit` | Mutating | `account_id`, `amount`, `date`, `deposit_id`, `idempotency_key`, `quotation_id`, `reason`, `sales_order_id` |
| `applyOrderDeposits` | Mutating | `quotation_id`, `sales_order_id` |
| `returnKeptDeposit` | Mutating | `quotation_id`, `reason`, `sales_order_id`, `use_id` |
| `findTillOrders` | Read-only | `customer_id`, `layaways`, `query`, `register_id` |
| `getTillOrder` | Read-only | `quotation_id`, `register_id`, `sales_order_id` |
| `quoteLayaway` | Read-only | `customer_id`, `lines`, `register_id`, `session_id` |
| `createLayaway` | Mutating | `amount`, `collect_by`, `customer_id`, `idempotency_key`, `lines`, `notes`, `payment_method`, `reference`, `register_id`, `session_id` (+1) |
| `collectLayaway` | Mutating | `register_id`, `sales_order_id`, `session_id`, `units`, `verified_age` |
| `cancelLayaway` | Mutating | `approval_token`, `idempotency_key`, `payment_method`, `reason`, `reference`, `register_id`, `sales_order_id`, `session_id` |
| `changeLayawayDate` | Mutating | `collect_by`, `sales_order_id` |
| `convertQuotation` | Mutating | `quotation_id` |
| `invoiceSalesOrder` | Mutating | `lines`, `sales_order_id`, `warehouse_id` |
| `getSalesOrderFulfilment` | Read-only | `sales_order_id`, `warehouse_id` |
| `getSalesDeliveryParts` | Read-only | `delivery_id` |
| `createSalesDelivery` | Mutating | `carrier`, `delivery_zone`, `dispatch_now`, `id`, `lines`, `notes`, `sales_order_id`, `ship_to`, `tracking_number`, `warehouse_id` |
| `updateSalesDelivery` | Mutating | `carrier`, `delivery_id`, `delivery_zone`, `lines`, `notes`, `ship_to`, `tracking_number`, `warehouse_id` |
| `dispatchSalesDelivery` | Mutating | `delivery_id` |
| `confirmSalesDelivery` | Mutating | `delivery_id`, `received_by` |
| `cancelSalesDelivery` | Mutating | `delivery_id`, `reason` |
| `previewCreditNote` | Mutating | `draft`, `invoice_id`, `lines`, `reason` |
| `issueCreditNote` | Mutating | `draft`, `invoice_id`, `lines`, `reason` |
| `getSaleReceipt` | Read-only | `language`, `sale_id` |
| `printSaleReceipt` | Mutating | `language`, `sale_id` |
| `emailSaleReceipt` | Mutating | `language`, `sale_id`, `to` |
| `emailSalesDocument` | Mutating | `document`, `id`, `period_from`, `period_to`, `to` |
| `getCustomerStatement` | Read-only | `customer_id`, `from`, `to` |
| `getSalesDocumentPdf` | Read-only | `document`, `id`, `period_from`, `period_to` |
| `createDocumentLink` | Mutating | `document`, `id`, `period_from`, `period_to` |
| `listDocumentLinks` | Read-only | `document`, `id`, `period_from`, `period_to` |
| `revokeDocumentLink` | Mutating | `link_id` |
| `getInvoiceEmail` | Read-only | `invoice_id` |
| `getInvoiceQr` | Read-only | `invoice_id` |
| `makeInvoiceRecurring` | Mutating | `auto_email`, `auto_issue`, `end_date`, `frequency`, `invoice_id`, `name`, `next_date` |
| `previewReceiptTemplate` | Read-only | `language`, `template_id` |
| `getSalesOrderMetrics` | Read-only | — |
| `getQuotationMetrics` | Read-only | — |

## [`scheduling`](../linear-erp/backend/modules/scheduling.md) (6)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `publishSchedule` | Mutating | `id` |
| `cancelSchedule` | Mutating | `id` |
| `cancelShift` | Mutating | `id` |
| `getMyShifts` | Read-only | `from`, `to` |
| `checkSchedule` | Read-only | `id`, `rules` |
| `findShiftCover` | Read-only | `limit`, `role`, `rules`, `schedule_id`, `shift_end`, `shift_id`, `shift_start` |

## [`subscriptions`](../linear-erp/backend/modules/subscriptions.md) (4)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `activateSubscription` | Mutating | `id` |
| `pauseSubscription` | Mutating | `id` |
| `resumeSubscription` | Mutating | `id` |
| `cancelSubscription` | Mutating | `id`, `reason` |

## [`support`](../linear-erp/backend/modules/support.md) (3)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `escalateSupportCase` | Mutating | `id` |
| `resolveSupportCase` | Mutating | `id`, `resolution` |
| `closeSupportCase` | Mutating | `id`, `resolution` |

## [`system`](../linear-erp/backend/modules/system.md) (45)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `checkTenantHostAvailability` | Read-only | `host` |
| `createPrivacyRequest` | Mutating | `kind`, `note`, `person_id`, `person_kind`, `received_on` |
| `decideApprovalRequest` | Mutating | `approval_id`, `decision`, `reason` |
| `decidePrivacyRequest` | Mutating | `decision`, `id`, `reason` |
| `deleteTenantSsoConfig` | Mutating | — |
| `deleteTenantWorkspace` | Mutating | `confirmation_name` |
| `documentLocking` | Mutating | `action`, `document_id`, `document_type`, `ttl_minutes` |
| `endApprovalStandIn` | Mutating | `id` |
| `getCompanyMail` | Read-only | — |
| `getCompanyText` | Read-only | — |
| `getModuleSettings` | Read-only | `category` |
| `getMyApprovalRequests` | Read-only | `record_type`, `status` |
| `getOnlinePayments` | Read-only | — |
| `getPendingApprovals` | Read-only | `record_ids`, `record_type` |
| `getPlatformIntegrationStatus` | Read-only | — |
| `getPrivacyCopyLink` | Mutating | `id` |
| `getPrivacyRequest` | Read-only | `id` |
| `getPrivacySettings` | Read-only | — |
| `getTenantSsoConfig` | Read-only | — |
| `getTenantWorkspacePolicies` | Read-only | — |
| `getWorkspaceExportLink` | Mutating | `id` |
| `getWorkspaceSignInRules` | Read-only | — |
| `getWorkspaceUsage` | Read-only | — |
| `listApprovalStandIns` | Read-only | — |
| `listCustomFields` | Read-only | `entity`, `include_retired` |
| `listPrivacyRequests` | Read-only | `offset`, `status` |
| `listWorkspaceExports` | Read-only | — |
| `orderCustomFields` | Mutating | `entity`, `ids` |
| `provisionNewTenant` | Mutating | `country`, `currency`, `enabled_modules`, `host`, `industry`, `owner_email`, `owner_pos_pin`, `phone`, `prices_include_tax`, `sales_tax_rate` (+2) |
| `publicRegisterCustomer` | Mutating | `company_id`, `email`, `full_name`, `password`, `phone`, `turnstile_token` |
| `removeCompanyMail` | Mutating | — |
| `removeCompanyText` | Mutating | — |
| `removeOnlinePayments` | Mutating | — |
| `requestWorkspaceExport` | Mutating | — |
| `retireCustomField` | Mutating | `id`, `retired` |
| `saveApprovalStandIn` | Mutating | `approver_id`, `ends_on`, `id`, `record_types`, `stand_in_id`, `starts_on` |
| `saveCompanyMail` | Mutating | `campaign_per_day`, `from_address`, `host`, `password`, `port`, `username` |
| `saveCompanyText` | Mutating | `account_sid`, `auth_token`, `order_texts`, `per_day`, `sender`, `test_to` |
| `saveCustomField` | Mutating | `all_companies`, `entity`, `help`, `id`, `in_list`, `label`, `options`, `required`, `type` |
| `saveModuleSettings` | Mutating | `category`, `values` |
| `saveOnlinePayments` | Mutating | `live`, `pay_invoices`, `pay_orders`, `provider`, `secret_key`, `webhook_secret` |
| `savePrivacySettings` | Mutating | `answer_days`, `customer_name`, `employee_name`, `keep_names_years` |
| `updateTenantSsoConfig` | Mutating | `client_id`, `client_secret`, `domain_allowlist`, `enabled`, `issuer`, `provider_label`, `trust_provider_email` |
| `updateTenantWorkspacePolicies` | Mutating | `audit_retention_days`, `mfa_enforcement` |
| `updateWorkspaceSignInRules` | Mutating | `allowed_methods`, `max_session_hours` |

## [`ticketing`](../linear-erp/backend/modules/ticketing.md) (3)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `issueTicket` | Mutating | — |
| `redeemTicket` | Mutating | `id` |
| `voidTicket` | Mutating | `id`, `reason` |

## [`tickets`](../linear-erp/backend/modules/tickets.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `escalateTicket` | Mutating | `id` |
| `resolveTicket` | Mutating | `id`, `resolution` |
| `closeTicket` | Mutating | `id`, `resolution` |
| `getTicketReplyTarget` | Read-only | `ticket_id` |
| `resendTicketReply` | Mutating | `id` |

## [`timesheets`](../linear-erp/backend/modules/timesheets.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `getPendingTimesheetApprovalIds` | Read-only | — |
| `submitTimesheet` | Mutating | `id` |
| `approveTimesheet` | Mutating | `id` |
| `rejectTimesheet` | Mutating | `id`, `reason` |
| `reopenTimesheet` | Mutating | `id`, `reason` |

## [`tips`](../linear-erp/backend/modules/tips.md) (1)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `payoutTips` | Mutating | `employee_id`, `idempotency_key`, `method`, `notes`, `register_id`, `session_id`, `up_to` |

## [`training`](../linear-erp/backend/modules/training.md) (5)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `startTrainingEnrollment` | Mutating | `id` |
| `completeTrainingEnrollment` | Mutating | `completed_at`, `id`, `score` |
| `cancelTrainingEnrollment` | Mutating | `id` |
| `getMyTraining` | Read-only | `offset` |
| `startMyTrainingEnrollment` | Mutating | `id` |

## [`vendors`](../linear-erp/backend/modules/vendors.md) (3)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `activateVendor` | Mutating | `id` |
| `suspendVendor` | Mutating | `id` |
| `getSupplierPrices` | Read-only | `currency`, `date`, `items` |

## [`webhooks`](../linear-erp/backend/modules/webhooks.md) (8)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `registerWebhook` | Mutating | `company_id`, `events`, `name`, `secret`, `tenant_id`, `url` |
| `listWebhooks` | Read-only | `company_id`, `page`, `query`, `size`, `sort`, `tenant_id`, `webhook_id` |
| `updateWebhook` | Mutating | `events`, `name`, `secret`, `status`, `url`, `webhook_id` |
| `deleteWebhook` | Mutating | `webhook_id` |
| `getWebhookLogs` | Read-only | `log_id`, `outcome`, `page`, `query`, `size`, `sort`, `summary`, `webhook_id` |
| `listDeadLetterLogs` | Read-only | `company_id`, `page`, `size`, `tenant_id` |
| `retryDeadLetter` | Mutating | `log_id` |
| `sendTestWebhook` | Mutating | `event`, `webhook_id` |

## [`workflow`](../linear-erp/backend/modules/workflow.md) (3)

| Function | Access | Input Parameters |
| --- | --- | --- |
| `executeWorkflow` | Mutating | — |
| `getWorkflowSettingsInfo` | Read-only | — |
| `setWorkflowRuleSwitches` | Mutating | `loyalty_rules`, `pricing_rules`, `promotion_rules` |
