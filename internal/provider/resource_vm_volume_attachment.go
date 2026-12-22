package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var _ resource.Resource = &VMVolumeAttachmentResource{}

type VMVolumeAttachmentResource struct {
	client *client.Client
}

type VMVolumeAttachmentResourceModel struct {
	ID            types.String `tfsdk:"id"`
	VolumeID      types.String `tfsdk:"volume_id"`
	VMID          types.String `tfsdk:"vm_id"`
	ManageVMPower types.Bool   `tfsdk:"manage_vm_power"`
}

func NewVMVolumeAttachmentResource() resource.Resource {
	return &VMVolumeAttachmentResource{}
}

func (r *VMVolumeAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_volume_attachment"
}

func (r *VMVolumeAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches a persistent LVM data volume to a Firecracker MicroVM (auto-mounted at /mnt/data).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Composite identifier (<volume_id>:<vm_id>).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"volume_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the wrexer_vm_volume to attach.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"vm_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the target wrexer_vm.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"manage_vm_power": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Wrexer requires a VM to be stopped before attaching/detaching volumes. When true, Terraform stops the VM automatically and restarts it afterward if it was running.",
			},
		},
	}
}

func (r *VMVolumeAttachmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (r *VMVolumeAttachmentResource) ensureVMStopped(ctx context.Context, vmID string, managePower bool) (bool, error) {
	var vm apiVM
	if err := r.client.Do(ctx, http.MethodGet, "/vms/"+vmID, nil, &vm); err != nil {
		return false, err
	}
	if vm.Status == "stopped" || vm.Status == "deleted" {
		return false, nil
	}
	if !managePower {
		return false, nil
	}
	if err := r.client.Do(ctx, http.MethodPost, "/vms/"+vmID+"/stop", map[string]any{}, nil); err != nil {
		return false, err
	}
	return true, nil
}

func (r *VMVolumeAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data VMVolumeAttachmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	volID := data.VolumeID.ValueString()
	vmID := data.VMID.ValueString()

	wasRunning, err := r.ensureVMStopped(ctx, vmID, data.ManageVMPower.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Failed to prepare MicroVM for volume attach", err.Error())
		return
	}

	if err := r.client.Do(ctx, http.MethodPost, "/vm-volumes/"+volID+"/attach", map[string]string{"vmId": vmID}, nil); err != nil {
		if wasRunning {
			_ = r.client.Do(ctx, http.MethodPost, "/vms/"+vmID+"/start", map[string]any{}, nil)
		}
		resp.Diagnostics.AddError("Failed to attach volume to MicroVM", err.Error())
		return
	}

	if wasRunning {
		if err := r.client.Do(ctx, http.MethodPost, "/vms/"+vmID+"/start", map[string]any{}, nil); err != nil {
			resp.Diagnostics.AddWarning("Volume attached, but failed to restart MicroVM", err.Error())
		}
	}

	data.ID = types.StringValue(volID + ":" + vmID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *VMVolumeAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data VMVolumeAttachmentResourceModel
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
		if v.ID == data.VolumeID.ValueString() && v.Status != "deleted" && v.AttachedVMID != nil && *v.AttachedVMID == data.VMID.ValueString() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *VMVolumeAttachmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan VMVolumeAttachmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *VMVolumeAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data VMVolumeAttachmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	volID := data.VolumeID.ValueString()
	vmID := data.VMID.ValueString()

	wasRunning, err := r.ensureVMStopped(ctx, vmID, data.ManageVMPower.ValueBool())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to prepare MicroVM for volume detach", err.Error())
		return
	}

	if err := r.client.Do(ctx, http.MethodPost, "/vm-volumes/"+volID+"/detach", map[string]any{}, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to detach volume from MicroVM", err.Error())
		return
	}

	if wasRunning {
		if err := r.client.Do(ctx, http.MethodPost, "/vms/"+vmID+"/start", map[string]any{}, nil); err != nil {
			resp.Diagnostics.AddWarning("Volume detached, but failed to restart MicroVM", err.Error())
		}
	}
}
