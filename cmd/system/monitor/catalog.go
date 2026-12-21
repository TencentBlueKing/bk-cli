/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - bk-cli (BlueKing - Cli) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *     http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package monitor

import (
	_ "embed"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"

	json "github.com/goccy/go-json"
)

// tools.json is a reviewed snapshot of Monitor read-only HTTP operations. Execution still fetches no local
// authority from it: the server validates arguments, resources and permissions on every request.
//
//go:embed catalog/tools.json
var catalogJSON []byte

// Config actions never enter the read executor, Profile presets or automatic probes.
//
//go:embed catalog/config.json
var configJSON []byte

type catalog struct {
	Changes       []tool
	ByChange      map[string]tool
	Version       string            `json:"catalog_version"`
	Tools         []tool            `json:"tools"`
	Actions       map[string]string `json:"actions"`
	ResourceTypes map[string]string `json:"resource_types"`
}

type tool struct {
	ConfigAction  string              `json:"config_action,omitempty"`
	Endpoint      monitorapi.Endpoint `json:"endpoint"`
	Module        string              `json:"module"`
	Category      string              `json:"category"`
	Name          string              `json:"name"`
	Short         string              `json:"short"`
	Capabilities  []string            `json:"capabilities"`
	Prerequisites []string            `json:"prerequisites"`
	Params        []param             `json:"params"`
	Permission    permissionSpec      `json:"permission"`
}

// permissionSpec mirrors Unified MCP permission metadata. It explains which IAM actions are involved;
// it is never used as an authorization decision.
type permissionSpec struct {
	Mode   string        `json:"mode"`
	MCP    *iamAction    `json:"mcp,omitempty"`
	Native *nativeAction `json:"native,omitempty"`
}

type iamAction struct {
	SystemID     string `json:"system_id"`
	ActionID     string `json:"action_id"`
	ResourceType string `json:"resource_type"`
	ResourceArg  string `json:"resource_arg,omitempty"`
}

type nativeAction struct {
	iamAction
	Conditional *conditionalAction `json:"conditional,omitempty"`
}

type conditionalAction struct {
	iamAction
	When string `json:"when"`
}

type param struct {
	Nullable    bool     `json:"nullable,omitempty"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Items       string   `json:"items,omitempty"`
	Required    bool     `json:"required"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
	TimeUnit    string   `json:"time_unit,omitempty"`
}

type module struct {
	Name        string
	Category    string
	Description string
}

var modules = []module{
	{"space", "metadata", "Find business spaces and BCS clusters"},
	{"metric", "metrics", "Metric tables, metric fields, PromQL and SQL queries"},
	{"log", "log", "Log scenes, index sets, fields, search, context and analysis"},
	{"alert", "alert", "Alerts, alert events, targets and related strategies"},
	{"event", "event", "Event sources and event search"},
	{"apm", "apm", "APM applications, services, traces, LLM spans and profiling plans"},
	{"dashboard", "dashboard", "Dashboard tree, variables, details and configuration"},
	{"relation", "relation", "Resource relations"},
	{"alarm", "alert_handling", "Alarm strategies, shields, notice groups and action configs"},
	{"collect", "log_collection", "Log collectors, storage, index sets and ETL preview"},
	{"uptime", "uptime_check", "Uptime check nodes, tasks and deployment status"},
	{"collector", "metric_collection", "Metric plugins, collectors, ConfigMap and deployment status"},
	{"recording", "recording_rule", "Preview, configure and apply recording rules"},
	{"extract", "log_extract", "Log-extraction topology, hosts, paths and task state (read only)"},
}

func loadCatalog() (*catalog, map[string]tool, error) {
	var value catalog
	if err := json.Unmarshal(catalogJSON, &value); err != nil {
		return nil, nil, fmt.Errorf("invalid monitor tool catalog: %w", err)
	}
	byName := make(map[string]tool, len(value.Tools))
	known := map[string]struct{}{}
	for _, item := range modules {
		known[item.Name] = struct{}{}
	}
	for _, item := range value.Tools {
		if item.ConfigAction != "" || slices.Contains(item.Capabilities, "mutation") ||
			slices.Contains(item.Capabilities, "export") ||
			!strings.HasPrefix(item.Endpoint.Path, "/mcp/") ||
			strings.HasPrefix(item.Name, "whale_") ||
			(item.Endpoint.Method != http.MethodGet && item.Endpoint.Method != http.MethodPost) ||
			item.Endpoint.Path == "/mcp/execute_tool/" {
			return nil, nil, fmt.Errorf("invalid API route for %q", item.Name)
		}
		if _, ok := known[item.Module]; !ok {
			return nil, nil, fmt.Errorf("monitor tool %q has unknown module %q", item.Name, item.Module)
		}
		if _, exists := byName[item.Name]; exists {
			return nil, nil, fmt.Errorf("monitor tool %q is duplicated", item.Name)
		}
		byName[item.Name] = item
	}
	if err := json.Unmarshal(configJSON, &value.Changes); err != nil {
		return nil, nil, fmt.Errorf("invalid monitor configuration catalog: %w", err)
	}
	value.ByChange = make(map[string]tool, len(value.Changes))
	validName := regexp.MustCompile("^[a-z][a-z0-9_]+$")
	for _, item := range value.Changes {
		if _, ok := known[item.Module]; !ok || item.Category != moduleByName(item.Module).Category ||
			!validName.MatchString(item.Name) || strings.HasPrefix(item.Name, "whale_") ||
			!validConfigEndpoint(item) || item.ConfigAction == "" ||
			!slices.Equal(item.Capabilities, []string{"mutation"}) ||
			!hasParam(item, "bk_biz_id") || hasParam(item, "confirm") ||
			byName[item.Name].Name != "" || value.ByChange[item.Name].Name != "" {
			return nil, nil, fmt.Errorf("invalid monitor configuration tool %q", item.Name)
		}
		value.ByChange[item.Name] = item
	}
	sort.Slice(value.Tools, func(i, j int) bool { return value.Tools[i].Name < value.Tools[j].Name })
	return &value, byName, nil
}

// Writes are bound to individual, user-authorized gateway resources.
func validConfigEndpoint(item tool) bool {
	endpoint := item.Endpoint
	return item.Name != "execute_tool" && endpoint.Path == "/mcp/"+item.Name+"/" &&
		endpoint.Method == http.MethodPost && len(endpoint.QueryParams) == 0 &&
		endpoint.Auth.UserVerifiedRequired && !endpoint.Auth.AppVerifiedRequired &&
		endpoint.Auth.ResourcePermissionRequired
}
