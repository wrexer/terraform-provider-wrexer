package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var _ datasource.DataSource = &BalanceDataSource{}

type BalanceDataSource struct {
	client *client.Client
}

type BalanceDataSourceModel struct {
	BalancePaise         types.Int64   `tfsdk:"balance_paise"`
	ReservedBalancePaise types.Int64   `tfsdk:"reserved_balance_paise"`
	BalanceINR           types.Float64 `tfsdk:"balance_inr"`
}

func NewBalanceDataSource() datasource.DataSource {
	return &BalanceDataSource{}
}

func (d *BalanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_balance"
}

func (d *BalanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the authenticated user's Wrexer prepaid wallet balance (GET /api/billing/balance).",
		Attributes: map[string]schema.Attribute{
			"balance_paise":          schema.Int64Attribute{Computed: true, Description: "Available wallet balance in paise."},
			"reserved_balance_paise": schema.Int64Attribute{Computed: true, Description: "Reserved 1-hour hold balance in paise."},
			"balance_inr":            schema.Float64Attribute{Computed: true, Description: "Available wallet balance in INR."},
		},
	}
}

func (d *BalanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *BalanceDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var apiResp struct {
		Balance         int64 `json:"balance"`
		ReservedBalance int64 `json:"reserved_balance"`
	}
	if err := d.client.Do(ctx, http.MethodGet, "/billing/balance", nil, &apiResp); err != nil {
		resp.Diagnostics.AddError("Failed to read Wrexer balance", err.Error())
		return
	}

	state := BalanceDataSourceModel{
		BalancePaise:         types.Int64Value(apiResp.Balance),
		ReservedBalancePaise: types.Int64Value(apiResp.ReservedBalance),
		BalanceINR:           types.Float64Value(float64(apiResp.Balance) / 100.0),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
