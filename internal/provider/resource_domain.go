package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &DomainResource{}
	_ resource.ResourceWithImportState = &DomainResource{}
)

type DomainResource struct {
	client *client.Client
}

type DomainResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Domain            types.String `tfsdk:"domain"`
	AppID             types.String `tfsdk:"app_id"`
	Verify            types.Bool   `tfsdk:"verify"`
	Verified          types.Bool   `tfsdk:"verified"`
	VerificationToken types.String `tfsdk:"verification_token"`
	ARecordValue      types.String `tfsdk:"a_record_value"`
	TXTHost           types.String `tfsdk:"txt_host"`
	TXTValue          types.String `tfsdk:"txt_value"`
}

type apiDomain struct {
	ID                string  `json:"id"`
	Domain            string  `json:"domain"`
	AssignedAppID     *string `json:"assigned_app_id"`
	Verified          bool    `json:"verified"`
	VerificationToken string  `json:"verification_token"`
	DNS               struct {
		ARecordValue string `json:"a_record_value"`
		TXTHost      string `json:"txt_host"`
		TXTValue     string `json:"txt_value"`
	} `json:"dns"`
}

func NewDomainResource() resource.Resource {
	return &DomainResource{}
}

func (r *DomainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (r *DomainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Registers a custom domain on Wrexer, exposes its DNS verification records, and optionally verifies and attaches it to an App or MicroVM (/api/domains).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Domain ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "Fully qualified custom domain name (e.g., 'api.example.com').",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"app_id": schema.StringAttribute{
				Optional:    true,
				Description: "ID of an App or MicroVM to attach this verified domain to. Remember: a workload can have either a custom domain or an alias, not both.",
			},
			"verify": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "When true, Terraform calls POST /api/domains/:id/verify after DNS records are configured.",
			},
			"verified": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether DNS ownership has been verified.",
			},
			"verification_token": schema.StringAttribute{
				Computed:    true,
				Description: "Unique ownership token for DNS verification.",
			},
			"a_record_value": schema.StringAttribute{
				Computed:    true,
				Description: "Target IPv4 address for the DNS A record.",
			},
			"txt_host": schema.StringAttribute{
				Computed:    true,
				Description: "DNS TXT verification record host (_wrexer-verify.<domain>).",
			},
			"txt_value": schema.StringAttribute{
				Computed:    true,
				Description: "DNS TXT verification record value (wrexer-verify=<token>).",
			},
		},
	}
}

func (r *DomainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func applyDomainToState(d apiDomain, data *DomainResourceModel) {
	data.ID = types.StringValue(d.ID)
	data.Domain = types.StringValue(d.Domain)
	if d.AssignedAppID != nil && *d.AssignedAppID != "" {
		data.AppID = types.StringValue(*d.AssignedAppID)
	} else {
		data.AppID = types.StringNull()
	}
	data.Verified = types.BoolValue(d.Verified)
	data.VerificationToken = types.StringValue(d.VerificationToken)
	data.ARecordValue = types.StringValue(d.DNS.ARecordValue)
	data.TXTHost = types.StringValue(d.DNS.TXTHost)
	data.TXTValue = types.StringValue(d.DNS.TXTValue)
}

func (r *DomainResource) fetchDomain(ctx context.Context, id string) (*apiDomain, error) {
	var listResp struct {
		Domains []apiDomain `json:"domains"`
	}
	if err := r.client.Do(ctx, http.MethodGet, "/domains", nil, &listResp); err != nil {
		return nil, err
	}
	for i := range listResp.Domains {
		if listResp.Domains[i].ID == id {
			return &listResp.Domains[i], nil
		}
	}
	return nil, client.ErrNotFound
}

func (r *DomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var created apiDomain
	if err := r.client.Do(ctx, http.MethodPost, "/domains", map[string]string{"domain": data.Domain.ValueString()}, &created); err != nil {
		resp.Diagnostics.AddError("Failed to add domain", err.Error())
		return
	}
	applyDomainToState(created, &data)

	if data.Verify.ValueBool() && !created.Verified {
		var verifyResp struct {
			Verified bool      `json:"verified"`
			Domain   apiDomain `json:"domain"`
		}
		if err := r.client.Do(ctx, http.MethodPost, "/domains/"+created.ID+"/verify", nil, &verifyResp); err != nil {
			resp.Diagnostics.AddError("Domain DNS verification failed", err.Error())
			// Save state so the created domain isn't orphaned in Terraform.
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
		applyDomainToState(verifyResp.Domain, &data)
	}

	if !data.AppID.IsNull() && !data.AppID.IsUnknown() && data.AppID.ValueString() != "" {
		appID := data.AppID.ValueString()
		if err := r.client.Do(ctx, http.MethodPut, "/domains/"+created.ID+"/assign", map[string]any{"appId": appID}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to assign domain to workload", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
		data.AppID = types.StringValue(appID)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dom, err := r.fetchDomain(ctx, data.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read domain", err.Error())
		return
	}

	applyDomainToState(*dom, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state DomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if plan.Verify.ValueBool() && !state.Verified.ValueBool() {
		var verifyResp struct {
			Domain apiDomain `json:"domain"`
		}
		if err := r.client.Do(ctx, http.MethodPost, "/domains/"+id+"/verify", nil, &verifyResp); err != nil {
			resp.Diagnostics.AddError("Domain DNS verification failed", err.Error())
			return
		}
		applyDomainToState(verifyResp.Domain, &plan)
	}

	if !plan.AppID.Equal(state.AppID) {
		var target any
		if !plan.AppID.IsNull() && !plan.AppID.IsUnknown() && plan.AppID.ValueString() != "" {
			target = plan.AppID.ValueString()
		}
		if err := r.client.Do(ctx, http.MethodPut, "/domains/"+id+"/assign", map[string]any{"appId": target}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to update domain assignment", err.Error())
			return
		}
	}

	dom, err := r.fetchDomain(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Failed to refresh domain after update", err.Error())
		return
	}
	applyDomainToState(*dom, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/domains/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete domain", err.Error())
	}
}

func (r *DomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
