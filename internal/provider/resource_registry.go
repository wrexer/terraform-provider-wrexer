package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &RegistryResource{}
	_ resource.ResourceWithImportState = &RegistryResource{}
)

type RegistryResource struct {
	client *client.Client
}

type RegistryResourceModel struct {
	ID        types.String `tfsdk:"id"`
	Label     types.String `tfsdk:"label"`
	Host      types.String `tfsdk:"host"`
	Username  types.String `tfsdk:"username"`
	Token     types.String `tfsdk:"token"`
	CreatedAt types.String `tfsdk:"created_at"`
}

type apiRegistry struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Host      string `json:"host"`
	Username  string `json:"username"`
	CreatedAt string `json:"created_at"`
}

func NewRegistryResource() resource.Resource {
	return &RegistryResource{}
}

func (r *RegistryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry"
}

func (r *RegistryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages container registry credentials (Docker Hub, GHCR, GitLab, or custom) used to pull private images (/api/auth/registries).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Registry credential ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"label": schema.StringAttribute{
				Required:      true,
				Description:   "Friendly label (e.g., 'GHCR Prod').",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"host": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("docker.io"),
				Description:   "Registry host (e.g., 'docker.io', 'ghcr.io', 'registry.gitlab.com').",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"username": schema.StringAttribute{
				Required:      true,
				Description:   "Registry username.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"token": schema.StringAttribute{
				Required:      true,
				Sensitive:     true,
				Description:   "Registry access token/password (write-only; not returned by the API).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"created_at": schema.StringAttribute{
				Computed:    true,
				Description: "Creation timestamp.",
			},
		},
	}
}

func (r *RegistryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (r *RegistryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data RegistryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]string{
		"label":    data.Label.ValueString(),
		"host":     data.Host.ValueString(),
		"username": data.Username.ValueString(),
		"token":    data.Token.ValueString(),
	}
	var created apiRegistry
	if err := r.client.Do(ctx, http.MethodPost, "/auth/registries", payload, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create registry credential", err.Error())
		return
	}

	data.ID = types.StringValue(created.ID)
	data.Label = types.StringValue(created.Label)
	data.Host = types.StringValue(created.Host)
	data.Username = types.StringValue(created.Username)
	data.CreatedAt = types.StringValue(created.CreatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RegistryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data RegistryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var listResp struct {
		Registries []apiRegistry `json:"registries"`
	}
	if err := r.client.Do(ctx, http.MethodGet, "/auth/registries", nil, &listResp); err != nil {
		resp.Diagnostics.AddError("Failed to list registries", err.Error())
		return
	}

	for _, reg := range listResp.Registries {
		if reg.ID == data.ID.ValueString() {
			data.Label = types.StringValue(reg.Label)
			data.Host = types.StringValue(reg.Host)
			data.Username = types.StringValue(reg.Username)
			data.CreatedAt = types.StringValue(reg.CreatedAt)
			// Note: token is write-only on the API, so keep prior state value.
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}

	resp.State.RemoveResource(ctx)
}

func (r *RegistryResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Unsupported Update", "wrexer_registry attributes are immutable and require replacement.")
}

func (r *RegistryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data RegistryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/auth/registries/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete registry credential", err.Error())
	}
}

func (r *RegistryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
