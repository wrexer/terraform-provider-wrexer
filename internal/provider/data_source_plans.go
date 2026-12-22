package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var _ datasource.DataSource = &PlansDataSource{}

type PlansDataSource struct {
	client *client.Client
}

type PlanItemModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	CPU          types.String `tfsdk:"cpu"`
	Memory       types.String `tfsdk:"memory"`
	Storage      types.String `tfsdk:"storage"`
	Runtime      types.String `tfsdk:"runtime"`
	PricePerHour types.Int64  `tfsdk:"price_per_hour"`
	ComingSoon   types.Bool   `tfsdk:"coming_soon"`
}

type PlansDataSourceModel struct {
	RuntimeFilter types.String    `tfsdk:"runtime"`
	Plans         []PlanItemModel `tfsdk:"plans"`
}

func NewPlansDataSource() datasource.DataSource {
	return &PlansDataSource{}
}

func (d *PlansDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plans"
}

func (d *PlansDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists available Wrexer compute, database, MicroVM, and Kubernetes plans (GET /api/billing/plans).",
		Attributes: map[string]schema.Attribute{
			"runtime": schema.StringAttribute{
				Optional:    true,
				Description: "Optional exact runtime filter (e.g., 'runc', 'kata', 'firecracker', 'vcluster-runc', 'firecracker-k8s').",
			},
			"plans": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Matching plans sorted by hourly price.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":             schema.StringAttribute{Computed: true, Description: "Plan identifier (e.g., 'p-tiny', 'p-small', 'db-small', 'vm-micro', 'vc-starter')."},
						"name":           schema.StringAttribute{Computed: true, Description: "Human-readable plan name."},
						"cpu":            schema.StringAttribute{Computed: true, Description: "CPU allocation (e.g., '500m')."},
						"memory":         schema.StringAttribute{Computed: true, Description: "Memory allocation (e.g., '512Mi')."},
						"storage":        schema.StringAttribute{Computed: true, Description: "Included storage allocation, if any."},
						"runtime":        schema.StringAttribute{Computed: true, Description: "Underlying runtime class."},
						"price_per_hour": schema.Int64Attribute{Computed: true, Description: "Hourly price in integer paise (INR × 100)."},
						"coming_soon":    schema.BoolAttribute{Computed: true, Description: "Whether the plan is currently gated/unavailable."},
					},
				},
			},
		},
	}
}

func (d *PlansDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *PlansDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data PlansDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var apiPlans []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		CPU          string `json:"cpu"`
		Memory       string `json:"memory"`
		Storage      string `json:"storage"`
		Runtime      string `json:"runtime"`
		PricePerHour int64  `json:"price_per_hour"`
		ComingSoon   bool   `json:"coming_soon"`
	}
	if err := d.client.Do(ctx, http.MethodGet, "/billing/plans", nil, &apiPlans); err != nil {
		resp.Diagnostics.AddError("Failed to list Wrexer plans", err.Error())
		return
	}

	filter := data.RuntimeFilter.ValueString()
	plans := make([]PlanItemModel, 0, len(apiPlans))
	for _, p := range apiPlans {
		if filter != "" && p.Runtime != filter {
			continue
		}
		plans = append(plans, PlanItemModel{
			ID:           types.StringValue(p.ID),
			Name:         types.StringValue(p.Name),
			CPU:          types.StringValue(p.CPU),
			Memory:       types.StringValue(p.Memory),
			Storage:      types.StringValue(p.Storage),
			Runtime:      types.StringValue(p.Runtime),
			PricePerHour: types.Int64Value(p.PricePerHour),
			ComingSoon:   types.BoolValue(p.ComingSoon),
		})
	}

	data.Plans = plans
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
