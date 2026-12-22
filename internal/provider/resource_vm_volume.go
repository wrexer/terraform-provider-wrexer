package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &VMVolumeResource{}
	_ resource.ResourceWithImportState = &VMVolumeResource{}
)

type VMVolumeResource struct {
	client *client.Client
}

type VMVolumeResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	SizeGB       types.Int64  `tfsdk:"size_gb"`
	LVName       types.String `tfsdk:"lv_name"`
	HostID       types.String `tfsdk:"host_id"`
	Status       types.String `tfsdk:"status"`
	AttachedVMID types.String `tfsdk:"attached_vm_id"`
}

type apiVMVolume struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	SizeGB       int64   `json:"size_gb"`
	LVName       string  `json:"lv_name"`
	VMHostID     string  `json:"vm_host_id"`
	Status       string  `json:"status"`
	AttachedVMID *string `json:"attached_vm_id"`
}

func NewVMVolumeResource() resource.Resource {
	return &VMVolumeResource{}
}

func (r *VMVolumeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_volume"
}

func (r *VMVolumeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a persistent LVM data volume for Wrexer Firecracker MicroVMs (/api/vm-volumes). Attach via wrexer_vm_volume_attachment.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Volume UUID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "Volume name (2-32 chars).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"size_gb": schema.Int64Attribute{
				Required:      true,
				Description:   "Volume size in GiB (1-40).",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"lv_name":        schema.StringAttribute{Computed: true, Description: "Underlying LVM volume name."},
			"host_id":        schema.StringAttribute{Computed: true, Description: "Placement host ID."},
			"status":         schema.StringAttribute{Computed: true, Description: "Volume status ('available' or 'attached')."},
			"attached_vm_id": schema.StringAttribute{Computed: true, Description: "Attached MicroVM ID, if any."},
		},
	}
}

func (r *VMVolumeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func applyVolumeToState(v apiVMVolume, data *VMVolumeResourceModel) {
	data.ID = types.StringValue(v.ID)
	data.Name = types.StringValue(v.Name)
	data.SizeGB = types.Int64Value(v.SizeGB)
	data.LVName = types.StringValue(v.LVName)
	data.HostID = types.StringValue(v.VMHostID)
	data.Status = types.StringValue(v.Status)
	if v.AttachedVMID != nil && *v.AttachedVMID != "" {
		data.AttachedVMID = types.StringValue(*v.AttachedVMID)
	} else {
		data.AttachedVMID = types.StringNull()
	}
}

func (r *VMVolumeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data VMVolumeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]any{
		"name":   data.Name.ValueString(),
		"sizeGb": data.SizeGB.ValueInt64(),
	}
	var created apiVMVolume
	if err := r.client.Do(ctx, http.MethodPost, "/vm-volumes", payload, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create VM volume", err.Error())
		return
	}

	applyVolumeToState(created, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *VMVolumeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data VMVolumeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var list []apiVMVolume
	if err := r.client.Do(ctx, http.MethodGet, "/vm-volumes", nil, &list); err != nil {
		resp.Diagnostics.AddError("Failed to list VM volumes", err.Error())
		return
	}
	for _, v := range list {
		if v.ID == data.ID.ValueString() && v.Status != "deleted" {
			applyVolumeToState(v, &data)
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *VMVolumeResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Unsupported Update", "wrexer_vm_volume attributes are immutable and require replacement.")
}

func (r *VMVolumeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data VMVolumeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/vm-volumes/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete VM volume", err.Error())
	}
}

func (r *VMVolumeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
