package entitypolicy

var lifecycleStatusRules = map[string]lifecycleStatusRule{
	// approvePurchaseOrder (submit/approve/reject) and receipts move the rest.
	// submit, approve, reject, send, cancel and close move a purchase order.
	// Receiving sets partially_received and received. A generic write may keep
	// a draft, or return a rejected order to draft for rework. pending_approval
	// is not stored.
	"purchaseorder": {free: statusSet("draft"), leavable: statusSet("rejected"), leaveTo: statusSet("draft")},
	// There is no "issue" function: sending and cancelling are edits.
	// Payments set paid and partially_paid. A generic write may keep a draft,
	// mark it sent, or cancel it. An overdue invoice may return to those
	// statuses; a save cannot mark one overdue. A cancelled invoice is final.
	// An applied credit note (paid or partly paid) may be cancelled: finance
	// gives its applications back first (invoiceBeforeVoid).
	"invoice": {
		free:     statusSet("draft", "sent", "cancelled"),
		sealed:   statusSet("cancelled"),
		leavable: statusSet("overdue"),
		leaveTo:  statusSet("draft", "sent", "cancelled"),
		lockedHint: map[string]string{
			"paid":           "a paid invoice cannot be cancelled while its payments stand; void the payments first",
			"partially_paid": "an invoice with payments cannot be cancelled while they stand; void the payments first",
		},
		cancellableWhen: isCreditNote,
	},
	// A recurring invoice is paused, resumed and ended by a save. It ends by
	// itself after its last date. One that has ended stays so; it can be deleted.
	"recurringinvoice": {
		free:      statusSet("active", "paused", "ended"),
		sealed:    statusSet("ended"),
		starts:    statusSet("active", "paused"),
		removable: statusSet("ended"),
	},
	// closeFiscalPeriod, reopenFiscalPeriod and lockFiscalPeriod move a period;
	// only an open period is edited or deleted.
	"fiscalperiod": {free: statusSet("open")},
	// submitExpenseForApproval, approveExpense, rejectExpense, reimburseExpense
	// and cancelExpense move an expense. A generic write may only keep a draft.
	"expense": {free: statusSet("draft")},
	// createLeaveRequest files a request as pending. approveLeaveRequest,
	// rejectLeaveRequest and cancelLeaveRequest move it. A generic write
	// cannot start or move one; the entity is read-only.
	"leaverequest": {free: statusSet()},
	// verifyEmployeeDocument and rejectEmployeeDocument check a document. A
	// generic write leaves the status to the server, which asks for a new check
	// when what the document says changed. One added by mistake is deleted in
	// any status.
	"employeedocument": {free: statusSet("pending"), removable: statusSet("verified", "rejected")},
	// submitTimesheet, approveTimesheet, rejectTimesheet and reopenTimesheet
	// move a timesheet.
	// A rejected timesheet is resubmitted; a generic write may only keep a draft.
	"timesheet": {free: statusSet("draft")},
	// A job posting is draft, open (active), or closed (inactive). A save may
	// set any of them. A blank create becomes draft. open, closed, and
	// published are not stored.
	"jobposting": {free: statusSet("draft", "active", "inactive")},
	// hireApplicant sets hired and creates the employee; hired is final.
	// A new application starts as applied. A recruiter may then move it
	// among the pipeline stages. hired is not one of them.
	"jobapplication": {
		free:   statusSet("applied", "screening", "interview", "offer", "rejected"),
		starts: statusSet("applied"),
	},
	// processPayroll calculates runs; approvePayrollRun, cancelPayrollRun,
	// payPayrollRun and reversePayrollRun move them. Nothing is a generic edit.
	// The entity is read-only, and its normalizer refuses a generic write that
	// omits status (an empty status would otherwise pass this rule).
	"payrollrun": {free: statusSet()},
	// A payslip follows its run, and markPayslipPaymentFailed reopens a paid one.
	"payslip": {free: statusSet()},
	// approvePayrollPayItems and cancelPayrollPayItem move a pay item, and a
	// payroll run puts it on a payslip. A generic write may only keep a draft.
	"payrollpayitem": {free: statusSet("draft")},
	// approveEmployeeLoan, payOutEmployeeLoan and the other loan functions
	// move a loan. A generic write may only keep a request.
	"employeeloan": {free: statusSet("requested")},
	// prepareFinalSettlement writes a settlement, and approveFinalSettlement and
	// cancelFinalSettlement move it. The entity is read-only.
	"finalsettlement": {free: statusSet()},
	// submitRmaRequest, approveRmaRequest and rejectRmaRequest move a request.
	// A generic write may only keep it a draft. closed is not stored.
	"rmarequest": {free: statusSet("draft")},
	// approveBudget and closeBudget move a budget. A generic write may only keep a draft.
	// A closed budget may be archived (budgets_guard refuses archiving approved budgets).
	"budget": {free: statusSet("draft"), archivable: statusSet("closed")},
	// approveBudgetLine and lockBudgetLine move a line. A generic write may
	// only keep a draft. An approved line is not returned to draft by a save.
	"budgetline": {free: statusSet("draft")},
	// activateDepreciationSchedule and postDepreciationEntry move a schedule.
	// A generic write may only keep a draft. posted is final.
	"depreciationschedule": {free: statusSet("draft")},
	// approveCommissionEntries, markCommissionEntriesPaid and
	// voidCommissionEntries move an entry and post its journals. A generic
	// write may only keep one pending. draft is not a stored entry status.
	"commissionentry": {free: statusSet("pending")},
	// escalateTicket, resolveTicket and closeTicket move a ticket through
	// pending, resolved and closed. A generic write may only keep it open.
	// active and cancelled are not stored (the check constraint is
	// open/pending/resolved/closed).
	// A closed ticket may be archived.
	"ticket": {free: statusSet("open"), archivable: statusSet("closed")},
	// escalateSupportCase, resolveSupportCase and closeSupportCase move a case
	// through pending, resolved and closed. A generic write may only keep it open.
	// A closed case may be archived.
	"supportcase": {free: statusSet("open"), archivable: statusSet("closed")},
	// No platform connector exists; connectStore rejects, so must a direct edit.
	// Subscriptions move through activate/pause/resume/cancel and the renewal
	// job (overdue); a direct edit may only keep one pending.
	// A cancelled subscription may be archived.
	"customersubscription": {free: statusSet("pending"), archivable: statusSet("cancelled")},
	// Promotions leave draft only through launch/pause/resume/expire/cancel,
	// which re-validate the record before it can apply to a sale. Expired or
	// cancelled promotions may be archived.
	"promotion": {free: statusSet("draft"), archivable: statusSet("expired", "cancelled")},
	// scheduleEvent, publishEvent, startEvent, completeEvent and cancelEvent
	// move an event. A generic write may only keep a draft.
	// A completed or cancelled event may be archived.
	"event": {free: statusSet("draft"), archivable: statusSet("completed", "cancelled")},
	// receivePurchaseOrder and quickReceive insert a draft and post it received
	// in the same transaction. A generic write cannot start or move one.
	// pending, cancelled, inspected and completed are not stored.
	"goodsreceipt": {free: statusSet()},
	// reserveStock creates an active hold. releaseStockReservation marks it
	// released, a sale marks it fulfilled, and expiry marks it expired.
	// A generic write cannot start or move one.
	"stockreservation": {free: statusSet()},
	// activateVendor and suspendVendor move a vendor. A new vendor starts
	// active. A generic write may keep one draft, pending, inactive, or
	// archived. An active or suspended vendor is not moved by a save.
	"vendor": {free: statusSet("draft", "pending", "inactive", "archived"), starts: statusSet("active"), archiveAnyStatus: true},
	// confirmBooking, cancelBooking and markNoShow move an appointment.
	// A generic write may keep a draft or scheduled booking, or record it
	// completed. A confirmed booking may only be marked completed; it cannot
	// return to draft or scheduled.
	// A cancelled or no-show booking may be archived.
	"appointment": {free: statusSet("draft", "scheduled", "completed"), leavable: statusSet("confirmed"), leaveTo: statusSet("completed"), archivable: statusSet("cancelled", "no_show")},
	// confirmReservation and cancelReservation move a reservation.
	// markReservationNoShow records a no-show. A generic write may keep one
	// pending, draft, or scheduled, or record it completed. A confirmed
	// reservation may only be marked completed.
	// A cancelled or no-show reservation may be archived.
	"reservation": {free: statusSet("pending", "draft", "scheduled", "completed"), leavable: statusSet("confirmed"), leaveTo: statusSet("completed"), archivable: statusSet("cancelled", "no_show")},
	// activateContract and terminateContract move a contract. A generic write
	// may only keep it a draft. pending and expired are not stored. A
	// terminated contract may be archived; an active one is terminated first.
	"b2bcontract": {
		free: statusSet("draft"), archivable: statusSet("terminated"),
		removalHint: map[string]string{"active": "an active contract cannot be archived or deleted; terminate it first"},
	},
	// activateMembership and suspendMembership move a member. A new member
	// starts active. A generic write may keep one pending or inactive. An
	// active or suspended member is not moved by a save. A member is master
	// data: it may be archived in any status, and a restore brings it back as it was.
	"member": {free: statusSet("pending", "inactive"), starts: statusSet("active"), archiveAnyStatus: true},
	// trainForecastModel and publishForecast move a model. A generic write
	// may only keep a draft.
	"forecastmodel": {free: statusSet("draft")},
	// issueTicket creates a ticket as issued. redeemTicket checks it in.
	// voidTicket writes status through the repository void path. A generic write
	// may only start one as issued; draft, reserved, inactive and active are
	// not stored (the check constraint is issued/checked_in/voided).
	"issuedticket": {initial: statusSet("issued")},
	// acquireAsset capitalises a draft (a leftover pending asset can still be
	// acquired). disposeAsset takes an active asset off the books. A generic
	// write may only keep a draft. pending and archived are not set by a save.
	"fixedasset": {free: statusSet("draft")},
	// createStockTransfer records a draft. shipStockTransfer, receiveStockTransfer
	// and cancelStockTransfer move it. A generic write may only keep a draft.
	// pending is not stored.
	"stocktransfer": {free: statusSet("draft")},
	// createStockCount records a count complete; startStockCount starts one
	// that completeStockCount finishes and reopenStockCount sends back. It
	// stays completed until approveStockCount posts the variances;
	// cancelStockCount abandons one that has not been approved. A generic
	// write may only keep the status.
	"stockcount": {free: statusSet("completed"), sealed: statusSet("completed", "approved", "cancelled")},
	// publishSchedule publishes a draft schedule and its shifts.
	// cancelSchedule cancels a draft or published schedule and its shifts.
	// cancelShift cancels one published shift. A generic write may only keep
	// a draft. A shift added to a published schedule takes that status in the
	// create hook, after this check.
	"schedule": {free: statusSet("draft")},
	"shift":    {free: statusSet("draft")},
	// A cost center is active or inactive. A save may set either. There is no
	// workflow. A blank create uses the column default, active.
	"costcenter": {free: statusSet("active", "inactive")},
	// An asset category is active, inactive, or archived. A save may set any
	// of them. A blank create becomes active. The archive flag is separate.
	"assetcategory": {free: statusSet("active", "inactive", "archived")},
	// A wholesale tier is active or inactive. A save may set either. A blank
	// create becomes active. Retiring a tier uses the archive flag.
	"b2btier": {free: statusSet("active", "inactive")},
	// moveBatch registers a batch as active and marks it depleted when the
	// quantity reaches zero. A generic write cannot start or move one.
	// expired and quarantined are not stored.
	"batch": {free: statusSet()},
	// terminateBenefitEnrollment ends an active enrolment and sets the end
	// date. A generic write may only keep one active. Status, end date and
	// the reason are restricted fields.
	// An active enrolment is deducted on every payslip: archiving or deleting
	// it would stop the deduction without ending the enrolment (and leave the
	// employee unable to enrol again), so it is terminated first. A terminated
	// one may be archived.
	"benefitenrollment": {
		free: statusSet("active"), sealed: statusSet("active"), archivable: statusSet("terminated"),
		removalHint: map[string]string{"active": "an active enrollment is still deducted from pay; terminate it before archiving or deleting it"},
	},
	// A benefit plan starts draft or active. An edit may move draft to
	// active, active to retired, or retired back to active. The normalizer
	// refuses the other moves, and refuses retiring a plan that still has
	// active enrolments. A new plan cannot start retired.
	"benefitplan": {free: statusSet("draft", "active", "retired"), starts: statusSet("draft", "active")},
	// A booking service is active or inactive. A save may set either. A blank
	// create becomes active. Retiring a service uses the archive flag.
	"bookingservice": {free: statusSet("active", "inactive")},
	// A commission rule is draft, active, or inactive. A save may set any of
	// them. A blank create becomes draft. Only an active rule is applied to a
	// sale. Retiring a rule uses the archive flag.
	"commissionrule": {free: statusSet("draft", "active", "inactive")},
	// An event session starts scheduled. A later save may set draft, scheduled,
	// published, active, completed, or cancelled. There is no session workflow.
	"eventsession": {
		free:   statusSet("draft", "scheduled", "published", "active", "completed", "cancelled"),
		starts: statusSet("scheduled"),
	},
	// A performance goal starts draft or active. An edit may move draft to
	// active or cancelled, and active to completed or cancelled. Completed
	// and cancelled are final. The normalizer refuses the other moves.
	"performancegoal": {
		free:   statusSet("draft", "active", "completed", "cancelled"),
		sealed: statusSet("completed", "cancelled"),
		starts: statusSet("draft", "active"),
	},
	// submitPerformanceReview, approvePerformanceReview, rejectPerformanceReview
	// and acknowledgePerformanceReview move a review. A generic write may only
	// keep a draft. Status and the review stamps are restricted fields.
	"performancereview": {free: statusSet("draft")},
	// Receipts, sales, returns, transfers and write-offs move a serial.
	// A generic write cannot start or move one. in_transit and written_off
	// are stored.
	"serialnumber": {free: statusSet()},
	// A training course starts draft or active. An edit may move draft to
	// active, active to retired, or retired back to active. The normalizer
	// refuses the other moves. A new course cannot start retired. Only an
	// active course takes enrollments.
	"trainingcourse": {free: statusSet("draft", "active", "retired"), starts: statusSet("draft", "active")},
	// startTrainingEnrollment, completeTrainingEnrollment and
	// cancelTrainingEnrollment move an enrolment. A generic write may only
	// keep one assigned. Status, start, completion, expiry and score are
	// restricted fields. A completed or cancelled enrolment cannot be deleted.
	"trainingenrollment": {
		free: statusSet("assigned"), sealed: statusSet("assigned"), archivable: statusSet("completed", "cancelled"),
		removalHint: map[string]string{"assigned": "cancel an assigned enrollment before archiving or deleting it"},
	},
	// The workflow engine inserts and updates a run. A generic write cannot
	// start or move one. The entity is read-only.
	"workflowexecution": {free: statusSet()},
	// A subscription plan is a catalog row. A save may set draft, active, or
	// inactive. A blank create becomes draft. Retiring a plan uses the
	// archive flag, not a status.
	"subscriptionplan": {free: statusSet("draft", "active", "inactive")},
	// A customer is a catalog row. A save may set active, inactive, vip, or
	// blocked. A blank create becomes active. Archive uses the archived flag.
	"customer": {free: statusSet("active", "inactive", "vip", "blocked")},
	// A customer group is active through is_active. status is only the same
	// fact: active or inactive. The group save keeps the two together.
	"customergroup": {free: statusSet("active", "inactive")},
	// A segment is active or inactive. There is no is_active flag. The count
	// and the averages are not part of the save.
	"customersegment": {free: statusSet("active", "inactive")},
	// A save moves an open enquiry between its stages. settleEnquiry closes it as
	// won or lost and opens it again.
	"customerenquiry": {free: statusSet("new", "contacted", "quoted"), removable: statusSet("won", "lost")},
	// startCampaign and stopCampaign move a campaign, and the job that sends it
	// marks it sent. One that started stays, since the links in its mails must
	// keep working.
	"customercampaign": {free: statusSet("draft")},
	// A tax zone is active or inactive. The rate lives on its tax rules.
	"taxzone": {free: statusSet("active", "inactive")},
	// Checkout books an unpaid tip. A sale void marks it voided and
	// payoutTips marks it paid. A generic write cannot start or move one.
	// The entity is read-only.
	"tipentry": {free: statusSet()},
	// PersistTaxEntriesForOrder writes applied and VoidTaxEntriesForEntity
	// writes voided, both through the repository. A generic write cannot
	// start or move one. The entity is read-only.
	"taxentry": {free: statusSet()},
	// postJournal posts a draft. reverseJournal marks it reversed. A generic
	// write may keep a draft, cancel a draft, or void a posted journal.
	// The finance hook still refuses a system posting and a closed period.
	"journalentry": {
		free:     statusSet("draft", "cancelled", "voided"),
		sealed:   statusSet("voided"),
		leavable: statusSet("posted"),
		leaveTo:  statusSet("voided"),
		starts:   statusSet("draft"),
	},
	// A completed payment is journaled on save. voidPaymentAccounting voids a
	// posted receipt or disbursement and reverses its journal. A generic write
	// cannot set or leave voided. The finance hook still refuses a status
	// change once the payment has a journal. A new payment starts pending or
	// completed; refunded is set only by the module that refunds it.
	"payment": {free: statusSet("pending", "completed", "failed", "cancelled"), starts: statusSet("pending", "completed")},
	// A quotation starts as a draft. A generic write may send it, accept,
	// reject, expire, or cancel it. convertQuotation sets converted. Rejected,
	// expired, and cancelled are final. The sales hook refuses the other
	// edges, such as draft to accepted.
	"quotation": {
		free:   statusSet("draft", "sent", "accepted", "rejected", "expired", "cancelled"),
		sealed: statusSet("rejected", "expired", "cancelled"),
		starts: statusSet("draft"),
	},
	// A sales order starts pending. A generic write may confirm it, move it
	// to processing, or cancel it from any of those. invoiceSalesOrder sets
	// invoiced once the invoice is issued. Invoiced and cancelled are final.
	// Only a pending order can be edited or deleted. The sales hook refuses
	// the other edges, such as pending to processing. A confirmation that
	// needs approval leaves the order pending_approval until its approval
	// request is decided; it may only be cancelled meanwhile.
	"salesorder": {
		free:     statusSet("pending", "confirmed", "processing", "cancelled"),
		leavable: statusSet("pending_approval"),
		leaveTo:  statusSet("cancelled"),
		sealed:   statusSet("invoiced", "cancelled"),
		starts:   statusSet("pending"),
		lockedHint: map[string]string{
			"pending_approval": "This sales order is waiting for approval. Its approvers decide it in the Approvals inbox.",
		},
	},
	// createSalesDelivery records a draft. dispatchSalesDelivery,
	// confirmSalesDelivery and cancelSalesDelivery move it with its goods. The
	// entity is read-only.
	"salesdelivery": {free: statusSet()},
	// A vendor contract is a catalog row. A save may set draft, active,
	// expired, or terminated. A blank create becomes draft. Archive and void
	// are flags, not statuses.
	"vendorcontract": {free: statusSet("draft", "active", "expired", "terminated")},
	// A vendor quotation is logged as received. awardRfq marks one awarded
	// and the rest rejected. A generic write cannot move or start one in
	// another status. shortlisted is not stored.
	"vendorquotation": {free: statusSet("received"), starts: statusSet("received")},
	// A new RFQ is a draft or sent. A generic write may send or cancel it.
	// awardRfq sets awarded. Cancelled is final. The purchasing hook refuses
	// sending a request back to draft, and refuses any edit of an awarded one.
	"rfq": {
		free:   statusSet("draft", "sent", "cancelled"),
		sealed: statusSet("cancelled"),
		starts: statusSet("draft", "sent"),
	},
	// A purchase request is written submitted. orderPurchaseRequest and
	// decidePurchaseRequest move it. A generic write cannot.
	"purchaserequest": {free: statusSet("submitted"), starts: statusSet("submitted")},
	// A new gift card is active. A generic write may expire or cancel it.
	// Charge and load set exhausted and can restore an exhausted card.
	// The gift card service stores these uppercase and refuses the other edges.
	"giftcard": {
		free:   statusSet("active", "exhausted", "expired", "cancelled"),
		sealed: statusSet("cancelled"),
		starts: statusSet("active"),
	},
	// processReturn creates a return already completed. The entity is read-only,
	// so a generic write cannot create, delete, or move it.
	"return": {free: statusSet()},
	// A reward starts available. A save may expire or cancel it. redeemReward
	// marks a zero-cost reward redeemed. used and active are not stored.
	"loyaltyreward": {free: statusSet("available", "expired", "cancelled"), starts: statusSet("available")},
	// A loyalty program is a catalog row. A save may set draft, active, or
	// inactive. A blank create becomes active. Earn and redeem use only an
	// active program. Retiring one uses the archive flag.
	"loyaltyprogram": {free: statusSet("draft", "active", "inactive")},
	// A coupon is a catalog row. A save may set active or inactive. A blank
	// create becomes active. Checkout redeems only an active coupon.
	"coupon": {free: statusSet("active", "inactive")},
	// A price list is a catalog row. A save may set active or inactive. A
	// blank create becomes active. Pricing uses only an active, approved list.
	"pricelist": {free: statusSet("active", "inactive")},
	// The till creates a parked order as parked, then retrieves or voids it.
	// Retrieved and voided stay final.
	"parkedorder": {
		free:   statusSet("parked", "retrieved", "voided"),
		sealed: statusSet("retrieved", "voided"),
		starts: statusSet("parked"),
	},
	// Checkout, VoidSale and return processing own a sale's status. The
	// entity is read-only; a generic write cannot create or move one.
	"sale": {free: statusSet()},
	// openPosSession, close, and force-close own a cashier session. The
	// entity is read-only; a generic write cannot set its status.
	"cashiersession": {free: statusSet()},
	// Session close writes one completed end-of-day snapshot. A generic
	// write cannot set its status.
	"endofdaysnapshot": {free: statusSet()},
	// A register is created closed. Open and close own its status. A generic
	// write cannot open or close one. A closed register may be archived (its
	// sessions and sales stay); an open one must be closed first.
	"register": {
		free: statusSet(), starts: statusSet("closed"), removable: statusSet("closed"),
		removalHint: map[string]string{"open": "an open register cannot be retired; close its session first"},
	},
	// An import starts pending. The wizard moves it through in progress to
	// completed, partial, or failed, and a rollback marks it rolled back.
	// The service refuses any other edge, including creating one completed.
	// A task save may set the task list statuses or the help-desk statuses.
	// A blank create becomes todo. The assignee stays on the task save.
	"task": {free: statusSet("todo", "in_progress", "review", "completed", "open", "resolved", "closed")},
	// An approval request starts pending. The inbox may approve or reject it,
	// and a cancel closes it. A decided request cannot be reopened.
	"approvalworkflow": {
		free:   statusSet("pending", "waiting", "submitted", "approved", "rejected", "cancelled"),
		sealed: statusSet("approved", "rejected", "cancelled"),
		starts: statusSet("pending"),
	},
	"importhistory": {
		free:   statusSet("pending", "in_progress", "completed", "partial", "failed", "cancelled", "rolled_back"),
		sealed: statusSet("rolled_back"),
		starts: statusSet("pending"),
	},
}
