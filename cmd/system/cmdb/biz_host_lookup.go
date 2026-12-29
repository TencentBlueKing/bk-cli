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

package cmdb

import (
	"encoding/json"
	"fmt"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

// BizHost identifies a host returned by the CMDB business host API.
type BizHost struct {
	ID int64
	HostIP
}

// BizHostLookup contains the complete result set or the first request preview.
type BizHostLookup struct {
	Hosts   []BizHost
	Preview *output.Envelope
}

// LookupBizHosts queries all pages of the CMDB business host API using a host filter.
// A successful lookup can include fewer or more rows than the input. Callers decide
// whether that result satisfies their workflow.
func LookupBizHosts(runtime *syslib.Runtime, bizID int, hosts []HostIP, stage string) (*BizHostLookup, error) {
	if bizID <= 0 || len(hosts) == 0 {
		return nil, output.UserError(
			"invalid_argument",
			"a positive business ID and at least one host are required",
			"Check --biz and --hosts",
		)
	}

	const maxPages = 1000
	spec := bizHostListSpec()
	input := hostListInput{bizID: bizID, hostIPs: hosts, stage: stage, sortBy: "bk_host_id"}
	var matched []BizHost
	total := -1
	for range maxPages {
		req, err := buildHostListRequest(spec, input)
		if err != nil {
			return nil, err
		}
		result, err := syslib.ExecuteRequest(runtime, req)
		if err != nil {
			return nil, err
		}
		if runtime.DryRun {
			return &BizHostLookup{Preview: result.Envelope}, nil
		}

		count, page, err := decodeHostPage(result.Envelope)
		if err != nil {
			return nil, err
		}
		if total == -1 {
			total = count
		}
		if count != total || len(page) > spec.Limit || len(page) > total-input.start ||
			(len(page) == 0 && input.start != total) {
			return nil, lookupFailure("CMDB returned inconsistent host pagination")
		}
		matched = append(matched, page...)
		input.start += len(page)
		if input.start == total {
			return &BizHostLookup{Hosts: matched}, nil
		}
	}
	return nil, lookupFailure("CMDB host lookup exceeded the page limit")
}

func decodeHostPage(env *output.Envelope) (int, []BizHost, error) {
	if !env.OK {
		return 0, nil, lookupFailure(fmt.Sprintf("CMDB host lookup returned HTTP %d", env.Status))
	}
	data, err := json.Marshal(env.Data)
	if err != nil {
		return 0, nil, lookupFailure("CMDB host lookup returned an invalid response")
	}
	var response struct {
		Result *bool `json:"result"`
		Code   *int  `json:"code"`
		Data   struct {
			Count *int `json:"count"`
			Info  []struct {
				ID      int64  `json:"bk_host_id"`
				IP      string `json:"bk_host_innerip"`
				CloudID *int   `json:"bk_cloud_id"`
			} `json:"info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return 0, nil, lookupFailure("CMDB host lookup returned an invalid response")
	}
	if response.Result == nil || response.Code == nil {
		return 0, nil, lookupFailure("CMDB host lookup response is missing the business result")
	}
	if !*response.Result || *response.Code != 0 {
		return 0, nil, lookupFailure(fmt.Sprintf("CMDB rejected the host lookup (code %d)", *response.Code))
	}
	if response.Data.Count == nil || *response.Data.Count < 0 || response.Data.Info == nil {
		return 0, nil, lookupFailure("CMDB host lookup response is missing a valid count or host list")
	}

	hosts := make([]BizHost, 0, len(response.Data.Info))
	for _, item := range response.Data.Info {
		if item.ID <= 0 || item.CloudID == nil || *item.CloudID < 0 || item.IP == "" {
			return 0, nil, lookupFailure("CMDB returned a host without a valid host ID, cloud ID, or IP")
		}
		hosts = append(hosts, BizHost{ID: item.ID, HostIP: HostIP{IP: item.IP, CloudID: *item.CloudID}})
	}
	return *response.Data.Count, hosts, nil
}

func lookupFailure(message string) error {
	return output.SystemError("cmdb_lookup_failed", message, "")
}
