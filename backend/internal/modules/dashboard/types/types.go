package types

import (
	"context"
	"time"
)

// Service defines the dashboard-module contract for aggregating cross-module
// data into dashboard views, KPI metrics, and product rankings.
type Service interface {
	GetDashboardData(ctx context.Context, req DashboardRequest) (DashboardDataResponse, error)
	GetDashboardSales(ctx context.Context, req DashboardRequest) (DashboardSalesResponse, error)
	GetKPIMetrics(ctx context.Context, req DashboardRequest) (KPIMetricsResponse, error)
	GetTopProducts(ctx context.Context, req DashboardRequest) (TopProductsResponse, error)
	GetSalesAnalytics(ctx context.Context, req SalesAnalyticsRequest) (SalesAnalyticsResponse, error)
	GetShopDashboard(ctx context.Context, req ShopDashboardRequest) (ShopDashboardResponse, error)
}

// ConfigService manages tenant dashboard templates and widget instances.
type ConfigService interface {
	ListWidgetTypes(ctx context.Context, req ListWidgetTypesRequest) (ListWidgetTypesResponse, error)
	ListDashboardTemplates(ctx context.Context, req ListDashboardTemplatesRequest) (ListDashboardTemplatesResponse, error)
	SaveDashboardTemplate(ctx context.Context, req SaveDashboardTemplateRequest) (SaveDashboardTemplateResponse, error)
	SaveWidgetInstance(ctx context.Context, req SaveWidgetInstanceRequest) (SaveWidgetInstanceResponse, error)
	DeleteWidgetInstance(ctx context.Context, req DeleteWidgetInstanceRequest) (DeleteWidgetInstanceResponse, error)
	ListWidgetInstances(ctx context.Context, req ListWidgetInstancesRequest) (ListWidgetInstancesResponse, error)
	ResolveDashboardForUser(ctx context.Context, req ResolveDashboardRequest) (ResolveDashboardResponse, error)
	QueryWidgetData(ctx context.Context, req QueryWidgetDataRequest) (QueryWidgetDataResponse, error)
	QueryWidgetsData(ctx context.Context, req QueryWidgetsDataRequest) (QueryWidgetsDataResponse, error)
	AssignDashboardToRole(ctx context.Context, req AssignDashboardToRoleRequest) (AssignDashboardToRoleResponse, error)
}

type DashboardRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Period    string `json:"period"` // today, 7d, 30d, 90d or 1y
	Limit     int    `json:"limit,omitempty"`
}

type DashboardDataResponse struct {
	Window       DashboardWindow       `json:"window"`
	Availability DashboardAvailability `json:"availability"`
	Metrics      map[string]any        `json:"metrics"`
	RecentSales  []map[string]any      `json:"recent_sales"`
	TopProducts  []ProductRevenue      `json:"top_products"`
	// SalesByTender is the period's takings per payment method.
	SalesByTender []TenderRevenue  `json:"sales_by_tender"`
	StockAlerts   []map[string]any `json:"stock_alerts"`
}

type DashboardWindow struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

type DashboardAvailability struct {
	Customers      bool `json:"customers"`
	OpenOrders     bool `json:"open_orders"`
	LowStock       bool `json:"low_stock"`
	RecentSales    bool `json:"recent_sales"`
	SalesBreakdown bool `json:"sales_breakdown"`
}

type DashboardSalesResponse struct {
	Window           DashboardWindow           `json:"window"`
	SeriesAvailable  bool                      `json:"series_available"`
	Comparison       *DashboardSalesComparison `json:"comparison,omitempty"`
	ComparisonFailed bool                      `json:"comparison_failed,omitempty"`
	DailySales       []DailyRevenue            `json:"daily_sales"`
	TotalSales       float64                   `json:"total_sales"`
	PriorTotalSales  float64                   `json:"prior_total_sales,omitempty"`
	Growth           float64                   `json:"growth,omitempty"`
}

type DashboardSalesComparison struct {
	GrossSales        float64 `json:"gross_sales"`
	PriorGrossSales   float64 `json:"prior_gross_sales"`
	Transactions      int64   `json:"transactions"`
	PriorTransactions int64   `json:"prior_transactions"`
}

// A sale counts on the day it was sold and a return on the day it was made,
// both on calendar days in the company timezone; net is sales less returns.

// ShopDashboardRequest asks for the shop landing tiles of the current company.
type ShopDashboardRequest struct {
	// RecentLimit caps the recent activity rows (default 10).
	RecentLimit int `json:"recent_limit,omitempty"`
}

// ShopSalesTotals is today's sales: count and takings, the refunds of today's
// returns, and the net.
type ShopSalesTotals struct {
	Count       int64   `json:"count"`
	Total       float64 `json:"total"`
	ReturnCount int64   `json:"return_count"`
	Returns     float64 `json:"returns"`
	Net         float64 `json:"net"`
}

// ShopOpenInvoices is the issued sales invoices with money still owed.
type ShopOpenInvoices struct {
	Count   int64   `json:"count"`
	Amount  float64 `json:"amount"`
	Overdue int64   `json:"overdue"`
}

// ShopActivity is one recent sale or invoice.
type ShopActivity struct {
	Kind     string    `json:"kind"` // sale or invoice
	ID       string    `json:"id"`
	Number   string    `json:"number"`
	Date     time.Time `json:"date"`
	Customer string    `json:"customer"`
	Total    float64   `json:"total"`
	Status   string    `json:"status"`
}

// ShopDashboardResponse holds the shop landing tiles. Figures a role may not
// see (no sale or invoice access) are left out rather than zeroed.
type ShopDashboardResponse struct {
	SalesToday   *ShopSalesTotals  `json:"sales_today,omitempty"`
	OpenInvoices *ShopOpenInvoices `json:"open_invoices,omitempty"`
	Recent       []ShopActivity    `json:"recent"`
	GeneratedAt  time.Time         `json:"generated_at"`
}

// DailyRevenue is one day's sales, returns and net revenue.
type DailyRevenue struct {
	Date         string  `json:"date"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
	ReturnCount  int64   `json:"return_count"`
}

// TenderRevenue is the money taken through one payment method (each tender
// of a split payment separately) and refunded through it.
type TenderRevenue struct {
	Method   string  `json:"method"`
	Taken    float64 `json:"taken"`
	Refunded float64 `json:"refunded"`
	Net      float64 `json:"net"`
}

// CashierRevenue is what one cashier rang up and returned.
type CashierRevenue struct {
	CashierID    string  `json:"cashier_id"`
	CashierName  string  `json:"cashier_name"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
}

// ProductRevenue is a product's quantity sold and net revenue (before tax),
// its returns taken off.
type ProductRevenue struct {
	ProductID string  `json:"product_id"`
	Name      string  `json:"name"`
	SKU       string  `json:"sku"`
	Category  string  `json:"category"`
	Quantity  float64 `json:"quantity"`
	Revenue   float64 `json:"revenue"`
}

// CategoryRevenue is a product category's quantity sold and net revenue.
type CategoryRevenue struct {
	CategoryID string  `json:"category_id"`
	Name       string  `json:"name"`
	Quantity   float64 `json:"quantity"`
	Revenue    float64 `json:"revenue"`
}

// HourlyRevenue is one clock-hour's sales, returns and net revenue.
type HourlyRevenue struct {
	Hour         string  `json:"hour"`
	Date         string  `json:"date"`
	HourOfDay    int     `json:"hour_of_day"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
	ReturnCount  int64   `json:"return_count"`
}

// WeeklyRevenue is one ISO week's (Monday-start) sales, returns and net revenue.
type WeeklyRevenue struct {
	WeekStart    string  `json:"week_start"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
	ReturnCount  int64   `json:"return_count"`
}

// LocationRevenue is one shop location's (warehouse's) sales, returns and net revenue.
type LocationRevenue struct {
	WarehouseID   string  `json:"warehouse_id"`
	WarehouseName string  `json:"warehouse_name"`
	Sales         float64 `json:"sales"`
	Returns       float64 `json:"returns"`
	Net           float64 `json:"net"`
	Transactions  int64   `json:"transactions"`
}

// RegisterRevenue is one POS register's sales, returns and net revenue.
type RegisterRevenue struct {
	RegisterID    string  `json:"register_id"`
	RegisterName  string  `json:"register_name"`
	WarehouseID   string  `json:"warehouse_id,omitempty"`
	WarehouseName string  `json:"warehouse_name,omitempty"`
	Sales         float64 `json:"sales"`
	Returns       float64 `json:"returns"`
	Net           float64 `json:"net"`
	Transactions  int64   `json:"transactions"`
}

// SalesPeriodComparison compares the current window against the immediately
// preceding window of equal length.
type SalesPeriodComparison struct {
	DateFrom             string   `json:"date_from"`
	DateTo               string   `json:"date_to"`
	Sales                float64  `json:"sales"`
	Returns              float64  `json:"returns"`
	Net                  float64  `json:"net"`
	Transactions         int64    `json:"transactions"`
	AverageSale          float64  `json:"average_sale"`
	NetDeltaPct          *float64 `json:"net_delta_pct,omitempty"`
	SalesDeltaPct        *float64 `json:"sales_delta_pct,omitempty"`
	TransactionsDeltaPct *float64 `json:"transactions_delta_pct,omitempty"`
}

// SalesAnalyticsRequest is a reports window: company calendar days from
// DateFrom to DateTo (YYYY-MM-DD), both included, with optional granularity
// ("hourly", "daily", "weekly"), location/register filtering, and previous
// period comparison.
type SalesAnalyticsRequest struct {
	DateFrom        string `json:"date_from"`
	DateTo          string `json:"date_to"`
	Granularity     string `json:"granularity,omitempty"` // "hourly" | "daily" (default) | "weekly"
	WarehouseID     string `json:"warehouse_id,omitempty"`
	RegisterID      string `json:"register_id,omitempty"`
	ComparePrevious bool   `json:"compare_previous,omitempty"`
	ProductLimit    int    `json:"product_limit,omitempty"`
}

// SalesAnalyticsResponse is the reports hub: the window's totals and its
// sales by hour/day/week, location, register, tender, cashier, product and category.
type SalesAnalyticsResponse struct {
	DateFrom       string                 `json:"date_from"`
	DateTo         string                 `json:"date_to"`
	Timezone       string                 `json:"timezone"`
	Granularity    string                 `json:"granularity"`
	WarehouseID    string                 `json:"warehouse_id,omitempty"`
	RegisterID     string                 `json:"register_id,omitempty"`
	Sales          float64                `json:"sales"`
	Returns        float64                `json:"returns"`
	Net            float64                `json:"net"`
	Transactions   int64                  `json:"transactions"`
	AverageSale    float64                `json:"average_sale"`
	Hourly         []HourlyRevenue        `json:"hourly,omitempty"`
	Daily          []DailyRevenue         `json:"daily"`
	Weekly         []WeeklyRevenue        `json:"weekly,omitempty"`
	ByLocation     []LocationRevenue      `json:"by_location,omitempty"`
	ByRegister     []RegisterRevenue      `json:"by_register,omitempty"`
	ByTender       []TenderRevenue        `json:"by_tender"`
	ByCashier      []CashierRevenue       `json:"by_cashier"`
	ByProduct      []ProductRevenue       `json:"by_product"`
	ByCategory     []CategoryRevenue      `json:"by_category"`
	PreviousPeriod *SalesPeriodComparison `json:"previous_period,omitempty"`
}

type KPIMetricsResponse struct {
	Window       DashboardWindow `json:"window"`
	Revenue      float64         `json:"revenue"`
	OrdersCount  int             `json:"orders_count"`
	AverageOrder float64         `json:"average_order"`
	Growth       float64         `json:"growth"`
}

type TopProductsResponse struct {
	Products []ProductRevenue `json:"products"`
}

// --- Widget type catalog (mirrors frontend platform types) ---

type ListWidgetTypesRequest struct {
	TenantID   string `json:"tenant_id"`
	ModuleCode string `json:"module_code,omitempty"`
}

type WidgetTypeDTO struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	DefaultSize string `json:"default_size"`
	ModuleCode  string `json:"module_code,omitempty"`
}

type ListWidgetTypesResponse struct {
	Types []WidgetTypeDTO `json:"types"`
}

// --- Dashboard templates ---

type ListDashboardTemplatesRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id,omitempty"`
	DashboardKey string `json:"dashboard_key,omitempty"`
	Page         int    `json:"page,omitempty"`
	Size         int    `json:"size,omitempty"`
}

type DashboardTemplateDTO struct {
	ID           string         `json:"id"`
	CompanyID    string         `json:"company_id,omitempty"`
	DashboardKey string         `json:"dashboard_key"`
	Label        string         `json:"label"`
	Scope        string         `json:"scope"`
	RoleID       string         `json:"role_id,omitempty"`
	IsDefault    bool           `json:"is_default"`
	Layout       map[string]any `json:"layout,omitempty"`
}

type ListDashboardTemplatesResponse struct {
	Templates []DashboardTemplateDTO `json:"templates"`
}

type SaveDashboardTemplateRequest struct {
	TenantID     string         `json:"tenant_id"`
	CompanyID    string         `json:"company_id,omitempty"`
	ID           string         `json:"id,omitempty"`
	DashboardKey string         `json:"dashboard_key"`
	Label        string         `json:"label"`
	Scope        string         `json:"scope"`
	RoleID       string         `json:"role_id,omitempty"`
	IsDefault    bool           `json:"is_default"`
	Layout       map[string]any `json:"layout,omitempty"`
	UserID       string         `json:"user_id,omitempty"`
}

type SaveDashboardTemplateResponse struct {
	ID string `json:"id"`
}

// --- Widget instances ---

type WidgetInstanceDTO struct {
	ID                    string         `json:"id"`
	CompanyID             string         `json:"company_id,omitempty"`
	DashboardDefinitionID string         `json:"dashboard_definition_id,omitempty"`
	DashboardKey          string         `json:"dashboard_key"`
	WidgetTypeKey         string         `json:"widget_type_key"`
	Title                 string         `json:"title"`
	Config                map[string]any `json:"config"`
	SortOrder             int            `json:"sort_order"`
	DefaultSize           string         `json:"default_size,omitempty"`
	DefaultHeight         string         `json:"default_height,omitempty"`
	IsVisibleDefault      bool           `json:"is_visible_default"`
	Source                string         `json:"source"`
	DrillDown             map[string]any `json:"drill_down,omitempty"`
}

type SaveWidgetInstanceRequest struct {
	TenantID              string         `json:"tenant_id"`
	CompanyID             string         `json:"company_id,omitempty"`
	ID                    string         `json:"id,omitempty"`
	DashboardDefinitionID string         `json:"dashboard_definition_id,omitempty"`
	DashboardKey          string         `json:"dashboard_key"`
	WidgetTypeKey         string         `json:"widget_type_key"`
	Title                 string         `json:"title"`
	Config                map[string]any `json:"config"`
	DefaultSize           string         `json:"default_size,omitempty"`
	DefaultHeight         string         `json:"default_height,omitempty"`
	IsVisibleDefault      bool           `json:"is_visible_default"`
	DrillDown             map[string]any `json:"drill_down,omitempty"`
	UserID                string         `json:"user_id,omitempty"`
}

type SaveWidgetInstanceResponse struct {
	ID string `json:"id"`
}

type DeleteWidgetInstanceRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id,omitempty"`
	ID        string `json:"id"`
}

type DeleteWidgetInstanceResponse struct {
	OK bool `json:"ok"`
}

type ListWidgetInstancesRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id,omitempty"`
	DashboardKey string `json:"dashboard_key,omitempty"`
	Page         int    `json:"page,omitempty"`
	Size         int    `json:"size,omitempty"`
}

type ListWidgetInstancesResponse struct {
	Instances []WidgetInstanceDTO `json:"instances"`
}

type ResolveDashboardRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id,omitempty"`
	DashboardKey string `json:"dashboard_key"`
	UserID       string `json:"user_id,omitempty"`
	RoleID       string `json:"role_id,omitempty"`
}

type ResolveDashboardResponse struct {
	Instances []WidgetInstanceDTO `json:"instances"`
}

// --- Unified widget data query ---

type QueryWidgetDataRequest struct {
	TenantID      string         `json:"tenant_id"`
	CompanyID     string         `json:"company_id,omitempty"`
	WidgetTypeKey string         `json:"widget_type_key"`
	Config        map[string]any `json:"config"`
	Period        string         `json:"period,omitempty"`
}

type QueryWidgetDataResponse struct {
	Data any `json:"data"`
}

type QueryWidgetsDataRequest struct {
	TenantID  string                   `json:"tenant_id"`
	CompanyID string                   `json:"company_id,omitempty"`
	Widgets   []QueryWidgetDataRequest `json:"widgets"`
}

type QueryWidgetDataBatchItem struct {
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type QueryWidgetsDataResponse struct {
	Results []QueryWidgetDataBatchItem `json:"results"`
}

type AssignDashboardToRoleRequest struct {
	TenantID     string         `json:"tenant_id"`
	CompanyID    string         `json:"company_id,omitempty"`
	DashboardKey string         `json:"dashboard_key"`
	RoleID       string         `json:"role_id"`
	TemplateID   string         `json:"template_id,omitempty"`
	Label        string         `json:"label,omitempty"`
	IsDefault    bool           `json:"is_default"`
	Layout       map[string]any `json:"layout,omitempty"`
	UserID       string         `json:"user_id,omitempty"`
}

type AssignDashboardToRoleResponse struct {
	ID string `json:"id"`
}
