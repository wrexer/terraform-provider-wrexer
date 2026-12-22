package provider

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &AppResource{}
	_ resource.ResourceWithImportState = &AppResource{}
)

const redactedMask = "••••••••"

type AppResource struct {
	client *client.Client
}

type AppAutoscaleModel struct {
	MinReplicas types.Int64 `tfsdk:"min_replicas"`
	MaxReplicas types.Int64 `tfsdk:"max_replicas"`
	CPUTarget   types.Int64 `tfsdk:"cpu_target"`
}

type AppResourceModel struct {
	ID                  types.String       `tfsdk:"id"`
	Name                types.String       `tfsdk:"name"`
	Image               types.String       `tfsdk:"image"`
	Port                types.Int64        `tfsdk:"port"`
	PlanID              types.String       `tfsdk:"plan_id"`
	Replicas            types.Int64        `tfsdk:"replicas"`
	Env                 types.Map          `tfsdk:"env"`
	Command             types.List         `tfsdk:"command"`
	Args                types.List         `tfsdk:"args"`
	LoopbackBind        types.Bool         `tfsdk:"loopback_bind"`
	Alias               types.String       `tfsdk:"alias"`
	ConnectedDatabaseID types.String       `tfsdk:"connected_database_id"`
	Autoscale           *AppAutoscaleModel `tfsdk:"autoscale"`
	URL                 types.String       `tfsdk:"url"`
	AliasURL            types.String       `tfsdk:"alias_url"`
	Status              types.String       `tfsdk:"status"`
	InternalDNS         types.String       `tfsdk:"internal_dns"`
}

type apiEnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type apiApp struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Namespace      string      `json:"namespace"`
	Image          string      `json:"image"`
	URL            string      `json:"url"`
	Alias          *string     `json:"alias"`
	AliasURL       *string     `json:"alias_url"`
	PlanID         string      `json:"plan_id"`
	ContainerPort  int64       `json:"container_port"`
	Replicas       int64       `json:"replicas"`
	Env            []apiEnvVar `json:"env"`
	Command        []string    `json:"command"`
	Args           []string    `json:"args"`
	LoopbackBind   bool        `json:"loopback_bind"`
	Status         string      `json:"status"`
	ConnectedDBID  *string     `json:"connected_db_id"`
	HPAMinReplicas *int64      `json:"hpa_min_replicas"`
	HPAMaxReplicas *int64      `json:"hpa_max_replicas"`
	HPACPUTarget   *int64      `json:"hpa_cpu_target"`
}

func NewAppResource() resource.Resource {
	return &AppResource{}
}

func (r *AppResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (r *AppResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Wrexer Container App, orchestrating creation, image/env/replica updates, resizing, HPA autoscaling, subdomain alias, and database linking.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "App UUID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "Unique app name in your account.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"image": schema.StringAttribute{
				Required:    true,
				Description: "Container image reference (e.g., 'nginx:alpine' or 'ghcr.io/org/api:sha-abc1234').",
			},
			"port": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Description:   "Container HTTP port (1-65535). Auto-detected from the image when omitted.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"plan_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("p-small"),
				Description: "Compute plan ID (e.g., 'p-tiny', 'p-small', 'p-basic', 'p-medium'). Resized in-place on change.",
			},
			"replicas": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
				Description: "Number of pod replicas (1-10). Forced to 1 on 'p-tiny'.",
			},
			"env": schema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Environment variables injected into the container.",
			},
			"command": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Optional container entrypoint command override.",
			},
			"args": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Optional container command arguments override.",
			},
			"loopback_bind": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Enable the Nginx loopback proxy sidecar for apps that bind to 127.0.0.1.",
			},
			"alias": schema.StringAttribute{
				Optional:    true,
				Description: "Optional free *.wrexer.com subdomain alias (mutually exclusive with attaching a custom domain).",
			},
			"connected_database_id": schema.StringAttribute{
				Optional:    true,
				Description: "Optional wrexer_database ID to link via POST /api/apps/:id/connect-db (injects DATABASE_URL or S3_* env vars).",
			},
			"url": schema.StringAttribute{
				Computed:    true,
				Description: "Default public HTTPS URL assigned by Wrexer.",
			},
			"alias_url": schema.StringAttribute{
				Computed:    true,
				Description: "Public alias URL when 'alias' is set.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Current live status from Wrexer/Kubernetes.",
			},
			"internal_dns": schema.StringAttribute{
				Computed:    true,
				Description: "Private cluster DNS name for service-to-service calls.",
			},
		},
		Blocks: map[string]schema.Block{
			"autoscale": schema.SingleNestedBlock{
				Description: "Optional Kubernetes HorizontalPodAutoscaler configuration (paid plans only).",
				Attributes: map[string]schema.Attribute{
					"min_replicas": schema.Int64Attribute{Required: true, Description: "Minimum replicas (1-10)."},
					"max_replicas": schema.Int64Attribute{Required: true, Description: "Maximum replicas (min_replicas-10)."},
					"cpu_target":   schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(70), Description: "Target CPU utilization percentage (20-90)."},
				},
			},
		},
	}
}

func (r *AppResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func mapToEnvVars(ctx context.Context, m types.Map) ([]apiEnvVar, error) {
	if m.IsNull() || m.IsUnknown() {
		return nil, nil
	}
	raw := map[string]string{}
	if diags := m.ElementsAs(ctx, &raw, false); diags.HasError() {
		return nil, nil
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]apiEnvVar, 0, len(keys))
	for _, k := range keys {
		out = append(out, apiEnvVar{Name: k, Value: raw[k]})
	}
	return out, nil
}

func listToStrings(ctx context.Context, l types.List) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	if diags := l.ElementsAs(ctx, &out, false); diags.HasError() {
		return nil
	}
	return out
}

func (r *AppResource) fetchApp(ctx context.Context, id string) (*apiApp, error) {
	var app apiApp
	if err := r.client.Do(ctx, http.MethodGet, "/apps/"+id, nil, &app); err != nil {
		return nil, err
	}
	if app.Status == "deleted" {
		return nil, client.ErrNotFound
	}
	return &app, nil
}

func (r *AppResource) waitRunning(ctx context.Context, id string) (*apiApp, error) {
	var last *apiApp
	err := client.Poll(ctx, 3*time.Second, 2*time.Minute, func(pctx context.Context) (bool, error) {
		app, err := r.fetchApp(pctx, id)
		if err != nil {
			return false, err
		}
		last = app
		return app.Status == "running", nil
	})
	return last, err
}

func (r *AppResource) applyAppToState(ctx context.Context, api *apiApp, data *AppResourceModel, preserveEnv bool) {
	data.ID = types.StringValue(api.ID)
	data.Name = types.StringValue(api.Name)
	data.Image = types.StringValue(api.Image)
	if api.ContainerPort > 0 {
		data.Port = types.Int64Value(api.ContainerPort)
	} else if data.Port.IsUnknown() {
		data.Port = types.Int64Null()
	}
	if api.PlanID != "" {
		data.PlanID = types.StringValue(api.PlanID)
	}
	if api.Replicas > 0 {
		data.Replicas = types.Int64Value(api.Replicas)
	}
	data.LoopbackBind = types.BoolValue(api.LoopbackBind)
	data.URL = types.StringValue(api.URL)
	data.Status = types.StringValue(api.Status)

	shortID := strings.Split(api.ID, "-")[0]
	if api.Namespace != "" && shortID != "" {
		data.InternalDNS = types.StringValue("app-" + shortID + "." + api.Namespace + ".svc.cluster.local")
	} else {
		data.InternalDNS = types.StringNull()
	}

	if api.Alias != nil && *api.Alias != "" {
		data.Alias = types.StringValue(*api.Alias)
	} else {
		data.Alias = types.StringNull()
	}
	if api.AliasURL != nil && *api.AliasURL != "" {
		data.AliasURL = types.StringValue(*api.AliasURL)
	} else {
		data.AliasURL = types.StringNull()
	}

	if api.ConnectedDBID != nil && *api.ConnectedDBID != "" {
		data.ConnectedDatabaseID = types.StringValue(*api.ConnectedDBID)
	} else if !preserveEnv {
		data.ConnectedDatabaseID = types.StringNull()
	}

	if api.HPAMinReplicas != nil && api.HPAMaxReplicas != nil {
		cpu := int64(70)
		if api.HPACPUTarget != nil {
			cpu = *api.HPACPUTarget
		}
		data.Autoscale = &AppAutoscaleModel{
			MinReplicas: types.Int64Value(*api.HPAMinReplicas),
			MaxReplicas: types.Int64Value(*api.HPAMaxReplicas),
			CPUTarget:   types.Int64Value(cpu),
		}
	} else if preserveEnv {
		data.Autoscale = nil
	}

	// Build env map while preserving redacted secrets and ignoring backend-injected DB vars.
	prior := map[string]string{}
	if !data.Env.IsNull() && !data.Env.IsUnknown() {
		_ = data.Env.ElementsAs(ctx, &prior, false)
	}
	injected := map[string]bool{}
	if api.ConnectedDBID != nil && *api.ConnectedDBID != "" {
		injected["DATABASE_URL"] = true
		injected["S3_ENDPOINT"] = true
		injected["S3_ACCESS_KEY"] = true
		injected["S3_SECRET_KEY"] = true
	}

	merged := map[string]string{}
	for _, ev := range api.Env {
		if ev.Name == "" {
			continue
		}
		if injected[ev.Name] {
			if _, managed := prior[ev.Name]; !managed {
				continue
			}
		}
		if ev.Value == redactedMask {
			if prev, ok := prior[ev.Name]; ok {
				merged[ev.Name] = prev
				continue
			}
		}
		merged[ev.Name] = ev.Value
	}

	if len(merged) == 0 && (data.Env.IsNull() || !preserveEnv) {
		if data.Env.IsNull() {
			data.Env = types.MapNull(types.StringType)
		} else {
			mv, _ := types.MapValueFrom(ctx, types.StringType, merged)
			data.Env = mv
		}
	} else if len(merged) > 0 {
		mv, _ := types.MapValueFrom(ctx, types.StringType, merged)
		data.Env = mv
	}
}

func (r *AppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]any{
		"name":         data.Name.ValueString(),
		"image":        data.Image.ValueString(),
		"planId":       data.PlanID.ValueString(),
		"replicas":     data.Replicas.ValueInt64(),
		"loopbackBind": data.LoopbackBind.ValueBool(),
	}
	if !data.Port.IsNull() && !data.Port.IsUnknown() {
		payload["port"] = data.Port.ValueInt64()
	}
	if envVars, err := mapToEnvVars(ctx, data.Env); err == nil && len(envVars) > 0 {
		payload["env"] = envVars
	}
	if cmd := listToStrings(ctx, data.Command); len(cmd) > 0 {
		payload["command"] = cmd
	}
	if args := listToStrings(ctx, data.Args); len(args) > 0 {
		payload["args"] = args
	}
	if !data.Alias.IsNull() && !data.Alias.IsUnknown() && data.Alias.ValueString() != "" {
		payload["alias"] = data.Alias.ValueString()
	}

	var createResp struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		URL          string  `json:"url"`
		AliasURL     *string `json:"aliasUrl"`
		Status       string  `json:"status"`
		AliasWarning string  `json:"aliasWarning"`
	}
	if err := r.client.Do(ctx, http.MethodPost, "/apps", payload, &createResp); err != nil {
		resp.Diagnostics.AddError("Failed to create Wrexer app", err.Error())
		return
	}
	data.ID = types.StringValue(createResp.ID)
	data.URL = types.StringValue(createResp.URL)
	if createResp.AliasWarning != "" {
		resp.Diagnostics.AddWarning("Alias warning", createResp.AliasWarning)
	}

	// Link database if requested.
	if !data.ConnectedDatabaseID.IsNull() && !data.ConnectedDatabaseID.IsUnknown() && data.ConnectedDatabaseID.ValueString() != "" {
		err := r.client.Do(ctx, http.MethodPost, "/apps/"+createResp.ID+"/connect-db", map[string]string{
			"databaseId": data.ConnectedDatabaseID.ValueString(),
		}, nil)
		if err != nil {
			resp.Diagnostics.AddError("Failed to connect database to app", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}

	// Configure HPA if requested.
	if data.Autoscale != nil {
		err := r.client.Do(ctx, http.MethodPut, "/apps/"+createResp.ID+"/autoscale", map[string]any{
			"enabled":     true,
			"minReplicas": data.Autoscale.MinReplicas.ValueInt64(),
			"maxReplicas": data.Autoscale.MaxReplicas.ValueInt64(),
			"cpuTarget":   data.Autoscale.CPUTarget.ValueInt64(),
		}, nil)
		if err != nil {
			resp.Diagnostics.AddError("Failed to configure app autoscaling", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}

	live, err := r.fetchApp(ctx, createResp.ID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read created app", err.Error())
		return
	}
	r.applyAppToState(ctx, live, &data, false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	live, err := r.fetchApp(ctx, data.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read app", err.Error())
		return
	}

	r.applyAppToState(ctx, live, &data, true)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state AppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	// Ensure app is running if updating runtime deployment fields.
	if !plan.Image.Equal(state.Image) || !plan.Port.Equal(state.Port) || !plan.Env.Equal(state.Env) ||
		!plan.Command.Equal(state.Command) || !plan.Args.Equal(state.Args) ||
		!plan.Replicas.Equal(state.Replicas) || !plan.LoopbackBind.Equal(state.LoopbackBind) {
		current, err := r.fetchApp(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Failed to read app before update", err.Error())
			return
		}
		if current.Status != "running" {
			if _, err := r.waitRunning(ctx, id); err != nil {
				resp.Diagnostics.AddError("App must be running to update", "Wrexer requires an app to be running before updating image, port, env, command, args, or replicas: "+err.Error())
				return
			}
		}

		payload := map[string]any{
			"image":        plan.Image.ValueString(),
			"replicas":     plan.Replicas.ValueInt64(),
			"loopbackBind": plan.LoopbackBind.ValueBool(),
		}
		if !plan.Port.IsNull() && !plan.Port.IsUnknown() {
			payload["port"] = plan.Port.ValueInt64()
		}
		if envVars, err := mapToEnvVars(ctx, plan.Env); err == nil {
			if envVars == nil {
				envVars = []apiEnvVar{}
			}
			payload["env"] = envVars
		}
		if !plan.Command.Equal(state.Command) {
			payload["command"] = listToStrings(ctx, plan.Command)
		}
		if !plan.Args.Equal(state.Args) {
			payload["args"] = listToStrings(ctx, plan.Args)
		}

		if err := r.client.Do(ctx, http.MethodPut, "/apps/"+id, payload, nil); err != nil {
			resp.Diagnostics.AddError("Failed to update app", err.Error())
			return
		}
	}

	// Plan resize.
	if !plan.PlanID.Equal(state.PlanID) {
		if err := r.client.Do(ctx, http.MethodPost, "/apps/"+id+"/resize", map[string]string{"planId": plan.PlanID.ValueString()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to resize app", err.Error())
			return
		}
	}

	// Alias changes.
	if !plan.Alias.Equal(state.Alias) {
		if plan.Alias.IsNull() || plan.Alias.ValueString() == "" {
			if err := r.client.Do(ctx, http.MethodDelete, "/apps/"+id+"/alias", nil, nil); err != nil && !client.IsNotFound(err) {
				resp.Diagnostics.AddError("Failed to remove app alias", err.Error())
				return
			}
		} else {
			if err := r.client.Do(ctx, http.MethodPut, "/apps/"+id+"/alias", map[string]string{"slug": plan.Alias.ValueString()}, nil); err != nil {
				resp.Diagnostics.AddError("Failed to set app alias", err.Error())
				return
			}
		}
	}

	// Connected DB changes.
	if !plan.ConnectedDatabaseID.Equal(state.ConnectedDatabaseID) && !plan.ConnectedDatabaseID.IsNull() && plan.ConnectedDatabaseID.ValueString() != "" {
		if err := r.client.Do(ctx, http.MethodPost, "/apps/"+id+"/connect-db", map[string]string{"databaseId": plan.ConnectedDatabaseID.ValueString()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to connect database to app", err.Error())
			return
		}
	}

	// Autoscale (HPA) changes.
	if plan.Autoscale == nil && state.Autoscale != nil {
		if err := r.client.Do(ctx, http.MethodPut, "/apps/"+id+"/autoscale", map[string]any{"enabled": false}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to disable app autoscaling", err.Error())
			return
		}
	} else if plan.Autoscale != nil && (state.Autoscale == nil ||
		!plan.Autoscale.MinReplicas.Equal(state.Autoscale.MinReplicas) ||
		!plan.Autoscale.MaxReplicas.Equal(state.Autoscale.MaxReplicas) ||
		!plan.Autoscale.CPUTarget.Equal(state.Autoscale.CPUTarget)) {
		if err := r.client.Do(ctx, http.MethodPut, "/apps/"+id+"/autoscale", map[string]any{
			"enabled":     true,
			"minReplicas": plan.Autoscale.MinReplicas.ValueInt64(),
			"maxReplicas": plan.Autoscale.MaxReplicas.ValueInt64(),
			"cpuTarget":   plan.Autoscale.CPUTarget.ValueInt64(),
		}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to update app autoscaling", err.Error())
			return
		}
	}

	live, err := r.fetchApp(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Failed to refresh app after update", err.Error())
		return
	}
	r.applyAppToState(ctx, live, &plan, false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/apps/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete app", err.Error())
	}
}

func (r *AppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
