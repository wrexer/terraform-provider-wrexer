package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &VMResource{}
	_ resource.ResourceWithImportState = &VMResource{}
)

type VMResource struct {
	client *client.Client
}

type VMResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	PlanID       types.String `tfsdk:"plan_id"`
	OSID         types.String `tfsdk:"os_id"`
	DiskSizeGB   types.Int64  `tfsdk:"disk_size_gb"`
	SnapshotID   types.String `tfsdk:"snapshot_id"`
	SSHPublicKey types.String `tfsdk:"ssh_public_key"`
	HTTPPort     types.Int64  `tfsdk:"http_port"`
	Alias        types.String `tfsdk:"alias"`
	Status       types.String `tfsdk:"status"`
	Username     types.String `tfsdk:"username"`
	SSHHost      types.String `tfsdk:"ssh_host"`
	SSHPort      types.Int64  `tfsdk:"ssh_port"`
	SSHCommand   types.String `tfsdk:"ssh_command"`
	PrivateKey   types.String `tfsdk:"private_key"`
	URL          types.String `tfsdk:"url"`
	AliasURL     types.String `tfsdk:"alias_url"`
	HostID       types.String `tfsdk:"host_id"`
}

type apiVM struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PlanID     string  `json:"plan_id"`
	OSID       string  `json:"os_id"`
	DiskSizeGB int64   `json:"disk_size_gb"`
	SnapshotID *string `json:"vm_snapshot_id"`
	HTTPPort   int64   `json:"http_port"`
	Alias      *string `json:"alias"`
	AliasURL   *string `json:"alias_url"`
	URL        string  `json:"url"`
	Status     string  `json:"status"`
	Username   string  `json:"username"`
	SSHHost    *string `json:"ssh_host"`
	SSHPort    *int64  `json:"ssh_port"`
	SSHCommand *string `json:"ssh_command"`
	PrivateKey string  `json:"private_key"`
	VMHostID   string  `json:"vm_host_id"`
}

func NewVMResource() resource.Resource {
	return &VMResource{}
}

func (r *VMResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (r *VMResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a persistent Firecracker KVM MicroVM on Wrexer (/api/vms).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "MicroVM UUID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "VM name (2-24 lowercase letters, digits, hyphens).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"plan_id": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("vm-micro"),
				Description:   "VM plan ID ('vm-micro', 'vm-small', 'vm-medium').",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"os_id": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("ubuntu-24.04"),
				Description:   "OS image ID ('ubuntu-24.04' or 'ubuntu-22.04').",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"disk_size_gb": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Default:       int64default.StaticInt64(5),
				Description:   "Persistent LVM root disk size in GiB (5-40).",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"snapshot_id": schema.StringAttribute{
				Optional:      true,
				Description:   "Optional snapshot ID to boot/clone the MicroVM from.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ssh_public_key": schema.StringAttribute{
				Optional:      true,
				Description:   "Optional SSH public key injected at boot. When omitted, Wrexer generates a managed key returned in 'private_key'.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"http_port": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(80),
				Description: "HTTP port inside the VM exposed via Wrexer HTTPS ingress. Updated in-place.",
			},
			"alias": schema.StringAttribute{
				Optional:    true,
				Description: "Optional free *.wrexer.com subdomain alias.",
			},
			"status":      schema.StringAttribute{Computed: true, Description: "Live VM status."},
			"username":    schema.StringAttribute{Computed: true, Description: "Default SSH user (e.g., 'ubuntu')."},
			"ssh_host":    schema.StringAttribute{Computed: true, Description: "Public SSH hostname (ideal for Ansible inventories)."},
			"ssh_port":    schema.Int64Attribute{Computed: true, Description: "Public SSH NodePort (ideal for Ansible ansible_port)."},
			"ssh_command": schema.StringAttribute{Computed: true, Description: "Ready-to-run SSH command."},
			"private_key": schema.StringAttribute{Computed: true, Sensitive: true, Description: "Managed SSH private key when available."},
			"url":         schema.StringAttribute{Computed: true, Description: "Default HTTPS URL."},
			"alias_url":   schema.StringAttribute{Computed: true, Description: "Alias HTTPS URL when set."},
			"host_id":     schema.StringAttribute{Computed: true, Description: "Placement host ID (volumes must share the same host_id to attach)."},
		},
	}
}

func (r *VMResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func applyVMToState(vm apiVM, data *VMResourceModel) {
	data.ID = types.StringValue(vm.ID)
	data.Name = types.StringValue(vm.Name)
	data.PlanID = types.StringValue(vm.PlanID)
	data.OSID = types.StringValue(vm.OSID)
	data.DiskSizeGB = types.Int64Value(vm.DiskSizeGB)
	data.HTTPPort = types.Int64Value(vm.HTTPPort)
	data.Status = types.StringValue(vm.Status)
	data.Username = types.StringValue(vm.Username)
	data.URL = types.StringValue(vm.URL)
	data.HostID = types.StringValue(vm.VMHostID)
	if vm.SnapshotID != nil && *vm.SnapshotID != "" {
		data.SnapshotID = types.StringValue(*vm.SnapshotID)
	}
	if vm.Alias != nil && *vm.Alias != "" {
		data.Alias = types.StringValue(*vm.Alias)
	} else {
		data.Alias = types.StringNull()
	}
	if vm.AliasURL != nil && *vm.AliasURL != "" {
		data.AliasURL = types.StringValue(*vm.AliasURL)
	} else {
		data.AliasURL = types.StringNull()
	}
	if vm.SSHHost != nil && *vm.SSHHost != "" {
		data.SSHHost = types.StringValue(*vm.SSHHost)
	} else {
		data.SSHHost = types.StringNull()
	}
	if vm.SSHPort != nil {
		data.SSHPort = types.Int64Value(*vm.SSHPort)
	} else {
		data.SSHPort = types.Int64Null()
	}
	if vm.SSHCommand != nil && *vm.SSHCommand != "" {
		data.SSHCommand = types.StringValue(*vm.SSHCommand)
	} else {
		data.SSHCommand = types.StringNull()
	}
	if vm.PrivateKey != "" {
		data.PrivateKey = types.StringValue(vm.PrivateKey)
	}
}

func (r *VMResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data VMResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]any{
		"name":       data.Name.ValueString(),
		"planId":     data.PlanID.ValueString(),
		"osId":       data.OSID.ValueString(),
		"diskSizeGb": data.DiskSizeGB.ValueInt64(),
		"httpPort":   data.HTTPPort.ValueInt64(),
	}
	if !data.SSHPublicKey.IsNull() && !data.SSHPublicKey.IsUnknown() {
		payload["sshPublicKey"] = data.SSHPublicKey.ValueString()
	}
	if !data.SnapshotID.IsNull() && !data.SnapshotID.IsUnknown() && data.SnapshotID.ValueString() != "" {
		payload["snapshotId"] = data.SnapshotID.ValueString()
	}

	var created apiVM
	if err := r.client.Do(ctx, http.MethodPost, "/vms", payload, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create MicroVM", err.Error())
		return
	}
	applyVMToState(created, &data)

	if !data.Alias.IsNull() && !data.Alias.IsUnknown() && data.Alias.ValueString() != "" {
		if err := r.client.Do(ctx, http.MethodPut, "/vms/"+created.ID+"/alias", map[string]string{"slug": data.Alias.ValueString()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to set MicroVM alias", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
		var refreshed apiVM
		if err := r.client.Do(ctx, http.MethodGet, "/vms/"+created.ID, nil, &refreshed); err == nil {
			applyVMToState(refreshed, &data)
		}
	}

	if data.PrivateKey.IsNull() || data.PrivateKey.IsUnknown() {
		data.PrivateKey = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *VMResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data VMResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var vm apiVM
	if err := r.client.Do(ctx, http.MethodGet, "/vms/"+data.ID.ValueString(), nil, &vm); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read MicroVM", err.Error())
		return
	}
	if vm.Status == "deleted" {
		resp.State.RemoveResource(ctx)
		return
	}
	applyVMToState(vm, &data)

	if data.PrivateKey.IsNull() || data.PrivateKey.ValueString() == "" {
		var keyResp struct {
			PrivateKey string `json:"private_key"`
		}
		if err := r.client.Do(ctx, http.MethodGet, "/vms/"+data.ID.ValueString()+"/ssh-key", nil, &keyResp); err == nil && keyResp.PrivateKey != "" {
			data.PrivateKey = types.StringValue(keyResp.PrivateKey)
		} else {
			data.PrivateKey = types.StringNull()
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *VMResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state VMResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if !plan.HTTPPort.Equal(state.HTTPPort) {
		if err := r.client.Do(ctx, http.MethodPatch, "/vms/"+id+"/port", map[string]int64{"httpPort": plan.HTTPPort.ValueInt64()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to update MicroVM HTTP port", err.Error())
			return
		}
	}
	if !plan.Alias.Equal(state.Alias) {
		if plan.Alias.IsNull() || plan.Alias.ValueString() == "" {
			if err := r.client.Do(ctx, http.MethodDelete, "/vms/"+id+"/alias", nil, nil); err != nil && !client.IsNotFound(err) {
				resp.Diagnostics.AddError("Failed to remove MicroVM alias", err.Error())
				return
			}
		} else {
			if err := r.client.Do(ctx, http.MethodPut, "/vms/"+id+"/alias", map[string]string{"slug": plan.Alias.ValueString()}, nil); err != nil {
				resp.Diagnostics.AddError("Failed to set MicroVM alias", err.Error())
				return
			}
		}
	}

	var vm apiVM
	if err := r.client.Do(ctx, http.MethodGet, "/vms/"+id, nil, &vm); err != nil {
		resp.Diagnostics.AddError("Failed to refresh MicroVM", err.Error())
		return
	}
	plan.PrivateKey = state.PrivateKey
	applyVMToState(vm, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *VMResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data VMResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/vms/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete MicroVM", err.Error())
	}
}

func (r *VMResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
