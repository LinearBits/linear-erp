---
sidebar_position: 2
---

# Entities & Schema Reference

Linear ERP exposes **200 declared entities** (**67 read-only**, **133 read/write**) under `/api/v1/entities/<Entity>`. Filter and sort parameters are strictly validated against the allowlists below (plus tenant custom fields `custom_fields.<key>`).

## Suite: `kernel` (19 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `approvalchain` | Read / Write | 13 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `record_type`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `approvalworkflow` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `auditlog` | Read-only | 48 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id`, `entity_type`, `entity_id`, `entity_name`, `action`, `severity` | `id`, `name`, `created_at`, `updated_at` |
| `company` | Read / Write | 36 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `companysettings` | Read-only | 13 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `key` | `id`, `name`, `created_at`, `updated_at` |
| `entityrevisions` | Read-only | 14 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `idempotencyrecord` | Read-only | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `module` | Read-only | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `code`, `is_active`, `is_core` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `notification` | Read / Write | 38 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `auth_user_id`, `is_read`, `priority`, `type`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `role` | Read / Write | 33 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_system_role` | `id`, `name`, `created_at`, `updated_at` |
| `rolepermission` | Read-only | 7 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `roletemplate` | Read-only | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `systemsetting` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category`, `setting_key`, `key` | `id`, `name`, `created_at`, `updated_at` |
| `tenant` | Read-only | 31 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `tenantmodule` | Read-only | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `module_code`, `module_id` | `id`, `name`, `created_at`, `updated_at` |
| `user` | Read-only | 73 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email` | `id`, `name`, `created_at`, `updated_at`, `full_name` |
| `userpreference` | Read-only | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id` | `id`, `name`, `created_at`, `updated_at` |
| `userrole` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `member_id`, `is_active`, `role_id`, `role_type`, `role_name`, `base_role_type` | `id`, `name`, `created_at`, `updated_at` |
| `usersession` | Read-only | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `user_id`, `is_active` | `id`, `name`, `created_at`, `updated_at` |

## Suite: `commerce` (44 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `b2bcontract` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `tier_id`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `end_date` |
| `b2btier` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `brand` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `cashierledger` | Read-only | 34 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `cashier_id`, `session_id`, `transaction_date` | `id`, `name`, `created_at`, `updated_at`, `transaction_date` |
| `cashiersession` | Read-only | 40 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id`, `opened_at`, `closed_at` | `id`, `name`, `created_at`, `updated_at`, `opened_at`, `closed_at`, `timestamp` |
| `cashmovement` | Read-only | 30 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `timestamp`, `transaction_date` |
| `cashtransactionreason` | Read / Write | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `category` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `parent_id` | `id`, `name`, `created_at`, `updated_at` |
| `coupon` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `code` | `id`, `name`, `created_at`, `updated_at`, `code` |
| `couponredemption` | Read-only | 11 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `endofdaysnapshot` | Read-only | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `session_id`, `snapshot_date` | `id`, `name`, `created_at`, `updated_at`, `snapshot_date` |
| `giftcard` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `card_number` | `id`, `name`, `created_at`, `updated_at`, `issued_date` |
| `giftcardtransaction` | Read-only | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `gift_card_id` | `id`, `name`, `created_at`, `updated_at` |
| `loyaltyaccount` | Read / Write | 24 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `total_points` |
| `loyaltyledger` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `loyaltyprogram` | Read / Write | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `loyaltyreward` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `package` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `parkedorder` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id` | `id`, `name`, `created_at`, `updated_at` |
| `poskitchenticket` | Read-only | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `register_id`, `session_id`, `table_layout_id`, `station`, `course` | `id`, `name`, `created_at`, `updated_at`, `fired_at` |
| `poskitchenticketitem` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_id`, `seat_number`, `course` | `id`, `name`, `created_at`, `updated_at` |
| `posmodifiergroup` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `posmodifieroption` | Read / Write | 13 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `group_id`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `display_order` |
| `posterminalconfig` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `employee_id`, `register_id` | `id`, `name`, `created_at`, `updated_at` |
| `pricehistory` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id` | `id`, `name`, `created_at`, `updated_at` |
| `pricelist` | Read / Write | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `priority` |
| `product` | Read / Write | 76 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `supplier_id`, `track_inventory`, `category_id`, `sku`, `barcode`, `scale_number`, `product_type`, `available_in_pos`, `tax_category` | `id`, `name`, `created_at`, `updated_at` |
| `productattribute` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `attribute_name` |
| `productvariant` | Read / Write | 48 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `barcode`, `is_active`, `scale_number`, `sku`, `tax_category` | `id`, `name`, `created_at`, `updated_at` |
| `promotion` | Read / Write | 39 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `promotion_type`, `applies_to`, `starts_at`, `ends_at` | `id`, `name`, `created_at`, `updated_at`, `priority`, `starts_at`, `ends_at` |
| `quotation` | Read / Write | 31 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sales_rep_id` | `id`, `name`, `created_at`, `updated_at`, `valid_until` |
| `receipt` | Read-only | 35 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `receipt_type` | `id`, `name`, `created_at`, `updated_at`, `issued_at` |
| `receipttemplate` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `recurringinvoice` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `source_invoice_id` | `id`, `name`, `created_at`, `updated_at`, `next_date` |
| `register` | Read / Write | 39 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `return` | Read-only | 39 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sale_id`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `return_date` |
| `rmaitem` | Read / Write | 30 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `rma_request_id`, `product_id` | `id`, `name`, `created_at`, `updated_at` |
| `rmarequest` | Read / Write | 51 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sale_id`, `invoice_id` | `id`, `name`, `created_at`, `updated_at` |
| `sale` | Read-only | 44 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `register_id`, `cashier_id`, `sales_rep_id`, `sale_date`, `idempotency_key`, `invoice_number`, `session_id` | `id`, `name`, `created_at`, `updated_at`, `sale_date` |
| `saleitem` | Read-only | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `product_id`, `product_variant_id` | `id`, `name`, `created_at`, `updated_at` |
| `salepromotionclaim` | Read-only | 10 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sale_id`, `promotion_id`, `customer_id`, `released` | `id`, `name`, `created_at`, `updated_at` |
| `salesdelivery` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `sales_order_id`, `customer_id`, `warehouse_id`, `delivery_zone` | `id`, `name`, `created_at`, `updated_at`, `dispatched_at`, `delivery_number` |
| `salesorder` | Read / Write | 48 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `sales_rep_id`, `quotation_id`, `has_backorder`, `payment_status`, `delivery_zone` | `id`, `name`, `created_at`, `updated_at`, `order_date` |
| `unitofmeasure` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `uom_type`, `is_base_unit` | `id`, `name`, `created_at`, `updated_at` |

## Suite: `supply` (24 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `batch` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expiry_date`, `product_id`, `quantity`, `batch_number` | `id`, `name`, `created_at`, `updated_at`, `expiry_date` |
| `forecastmodel` | Read / Write | 36 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `forecastprediction` | Read-only | 29 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `goodsreceipt` | Read-only | 40 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `purchase_order_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `received_at`, `receipt_date` |
| `landedcost` | Read-only | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `goods_receipt_id` | `id`, `name`, `created_at`, `updated_at` |
| `productwarehousesetting` | Read / Write | 13 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `product_variant_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `bin_location`, `warehouse_id`, `product_id` |
| `purchaseorder` | Read / Write | 35 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `supplier_id`, `expected_at` | `id`, `name`, `created_at`, `updated_at`, `issued_at`, `expected_at`, `received_at` |
| `purchaseorderitem` | Read / Write | 24 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `purchase_order_id` | `id`, `name`, `created_at`, `updated_at` |
| `purchaserequest` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `warehouse_id`, `needed_by` | `id`, `name`, `created_at`, `updated_at`, `needed_by` |
| `rfq` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `serialnumber` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `serial`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `received_date` |
| `stockadjustment` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `stockcount` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `counted_at` |
| `stockcountitem` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `stock_count_id` | `id`, `name`, `created_at`, `updated_at` |
| `stocklevel` | Read-only | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `product_variant_id`, `warehouse_id` | `id`, `name`, `created_at`, `updated_at`, `warehouse_id`, `product_id`, `quantity_available` |
| `stockmovement` | Read-only | 35 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `product_id`, `warehouse_id`, `moved_at` | `id`, `name`, `created_at`, `updated_at`, `moved_at` |
| `stockreservation` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expires_at`, `transaction_id` | `id`, `name`, `created_at`, `updated_at` |
| `stocktransfer` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `transferred_at` |
| `stocktransferitem` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `stock_transfer_id` | `id`, `name`, `created_at`, `updated_at` |
| `vendor` | Read / Write | 36 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `vendorcontract` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `vendor_id`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `end_date` |
| `vendoritem` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `vendor_id`, `product_id`, `currency`, `valid_to` | `id`, `name`, `created_at`, `updated_at`, `unit_price`, `min_quantity`, `valid_from` |
| `vendorquotation` | Read / Write | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `rfq_id`, `supplier_id` | `id`, `name`, `created_at`, `updated_at` |
| `warehouse` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `warehouse_id` |

## Suite: `finance` (26 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `account` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_type`, `account_subtype`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `account_code` |
| `assetcategory` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `bankrule` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_id`, `direction`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `match_text` |
| `banksignoff` | Read-only | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `account_id`, `statement_date` | `id`, `name`, `created_at`, `updated_at`, `statement_date`, `completed_at` |
| `budget` | Read / Write | 15 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `fiscal_year` | `id`, `name`, `created_at`, `updated_at`, `fiscal_year` |
| `budgetline` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `budget_id`, `account_id` | `id`, `name`, `created_at`, `updated_at` |
| `costcenter` | Read / Write | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `code` |
| `currency` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `depreciationentry` | Read-only | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `asset_id`, `schedule_id`, `entry_date` | `id`, `name`, `created_at`, `updated_at`, `entry_date` |
| `depreciationschedule` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `asset_id` | `id`, `name`, `created_at`, `updated_at` |
| `exchangerate` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `from_currency`, `to_currency`, `effective_date` | `id`, `name`, `created_at`, `updated_at`, `effective_date`, `from_currency` |
| `expense` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `expense_date` | `id`, `name`, `created_at`, `updated_at`, `expense_date` |
| `fiscalperiod` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date` |
| `fixedasset` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `purchase_date`, `category` |
| `fundtransfer` | Read-only | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `transfer_date`, `from_account_id`, `to_account_id`, `kind` | `id`, `name`, `created_at`, `updated_at`, `transfer_date`, `transfer_number`, `amount` |
| `invoice` | Read / Write | 66 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `supplier_id`, `customer_id`, `invoice_date`, `due_at`, `invoice_number`, `invoice_type`, `sale_id`, `sales_order_id`, `sales_rep_id`, `credited_invoice_id`, `supplier_invoice_ref`, `is_opening` | `id`, `name`, `created_at`, `updated_at`, `invoice_date`, `due_at`, `paid_at` |
| `journalentry` | Read / Write | 44 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `journal_date`, `is_recurring` | `id`, `name`, `created_at`, `updated_at`, `journal_date` |
| `openingbalance` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `payment` | Read / Write | 44 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `paid_at`, `reference_id`, `reference_type`, `direction`, `payment_type`, `payment_account_id` | `id`, `name`, `created_at`, `updated_at`, `paid_at` |
| `taxentry` | Read-only | 14 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `taxpayment` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `tax_report_id`, `payment_date` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `taxreport` | Read-only | 39 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `report_type`, `period_end`, `due_date` | `id`, `name`, `created_at`, `updated_at`, `period_end`, `due_date` |
| `taxrule` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `taxzone` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `transactionledger` | Read-only | 38 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `transaction_date`, `transaction_type`, `account_id`, `journal_id`, `cost_center_id` | `id`, `name`, `created_at`, `updated_at`, `transaction_date`, `journal_id`, `debit`, `credit` |
| `withholdingtype` | Read / Write | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `applies_to`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `code` |

## Suite: `people` (43 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `attendance` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `work_date`, `clock_in_source`, `clock_out_source` | `id`, `name`, `created_at`, `updated_at`, `work_date` |
| `benefitenrollment` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `benefit_plan_id` | `id`, `name`, `created_at`, `updated_at`, `enrollment_date`, `end_date` |
| `benefitplan` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `plan_code`, `plan_type` | `id`, `name`, `created_at`, `updated_at` |
| `commissionentry` | Read / Write | 43 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `sale_id`, `invoice_id`, `commission_rule_id`, `payroll_item_id` | `id`, `name`, `created_at`, `updated_at` |
| `commissionrule` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `companyholiday` | Read / Write | 14 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `holiday_date`, `repeats_yearly` | `id`, `name`, `created_at`, `updated_at`, `holiday_date` |
| `department` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `employee` | Read / Write | 71 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email`, `department_id`, `user_id`, `employment_status`, `manager_id`, `termination_date` | `id`, `name`, `created_at`, `updated_at`, `full_name`, `termination_date` |
| `employeedocument` | Read / Write | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `doc_type`, `expires_on` | `id`, `name`, `created_at`, `updated_at`, `expires_on`, `issued_on` |
| `employeeloan` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind` | `id`, `name`, `created_at`, `updated_at`, `principal`, `outstanding`, `first_deduction_date`, `paid_out_on` |
| `employeeloanentry` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `loan_id`, `entry_type`, `payroll_run_id` | `id`, `name`, `created_at`, `updated_at`, `entry_date` |
| `employeesalarycomponent` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `salary_component_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `starts_on` |
| `employmentcontract` | Read / Write | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `contract_type`, `ends_on` | `id`, `name`, `created_at`, `updated_at`, `starts_on`, `ends_on` |
| `finalsettlement` | Read-only | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `last_day`, `leaving_as` | `id`, `name`, `created_at`, `updated_at`, `last_day`, `total_pay`, `prepared_at` |
| `finalsettlementline` | Read-only | 14 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `settlement_id` | `id`, `name`, `created_at`, `updated_at`, `sort_order` |
| `jobapplication` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `jobposting` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `leavebalance` | Read-only | 11 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `year`, `employee_id`, `leave_type_id` | `id`, `name`, `created_at`, `updated_at`, `year` |
| `leavebalanceadjustment` | Read-only | 12 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `leave_balance_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at` |
| `leaverequest` | Read-only | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `start_date`, `end_date` | `id`, `name`, `created_at`, `updated_at`, `start_date`, `end_date` |
| `leavetype` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active`, `is_paid` | `id`, `name`, `created_at`, `updated_at`, `days_per_year` |
| `payrollleaveday` | Read-only | 15 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `payroll_run_id`, `refunded_in_run_id`, `leave_day`, `reason` | `id`, `name`, `created_at`, `updated_at`, `leave_day` |
| `payrollliability` | Read-only | 7 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `liability` | `id`, `name`, `created_at`, `updated_at` |
| `payrollpaidday` | Read-only | 15 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind`, `payroll_run_id`, `payslip_id`, `leave_request_id`, `recovered_in_run_id`, `paid_day` | `id`, `name`, `created_at`, `updated_at`, `paid_day` |
| `payrollpayitem` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `kind`, `effective_date`, `paid_in_run_id`, `source_type`, `source_id` | `id`, `name`, `created_at`, `updated_at`, `effective_date`, `amount` |
| `payrollpayment` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `payroll_run_id`, `kind`, `method`, `payslip_id` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `payrollremittance` | Read-only | 12 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `liability` | `id`, `name`, `created_at`, `updated_at`, `payment_date` |
| `payrollrun` | Read-only | 30 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `run_type` | `id`, `name`, `created_at`, `updated_at`, `period_start`, `run_number` |
| `payrolltaxbracket` | Read / Write | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at`, `up_to`, `rate`, `sort_order` |
| `payslip` | Read-only | 36 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `payroll_run_id` | `id`, `name`, `created_at`, `updated_at`, `period_end` |
| `payslipline` | Read-only | 11 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `payslip_id` | `id`, `name`, `created_at`, `updated_at`, `sort_order` |
| `performancegoal` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `due_date` |
| `performancereview` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `reviewer_id` | `id`, `name`, `created_at`, `updated_at`, `review_period_start`, `review_period_end`, `review_date` |
| `project` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date` |
| `salarycomponent` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `component_type`, `calculation_type`, `is_taxable`, `is_active`, `applies_to`, `statutory_code` | `id`, `name`, `created_at`, `updated_at`, `component_type`, `amount`, `rate` |
| `schedule` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `start_date`, `end_date` |
| `shift` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `schedule_id`, `employee_id`, `shift_start`, `shift_end` | `id`, `name`, `created_at`, `updated_at`, `shift_start` |
| `timelog` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `task_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `log_date` |
| `timesheet` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id` | `id`, `name`, `created_at`, `updated_at` |
| `timesheetentry` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `timesheet_id`, `employee_id` | `id`, `name`, `created_at`, `updated_at`, `work_date` |
| `tipentry` | Read-only | 29 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `tip_date`, `voided` | `id`, `name`, `created_at`, `updated_at` |
| `trainingcourse` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `course_code`, `course_type` | `id`, `name`, `created_at`, `updated_at`, `course_code` |
| `trainingenrollment` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `employee_id`, `course_id` | `id`, `name`, `created_at`, `updated_at`, `enrolled_at`, `due_date`, `completed_at`, `expires_at` |

## Suite: `crmops` (29 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `appointment` | Read / Write | 54 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `service_id`, `staff_id`, `appointment_start`, `invoice_id`, `sale_id`, `cancellation_status` | `id`, `name`, `created_at`, `updated_at`, `appointment_start`, `appointment_end` |
| `bookingservice` | Read / Write | 22 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |
| `comment` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `customer` | Read / Write | 89 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `email`, `phone`, `barcode`, `is_active`, `tax_exempt` | `id`, `name`, `created_at`, `updated_at`, `full_name`, `account_balance` |
| `customercampaign` | Read / Write | 26 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `segment_id` | `id`, `name`, `created_at`, `updated_at`, `started_at`, `people_count` |
| `customerenquiry` | Read / Write | 31 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `owner_id`, `source`, `customer_id`, `next_step_on` | `id`, `name`, `created_at`, `updated_at`, `next_step_on`, `expected_value` |
| `customergroup` | Read / Write | 17 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `customerinteraction` | Read / Write | 33 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id` | `id`, `name`, `created_at`, `updated_at` |
| `customersegment` | Read / Write | 31 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `customer_count` |
| `customersubscription` | Read / Write | 36 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `plan_id`, `cancelled_at` | `id`, `name`, `created_at`, `updated_at` |
| `customertransaction` | Read-only | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id` | `id`, `name`, `created_at`, `updated_at`, `transaction_date` |
| `document` | Read / Write | 59 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `entity_type`, `entity_id`, `employee_id`, `is_public`, `approval_status` | `id`, `name`, `created_at`, `updated_at` |
| `documentversion` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `document_id` | `id`, `name`, `created_at`, `updated_at` |
| `event` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `eventsession` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `event_id` | `id`, `name`, `created_at`, `updated_at`, `starts_at` |
| `issuedticket` | Read-only | 31 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_type_id`, `event_id`, `customer_id`, `ticket_code`, `sale_id`, `invoice_id` | `id`, `name`, `created_at`, `updated_at` |
| `kbbookmark` | Read / Write | 7 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `document_id`, `list_id` | `id`, `name`, `created_at`, `updated_at` |
| `member` | Read / Write | 25 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `membership_tier_id`, `expires_at` | `id`, `name`, `created_at`, `updated_at`, `expires_at` |
| `membershiptier` | Read / Write | 24 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `reservation` | Read / Write | 32 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `table_layout_id`, `reservation_time`, `customer_id`, `deposit_status` | `id`, `name`, `created_at`, `updated_at`, `reservation_time` |
| `subscriptionplan` | Read / Write | 27 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `supportarticle` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |
| `supportcase` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `assigned_to_id`, `priority` | `id`, `name`, `created_at`, `updated_at` |
| `tablelayout` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `task` | Read / Write | 48 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `linked_entity_type`, `linked_entity_id`, `parent_task_id`, `assigned_to` | `id`, `name`, `created_at`, `updated_at`, `due_at` |
| `tasktemplate` | Read / Write | 29 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `is_active` | `id`, `name`, `created_at`, `updated_at` |
| `ticket` | Read / Write | 60 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `customer_id`, `assigned_to_id`, `priority` | `id`, `name`, `created_at`, `updated_at` |
| `ticketcomment` | Read / Write | 29 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `ticket_id`, `author_id`, `email_status` | `id`, `name`, `created_at`, `updated_at` |
| `tickettype` | Read / Write | 24 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `event_id`, `product_id` | `id`, `name`, `created_at`, `updated_at` |

## Suite: `analytics` (1 entity)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `importhistory` | Read / Write | 46 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at`, `import_date`, `completed_at` |

## Suite: `automation` (14 entities)

| Entity | Mode | Schema Fields | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- |
| `decisiontable` | Read-only | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `platformlogictemplate` | Read / Write | 18 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `platformworkflowtemplate` | Read / Write | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `serverlessfunction` | Read / Write | 10 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `active` | `id`, `name`, `created_at`, `updated_at` |
| `template` | Read / Write | 23 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number`, `category` | `id`, `name`, `created_at`, `updated_at` |
| `templatepartial` | Read-only | 8 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `tenantlogictemplate` | Read / Write | 21 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `tenantworkflowtemplate` | Read / Write | 19 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `webhook` | Read-only | 12 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `webhookdeliveryqueue` | Read-only | 15 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `webhooklog` | Read-only | 16 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `workflow` | Read / Write | 28 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `workflowexecution` | Read-only | 20 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `workflowtemplate` | Read / Write | 12 | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
