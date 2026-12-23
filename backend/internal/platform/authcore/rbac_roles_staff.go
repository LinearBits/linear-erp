package authcore

func cashierRole() *RolePermissions {
	perms := mergePermissions(map[string]map[Action]bool{
		// Navigation surfaces the cashier opens (route permissions)
		"company":         {ActionView: true},
		"sale":            {ActionView: true, ActionCreate: true, ActionEdit: true},
		"return":          {ActionView: true},
		"customer":        {ActionView: true, ActionCreate: true},
		"customersegment": {ActionView: true},
		"product":         {ActionView: true},
		"productvariant":  {ActionView: true},
		// The till lists these while selling. View only: a cashier does not edit the catalog.
		"productattribute": {ActionView: true},
		"promotion":        {ActionView: true},
		"coupon":           {ActionView: true},
		"batch":            {ActionView: true},
		"serialnumber":     {ActionView: true},
		"pos":              {ActionView: true, ActionEdit: true, ActionAccess: true},
		"register":         {ActionView: true},
		"cashiersession":   {ActionView: true, ActionCreate: true, ActionEdit: true},
		"cashmovement":     {ActionView: true, ActionCreate: true},
		"payment":          {ActionView: true, ActionCreate: true},
		// Cash In/Out reason chips are loaded from CashTransactionReason.
		"cashtransactionreason": {ActionView: true},
		// Parked orders are a POS cashier workflow. Keep the backing entity
		// grant scoped to the register policy rather than falling back to a
		// broad inventory permission.
		"parkedorder": {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
		"task":        {ActionView: true},
		"comment":     {ActionView: true, ActionCreate: true, ActionDelete: true},
		// The till reads invoices (customer account payments allocate to them);
		// it issues none, and petty cash is a cash movement, not an expense.
		"invoice":        {ActionView: true},
		"receipt":        {ActionView: true},
		"endofdayreport": {ActionView: true},
		"loyaltyprogram": {ActionView: true},
		"giftcard":       {ActionView: true},
		"stocklevel":     {ActionView: true},
	}, sessionInfraView())
	// Cashiers land on the POS terminal; the ERP dashboard is not theirs (DEF-039).
	delete(perms, "dashboard")
	return &RolePermissions{Name: "cashier", Permissions: perms}
}

func salesRepRole() *RolePermissions {
	return &RolePermissions{
		Name: "sales_rep",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate.
			"company":          {ActionView: true},
			"hr":               {ActionView: true},
			"employee":         {ActionView: true},
			"product":          {ActionView: true, ActionExport: true},
			"productvariant":   {ActionView: true},
			"productattribute": {ActionView: true},
			"batch":            {ActionView: true},
			"serialnumber":     {ActionView: true},
			"customer":         {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"customersegment":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customercampaign": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"customerenquiry":  {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"sale":             {ActionView: true, ActionCreate: true, ActionEdit: true},
			"invoice":          {ActionView: true, ActionCreate: true, ActionEdit: true},
			"payment":          {ActionView: true, ActionCreate: true},
			"return":           {ActionView: true, ActionCreate: true, ActionEdit: true},
			"salesorder":       {ActionView: true, ActionCreate: true, ActionEdit: true},
			"salesdelivery":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"pos":              {ActionView: true, ActionEdit: true, ActionAccess: true},
			"register":         {ActionView: true},
			"cashiersession":   {ActionView: true, ActionCreate: true, ActionEdit: true},
			"cashmovement":     {ActionView: true, ActionCreate: true},
			"report":           {ActionView: true, ActionExport: true},
			"task":             {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":         {ActionView: true},
			"purchaserequest":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			// Till cash reasons + hold-and-recall while selling on the floor.
			"cashtransactionreason": {ActionView: true},
			"parkedorder":           {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Frontend sales_rep matrix parity (permissionConstants.ts sales_rep) — previously
			// missing, causing 403s on receipts/quotations/promotions/CRM/finance view or CRUD.
			"stocklevel":     {ActionView: true},
			"receipt":        {ActionView: true},
			"quotation":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"promotion":      {ActionView: true},
			"coupon":         {ActionView: true},
			"customergroup":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"loyaltyprogram": {ActionView: true},
			"giftcard":       {ActionView: true},
			"pricelist":      {ActionView: true, ActionEdit: true},
			"account":        {ActionView: true},
			"warehouse":      {ActionView: true}, // invoicing picks the warehouse the goods leave from
		}, withOwnExpenseClaims(sessionInfraView())),
	}
}

func inventoryStaffRole() *RolePermissions {
	crud := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
	}
	return &RolePermissions{
		Name: "inventory_staff",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate. The
			// shop's stock clerk does not open HR, people, audit, sessions or the
			// chart of accounts, so none of those are granted.
			"company":          {ActionView: true},
			"product":          mergeActions(crud, ActionImport),
			"productattribute": {ActionView: true, ActionEdit: true},
			"productvariant":   crud,
			"stocklevel":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"stockmovement":    crud,
			"stockadjustment":  crud,
			"stockcount":       crud,
			// Picks and sends what sales prepared.
			"salesdelivery": {ActionView: true, ActionEdit: true},
			"goodsreceipt":  crud,
			// The shop's stock clerk buys and receives stock: approving and
			// receiving a purchase order are the two steps between draft and shelf.
			"purchaseorder":   mergeActions(crud, ActionApprove, ActionReceive),
			"rfq":             crud,
			"vendorquotation": crud,
			"purchaserequest": mergeActions(crud, ActionApprove),
			"batch":           crud,
			"task":            {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":         {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":        {ActionView: true},
			// Frontend inventory_staff matrix parity (permissionConstants.ts inventory_staff) —
			// previously missing, causing 403s on Warehouses, StockTransfers, SerialNumbers, POS.
			"warehouse":     {ActionView: true},
			"stocktransfer": crud,
			"serialnumber":  crud,
			"register":      {ActionView: true},
			"pos":           {ActionView: true, ActionAccess: true},
			"unitofmeasure": {ActionView: true},
			// The shop's stock clerk files products under categories and
			// receives from suppliers they may need to add.
			"category": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"vendor":   {ActionView: true, ActionCreate: true, ActionEdit: true},
		}, withOwnExpenseClaims(sessionInfraView())),
	}
}

func inventoryClerkRole() *RolePermissions {
	return &RolePermissions{
		Name: "inventory_clerk",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate.
			"company":        {ActionView: true},
			"hr":             {ActionView: true},
			"employee":       {ActionView: true},
			"product":        {ActionView: true, ActionEdit: true, ActionExport: true},
			"productvariant": {ActionView: true, ActionEdit: true},
			"stocklevel":     {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"stockmovement":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"salesdelivery":  {ActionView: true, ActionEdit: true},
			"goodsreceipt":   {ActionView: true, ActionCreate: true, ActionEdit: true},
			"task":           {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":        {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			// Frontend inventory_clerk matrix parity (permissionConstants.ts inventory_clerk) —
			// previously missing, causing 403s on Warehouses, StockTransfers/Counts, batch, etc.
			"warehouse":       {ActionView: true},
			"stocktransfer":   {ActionView: true, ActionCreate: true, ActionEdit: true},
			"stockcount":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"batch":           {ActionView: true, ActionCreate: true, ActionEdit: true},
			"serialnumber":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"purchaseorder":   {ActionView: true, ActionCreate: true},
			"rfq":             {ActionView: true, ActionCreate: true},
			"vendorquotation": {ActionView: true, ActionCreate: true},
			"purchaserequest": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"account":         {ActionView: true},
		}, withOwnExpenseClaims(sessionInfraView())),
	}
}

func accountantRole() *RolePermissions {
	readExport := map[Action]bool{ActionView: true, ActionExport: true}
	return &RolePermissions{
		Name: "accountant",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate.
			"company":  {ActionView: true},
			"hr":       {ActionView: true},
			"employee": {ActionView: true},
			"sale":     readExport,
			// The ledger links a delivery's journal to it.
			"salesdelivery": {ActionView: true},
			"invoice":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"payment":       {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"return":        readExport,
			"report":        {ActionView: true, ActionExport: true, ActionEdit: true},
			// Note: ActionDelete intentionally withheld — TestAccountantCanonicalFinanceResources
			// pins that accountants cannot delete GL/chart-of-accounts resources.
			"account":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"journalentry":     {ActionView: true, ActionCreate: true, ActionEdit: true},
			"purchaseorder":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"rfq":              {ActionView: true, ActionCreate: true, ActionEdit: true},
			"vendorquotation":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"purchaserequest":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"user":             {ActionView: true},
			"pos":              {ActionView: true},
			"auditlog":         {ActionView: true, ActionExport: true},
			"usersession":      {ActionView: true},
			"workflow":         {ActionView: true},
			"accountspayable":  {ActionView: true, ActionCreate: true, ActionEdit: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true},
			// Frontend accountant matrix parity (permissionConstants.ts accountant products/customers view).
			"product":  {ActionView: true},
			"customer": {ActionView: true},
			"task":     {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":  {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document": {ActionView: true},
			// B3-18: tax rules and tax entries for finance/accounting roles.
			"taxrule":    {ActionView: true},
			"taxentries": {ActionView: true},
			// Accounting entities checked by their own resource key.
			"budget":                {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"costcenter":            {ActionView: true, ActionCreate: true, ActionEdit: true},
			"fiscalperiod":          {ActionView: true}, // journals warn about a closed period; closing stays with owner/admin
			"exchangerate":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"fixedasset":            {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"depreciationschedules": {ActionView: true, ActionCreate: true, ActionEdit: true},
			"depreciationentries":   {ActionView: true, ActionExport: true},
			"taxreport":             {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"taxzones":              {ActionView: true, ActionCreate: true, ActionEdit: true},
			"accountsreceivable":    {ActionView: true, ActionEdit: true, ActionExport: true},
			"expense":               {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true, ActionApprove: true},
			// Accountants pay approved payroll runs (payrollrun:edit) and see
			// the pay behind them.
			"payrollrun":           {ActionView: true, ActionExport: true, ActionEdit: true},
			"payslip":              {ActionView: true, ActionExport: true},
			"employeecompensation": {ActionView: true},
			// Whoever pays suppliers reads the account to pay; changing it
			// stays with the managers who keep the suppliers.
			"vendorbank": {ActionView: true},
		}, sessionInfraView()),
	}
}

func inventoryManagerRole() *RolePermissions {
	crud := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true,
	}
	crudWithDelete := map[Action]bool{
		ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true,
		ActionArchive: true, ActionRestore: true, ActionDelete: true,
	}
	return &RolePermissions{
		Name: "inventory_manager",
		Permissions: mergePermissions(map[string]map[Action]bool{
			// Navigation surfaces — the route permissions of the pages this role
			// opens, so bootstrap effectivePermissions passes the route gate.
			"company":          {ActionView: true},
			"hr":               {ActionView: true},
			"employee":         {ActionView: true},
			"report":           {ActionView: true},
			"product":          mergeActions(crudWithDelete, ActionImport),
			"productvariant":   crudWithDelete,
			"stocklevel":       crudWithDelete,
			"stockmovement":    crudWithDelete,
			"stockadjustment":  crud,
			"stockcount":       mergeActions(crudWithDelete, ActionApprove),
			"landedcost":       {ActionView: true, ActionCreate: true, ActionVoid: true},
			"salesdelivery":    {ActionView: true, ActionCreate: true, ActionEdit: true},
			"goodsreceipt":     crudWithDelete,
			"purchaseorder":    mergeActions(crudWithDelete, ActionApprove, ActionReceive),
			"rfq":              crudWithDelete,
			"vendorquotation":  crudWithDelete,
			"purchaserequest":  mergeActions(crudWithDelete, ActionApprove),
			"warehouse":        mergeActions(crudWithDelete, ActionManage),
			"vendor":           crudWithDelete,
			"auditlog":         {ActionView: true},
			"usersession":      {ActionView: true},
			"batch":            crudWithDelete,
			"workflow":         {ActionView: true, ActionCreate: true, ActionEdit: true},
			"approvalworkflow": {ActionView: true, ActionCreate: true},
			"task":             {ActionView: true, ActionCreate: true, ActionEdit: true},
			"comment":          {ActionView: true, ActionCreate: true, ActionEdit: true, ActionDelete: true},
			"document":         {ActionView: true},
			// Inventory-adjacent entities checked by their own resource key.
			"fixedasset":    {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true}, // Equipment
			"reservations":  crud,
			"rmaitems":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"rmarequests":   {ActionView: true, ActionCreate: true, ActionEdit: true, ActionExport: true},
			"stocktransfer": mergeActions(crudWithDelete, ActionApprove),
			// Frontend inventory_manager matrix parity (permissionConstants.ts inventory_manager) —
			// previously missing category/brand/attribute CRUD, registers, and POS access.
			"category":          crudWithDelete,
			"brand":             crudWithDelete,
			"productattribute":  crudWithDelete,
			"unitofmeasure":     crudWithDelete,
			"serialnumber":      crudWithDelete,
			"account":           {ActionView: true},
			"register":          {ActionView: true},
			"pos":               {ActionView: true, ActionAccess: true},
			"inventory_reports": {ActionView: true, ActionExport: true},
			// Demand forecasts: models are edited, trained and published
			// (forecastmodel:edit); predictions are written only by training.
			"forecastmodels":      {ActionView: true, ActionCreate: true, ActionEdit: true},
			"forecastpredictions": {ActionView: true, ActionExport: true},
		}, withOwnExpenseClaims(sessionInfraView())),
	}
}
