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

// Package cmdb implements the CMDB system command and its Go-implemented actions.
package cmdb

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
	"github.com/TencentBlueKing/bk-cli/internal/utils"
)

const gatewayName = "bk-cmdb"

// HostIP identifies an IPv4 address within a CMDB cloud area.
type HostIP struct {
	IP      string
	CloudID int
}

type hostListCommandSpec struct {
	Name          string
	Short         string
	Example       string
	RequiresBizID bool
	Fields        []string
	Limit         int
	PathBuilder   func(bizID int) string
}

type transferHostsToSingleTargetSpec struct {
	Name    string
	Short   string
	Path    string
	Example string
}

func normalizeSupplierAccount(raw string) (string, error) {
	supplierAccount := strings.TrimSpace(raw)
	if supplierAccount == "" {
		return "", output.UserError(
			"invalid_argument",
			"supplier_account cannot be empty",
			"Use --supplier_account 0 or another non-empty supplier account",
		)
	}

	return supplierAccount, nil
}

func buildPagedSearchBody(bodyOverride, fieldsCSV string, limit int, condition map[string]any) (string, error) {
	if bodyOverride != "" {
		return bodyOverride, nil
	}
	if err := systemcmd.ValidatePositiveIntFlag("limit", limit); err != nil {
		return "", err
	}

	fields := utils.ParseCSVFields(fieldsCSV)
	if len(fields) == 0 {
		return "", output.UserError(
			"invalid_argument",
			"fields must include at least one non-empty field",
			"Use --fields bk_biz_id,bk_biz_name",
		)
	}

	payload := map[string]any{
		"fields": fields,
		"page": map[string]int{
			"start": 0,
			"limit": limit,
		},
	}
	if len(condition) > 0 {
		payload["condition"] = condition
	}

	return systemcmd.MarshalJSON(payload)
}

func buildHostQueryBody(
	bodyOverride string,
	fields []string,
	start, limit int,
	hostIPs []HostIP,
	sortBy string,
) (string, error) {
	if bodyOverride != "" {
		return bodyOverride, nil
	}
	if err := systemcmd.ValidateNonNegativeIntFlag("start", start); err != nil {
		return "", err
	}
	if err := systemcmd.ValidatePositiveIntFlag("limit", limit); err != nil {
		return "", err
	}

	page := map[string]any{"start": start, "limit": limit}
	if sortBy != "" {
		page["sort"] = sortBy
	}
	payload := map[string]any{"fields": fields, "page": page}
	if len(hostIPs) > 0 {
		payload["host_property_filter"] = buildHostPropertyFilter(hostIPs)
	}

	return systemcmd.MarshalJSON(payload)
}

func buildTransferHostsToSingleTargetBody(bodyOverride string, bizID int, hostIDsCSV string) (string, error) {
	if bodyOverride != "" {
		return bodyOverride, nil
	}
	if err := systemcmd.ValidatePositiveIntFlag("bk_biz_id", bizID); err != nil {
		return "", err
	}
	hostIDs, err := utils.ParseCSVInts(hostIDsCSV, "bk_host_ids", "Use --bk_host_ids 1,2,3")
	if err != nil {
		return "", err
	}

	return systemcmd.MarshalJSON(map[string]any{
		"bk_biz_id":  bizID,
		"bk_host_id": hostIDs,
	})
}

func newHostListCommand(spec hostListCommandSpec, deps systemcmd.BuildDeps) *cobra.Command {
	var (
		bizID      int
		hostIPsRaw string
		stage      string
		body       string
		headers    []string
	)

	cmd := &cobra.Command{
		Use:     spec.Name,
		Short:   spec.Short,
		Example: spec.Example,
		RunE: func(cmd *cobra.Command, args []string) error {
			if spec.RequiresBizID {
				if err := systemcmd.ValidatePositiveIntFlag("bk_biz_id", bizID); err != nil {
					return err
				}
			}

			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}

			var hostIPs []HostIP
			if body == "" && strings.TrimSpace(hostIPsRaw) != "" {
				hostIPs, err = parseHostIPs(hostIPsRaw, "host_ips")
				if err != nil {
					return err
				}
			}
			req, err := buildHostListRequest(spec, hostListInput{
				bizID: bizID, hostIPs: hostIPs, stage: stage, body: body, headers: headers,
			})
			if err != nil {
				return err
			}
			return systemcmd.ExecuteRequest(cmd, runtime, spec.Name, req, nil)
		},
	}

	if spec.RequiresBizID {
		cmd.Flags().IntVar(&bizID, "bk_biz_id", 0, "Business ID")
	}
	cmd.Flags().StringVar(
		&hostIPsRaw,
		"host_ips",
		"",
		"Comma-separated host IPs; use cloud:ip for non-zero cloud IDs",
	)
	systemcmd.AddCommonRequestFlags(cmd, &stage, &body, &headers)

	return cmd
}

type hostListInput struct {
	bizID   int
	hostIPs []HostIP
	start   int
	sortBy  string
	stage   string
	body    string
	headers []string
}

func buildHostListRequest(spec hostListCommandSpec, input hostListInput) (syslib.RequestSpec, error) {
	body, err := buildHostQueryBody(input.body, spec.Fields, input.start, spec.Limit, input.hostIPs, input.sortBy)
	if err != nil {
		return syslib.RequestSpec{}, err
	}
	return syslib.RequestSpec{
		GatewayName: gatewayName,
		Method:      "POST",
		Path:        spec.PathBuilder(input.bizID),
		BodyJSON:    body,
		Headers:     input.headers,
		Stage:       input.stage,
		AuthConfig: &syslib.AuthConfig{
			AppVerifiedRequired:        true,
			UserVerifiedRequired:       true,
			ResourcePermissionRequired: true,
		},
	}, nil
}

func newTransferHostsToSingleTargetCmd(
	spec transferHostsToSingleTargetSpec,
	deps systemcmd.BuildDeps,
) *cobra.Command {
	var (
		bizID      int
		hostIDsCSV string
		stage      string
		body       string
		headers    []string
	)

	cmd := &cobra.Command{
		Use:     spec.Name,
		Short:   spec.Short,
		Example: spec.Example,
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}

			bodyJSON, err := buildTransferHostsToSingleTargetBody(body, bizID, hostIDsCSV)
			if err != nil {
				return err
			}

			return systemcmd.ExecuteRequest(cmd, runtime, spec.Name, syslib.RequestSpec{
				GatewayName: gatewayName,
				Method:      "POST",
				Path:        spec.Path,
				BodyJSON:    bodyJSON,
				Headers:     headers,
				Stage:       stage,
				AuthConfig: &syslib.AuthConfig{
					AppVerifiedRequired:        true,
					UserVerifiedRequired:       true,
					ResourcePermissionRequired: true,
				},
			}, nil)
		},
	}

	cmd.Flags().IntVar(&bizID, "bk_biz_id", 0, "Business ID")
	cmd.Flags().StringVar(&hostIDsCSV, "bk_host_ids", "", "Comma-separated host IDs")
	systemcmd.AddCommonRequestFlags(cmd, &stage, &body, &headers)

	return cmd
}

// ParseHostIPs validates and deduplicates the host selectors used by business host lookup.
func ParseHostIPs(raw string) ([]HostIP, error) {
	return parseHostIPs(raw, "hosts")
}

func parseHostIPs(raw, flag string) ([]HostIP, error) {
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	if len(tokens) == 0 {
		return nil, output.UserError(
			"invalid_argument",
			flag+" must include at least one host entry",
			"Use --"+flag+" 10.0.0.1,27:10.0.0.2",
		)
	}

	hostIPs := make([]HostIP, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		hostIP, err := parseHostIPToken(token)
		if err != nil {
			return nil, output.UserError(
				"invalid_argument",
				fmt.Sprintf("%s contains an invalid host entry %q", flag, token),
				"Use --"+flag+" 10.0.0.1,27:10.0.0.2",
			)
		}
		key := fmt.Sprintf("%d:%s", hostIP.CloudID, hostIP.IP)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		hostIPs = append(hostIPs, hostIP)
	}

	return hostIPs, nil
}

func parseHostIPToken(token string) (HostIP, error) {
	if strings.Count(token, ":") == 0 {
		if !utils.IsIPv4(token) {
			return HostIP{}, fmt.Errorf("invalid IP")
		}
		return HostIP{IP: token, CloudID: 0}, nil
	}
	if strings.Count(token, ":") != 1 {
		return HostIP{}, fmt.Errorf("invalid cloud:ip format")
	}

	parts := strings.SplitN(token, ":", 2)
	cloudID, err := strconv.Atoi(parts[0])
	if err != nil || cloudID < 0 {
		return HostIP{}, fmt.Errorf("invalid cloud ID")
	}
	if !utils.IsIPv4(parts[1]) {
		return HostIP{}, fmt.Errorf("invalid IP")
	}
	return HostIP{IP: parts[1], CloudID: cloudID}, nil
}

func buildHostPropertyFilter(hostIPs []HostIP) map[string]any {
	groups := make(map[int][]string, len(hostIPs))
	for _, hostIP := range hostIPs {
		groups[hostIP.CloudID] = append(groups[hostIP.CloudID], hostIP.IP)
	}

	cloudIDs := make([]int, 0, len(groups))
	for cloudID := range groups {
		cloudIDs = append(cloudIDs, cloudID)
	}
	sort.Ints(cloudIDs)

	if len(cloudIDs) == 1 {
		cloudID := cloudIDs[0]
		return map[string]any{
			"condition": "AND",
			"rules": []map[string]any{
				{
					"field":    "bk_host_innerip",
					"operator": "in",
					"value":    groups[cloudID],
				},
				{
					"field":    "bk_cloud_id",
					"operator": "equal",
					"value":    cloudID,
				},
			},
		}
	}

	rules := make([]map[string]any, 0, len(cloudIDs))
	for _, cloudID := range cloudIDs {
		rules = append(rules, map[string]any{
			"condition": "AND",
			"rules": []map[string]any{
				{
					"field":    "bk_host_innerip",
					"operator": "in",
					"value":    groups[cloudID],
				},
				{
					"field":    "bk_cloud_id",
					"operator": "equal",
					"value":    cloudID,
				},
			},
		})
	}

	return map[string]any{
		"condition": "OR",
		"rules":     rules,
	}
}
