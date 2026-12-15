package workflow

// This file held the adapter that queued print jobs for pos-print-receipt.
// Nothing consumed those jobs, so the adapter is gone: the node now emails
// receipts through the ERP's emailSaleReceipt function (nodes/erp/pos_actions.go)
// and refuses the print and sms modes. The file is a deletion candidate.
