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

package monitorapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
)

type failedDiagnosticWriter struct{ calls int }

func (w *failedDiagnosticWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, io.ErrClosedPipe
}

var _ = Describe("Monitor API decisions", func() {
	It("writes one decision with its context to stderr only", func() {
		cmd := &cobra.Command{}
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		decision := InputError("invalid_scope", "choose a scope", "retry")
		decision.RequestID = "req-1"
		err := PrintFailure(cmd, decision, map[string]any{"operation": "delete"})
		Expect(
			err,
		).To(
			MatchError(&output.CLIError{Code: decision.Code, Message: decision.Message, ExitCode: 1}),
		)
		Expect(stdout.Bytes()).To(BeEmpty())
		Expect(stderr.String()).To(MatchJSON(`{
            "ok":false,"error":{"code":"invalid_scope","message":"choose a scope"},
            "data":{"decision":"invalid_scope","operation":"delete","next":["retry"],"request_id":"req-1"}
        }`))
		Expect(PrintFailure(cmd, err)).To(BeIdenticalTo(err))
	})

	It("preserves the write failure without asking main to print the decision again", func() {
		cmd := &cobra.Command{}
		w := &failedDiagnosticWriter{}
		cmd.SetErr(w)
		err := PrintFailure(cmd, InputError("invalid_scope", "choose a scope"))
		Expect(errors.Is(err, io.ErrClosedPipe)).To(BeTrue())
		var cliErr *output.CLIError
		Expect(errors.As(err, &cliErr)).To(BeTrue())
		Expect(cliErr.Code).To(Equal("invalid_scope"))
		Expect(w.calls).To(Equal(1))
	})

	It("keeps requires_resource separate from permission denial", func() {
		decision := StateDecision(map[string]any{"state": "requires_resource"})
		Expect(decision.Code).To(Equal("needs_resource"))
		Expect(decision.AnyOf).To(BeEmpty())
	})

	It("lists either permission and drops unsafe apply links", func() {
		decision := StateDecision(map[string]any{
			"state": "missing",
			"legacy_permission": map[string]any{
				"system_id": "bk_monitorv3",
				"action_id": "using_log_mcp",
				"apply_url": "https://iam.invalid/apply",
			},
			"fallback_permission": map[string]any{
				"system_id": "bk_log_search",
				"action_id": "view_business_v2",
				"apply_url": "javascript:alert(1)",
			},
		})
		Expect(decision.Code).To(Equal("permission_missing"))
		Expect(decision.AnyOf).To(HaveLen(2))
		Expect(decision.AnyOf[0]).To(HaveKey("apply_url"))
		Expect(decision.AnyOf[1]).NotTo(HaveKey("apply_url"))
	})

	DescribeTable(
		"classifies server failures without echoing upstream text",
		func(status int, body map[string]any, code string) {
			decision := classify(status, body, "request-1")
			Expect(decision.Code).To(Equal(code))
			Expect(decision.RequestID).To(Equal("request-1"))
			Expect(decision.Message).NotTo(ContainSubstring("SECRET"))
		},
		Entry(
			"metadata block",
			200,
			map[string]any{"detail": []any{"incomplete catalog metadata SECRET"}},
			"resource_blocked",
		),
		Entry(
			"invisible resource",
			200,
			map[string]any{"message": "not uniquely visible SECRET"},
			"resource_not_visible",
		),
		Entry(
			"missing resource",
			200,
			map[string]any{"message": "table does not exist SECRET"},
			"resource_not_found",
		),
		Entry(
			"native missing index",
			200,
			map[string]any{"message": "No LogIndexSet matches the given query. SECRET"},
			"resource_not_found",
		),
		Entry("unpublished API", 404, nil, "api_not_found"),
		Entry(
			"native missing alert",
			200,
			map[string]any{"code": 3324002, "message": "SECRET"},
			"resource_not_found",
		),
		Entry(
			"native missing event",
			404,
			map[string]any{"code": "3324002", "message": "SECRET"},
			"resource_not_found",
		),
		Entry(
			"native missing event in data.error_code on 404",
			404,
			map[string]any{"code": 404, "data": map[string]any{"error_code": 3324002}, "message": "SECRET"},
			"resource_not_found",
		),
		Entry(
			"structured denial in data.state",
			403,
			map[string]any{"code": 403, "data": map[string]any{"state": "missing"}, "message": "SECRET"},
			"permission_missing",
		),
		Entry("IAM unavailable", 200, map[string]any{"code": 503, "message": "SECRET"}, "retry_later"),
		Entry("upstream bad gateway", 502, map[string]any{"code": 502, "message": "SECRET"}, "retry_later"),
		Entry(
			"upstream gateway timeout",
			504,
			map[string]any{"code": 504, "message": "SECRET"},
			"upstream_timeout",
		),
		Entry(
			"upstream request timeout",
			408,
			map[string]any{"code": 408, "message": "SECRET"},
			"upstream_timeout",
		),
		Entry("gateway rate limit", 429, map[string]any{"code": 429, "message": "SECRET"}, "rate_limited"),
		Entry(
			"query engine timeout on 500",
			500,
			map[string]any{
				"code":    500,
				"message": "请求系统'unify-query'错误，query_sync: context deadline exceeded SECRET",
			},
			"upstream_timeout",
		),
		Entry(
			"bkapi chinese timeout on 500",
			500,
			map[string]any{
				"code":    500,
				"message": "请求系统'bk_log'错误，接口返回结果超时 SECRET",
			},
			"upstream_timeout",
		),
		Entry(
			"conflicting 500 with body code 400 never echoes",
			500,
			map[string]any{"code": 400, "message": "SECRET"},
			"business_error",
		),
		Entry(
			"HTTP 500 with data.error_code 3324002 stays business_error",
			500,
			map[string]any{"code": 500, "data": map[string]any{"error_code": 3324002}, "message": "SECRET"},
			"business_error",
		),
		Entry(
			"HTTP 504 with data.state missing stays upstream_timeout",
			504,
			map[string]any{"code": 504, "data": map[string]any{"state": "missing"}, "message": "SECRET"},
			"upstream_timeout",
		),
		Entry(
			"HTTP 429 with permission service unavailable stays rate_limited",
			429,
			map[string]any{"code": 429, "message": "permission service is unavailable SECRET"},
			"rate_limited",
		),
		Entry(
			"HTTP 403 with table does not exist stays permission_denied",
			403,
			map[string]any{"code": 403, "message": "table does not exist SECRET"},
			"permission_denied",
		),
		Entry(
			"HTTP 403 with invisible resource stays resource_not_visible",
			403,
			map[string]any{"code": 403, "message": "not uniquely visible SECRET"},
			"resource_not_visible",
		),
		Entry(
			"HTTP 400 with missing table stays resource_not_found",
			400,
			map[string]any{"code": 400, "message": "table t.missing does not exist SECRET"},
			"resource_not_found",
		),
		Entry(
			"conflicting 503 with body code 400 never echoes",
			503,
			map[string]any{"code": 400, "message": "SECRET"},
			"retry_later",
		),
		Entry(
			"conflicting 400 with body code 401 becomes auth_failed without echo",
			400,
			map[string]any{"code": 401, "message": "SECRET"},
			"auth_failed",
		),
		Entry(
			"legacy 200 with body code 401 becomes auth_failed without echo",
			200,
			map[string]any{"code": 401, "message": "SECRET"},
			"auth_failed",
		),
		Entry(
			"HTTP 403 mentioning tool_args stays permission_denied",
			403,
			map[string]any{"code": 403, "message": "tool_args SECRET"},
			"permission_denied",
		),
		Entry("generic 500 failure", 500, map[string]any{"code": 500, "message": "SECRET"}, "business_error"),
		Entry(
			"bounded result",
			400,
			map[string]any{"data": map[string]any{"message": "查询结果过大 SECRET"}},
			"response_too_large",
		),
		Entry(
			"structured denial",
			200,
			map[string]any{"code": 403, "detail": map[string]any{"state": "missing"}},
			"permission_missing",
		),
		Entry(
			"schema rejection",
			200,
			map[string]any{"detail": map[string]any{"tool_args": "SECRET"}},
			"invalid_arguments",
		),
		Entry(
			"log extraction policy missing",
			200,
			map[string]any{"message": "code 3626305 SECRET"},
			"extract_policy_missing",
		),
		Entry("unknown business failure", 200, map[string]any{"message": "SECRET"}, "business_error"),
	)

	DescribeTable(
		"classifies HTTP 400 parameter and query syntax failures with sanitized reasons",
		func(status int, body map[string]any, expectedSubstrings, forbiddenSubstrings []string) {
			decision := classify(status, body, "request-400")
			Expect(decision.Code).To(Equal("invalid_arguments"))
			Expect(decision.ExitCode).To(Equal(output.ExitCodeUserError))
			Expect(decision.RequestID).To(Equal("request-400"))
			for _, sub := range expectedSubstrings {
				Expect(decision.Message).To(ContainSubstring(sub))
			}
			for _, bad := range forbiddenSubstrings {
				Expect(decision.Message).NotTo(ContainSubstring(bad))
			}
		},
		Entry(
			"PromQL parse error wrapped in unify-query JSON",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": `请求系统'unify-query'错误，{"error":"parse error: unknown function with name \"sum_without_time\""}`,
				"data":    map[string]any{"error_type": "BKAPIError", "error_code": 3301001},
			},
			[]string{`parse error: unknown function with name "sum_without_time"`},
			[]string{`{"error"`},
		),
		Entry(
			"MCP validation failure strips boilerplate prefix",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": "MCP request validation failed: step: step must be greater than zero",
			},
			[]string{"step: step must be greater than zero"},
			[]string{"MCP request validation failed:"},
		),
		Entry(
			"HTTP 400 tool_args schema rejection surfaces field error",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": "MCP request validation failed: tool_args: 'bad' is not one of ['instant', 'range']",
			},
			[]string{"tool_args: 'bad' is not one of ['instant', 'range']"},
			nil,
		),
		Entry(
			"HTTP 400 SQL column missing stays invalid_arguments with column name",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": `column "bad_col" does not exist`,
			},
			[]string{`column "bad_col" does not exist`},
			nil,
		),
		Entry(
			"HTTP 400 qualified SQL column missing preserves qualified name",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": "column t.missing does not exist",
			},
			[]string{"column t.missing does not exist"},
			nil,
		),
		Entry(
			"HTTP 400 Digest header redacts entire header value including response",
			http.StatusBadRequest,
			map[string]any{
				"result": false,
				"code":   400,
				"message": `invalid auth Authorization: Digest username="u", realm="r", ` +
					`nonce="n1", response="SYNTHETIC_DIGEST_SECRET"`,
			},
			[]string{"invalid auth", "[redacted]"},
			[]string{"SYNTHETIC_DIGEST_SECRET", `nonce="n1"`},
		),
		Entry(
			"HTTP 400 JSON personal_token is redacted",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": `invalid payload {"personal_token":"SYNTHETIC_PERSONAL_TOKEN"}`,
			},
			[]string{"invalid payload", "[redacted]"},
			[]string{"SYNTHETIC_PERSONAL_TOKEN"},
		),
		Entry(
			"HTTP 400 unparseable multiline Digest auth falls back to generic hint",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": "Authorization: Digest username=\"u\",\nnonce=\"n1\", response=\"SYNTHETIC_MULTILINE_SECRET\"",
			},
			[]string{"参数不符合服务端要求", "--dry-run"},
			[]string{"SYNTHETIC_MULTILINE_SECRET", "nonce"},
		),
		Entry(
			"HTTP 400 unterminated quoted personal_token falls back to generic hint",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": `invalid input personal_token="SYNTHETIC UNTERMINATED SECRET`,
			},
			[]string{"参数不符合服务端要求", "--dry-run"},
			[]string{"SYNTHETIC", "UNTERMINATED", "SECRET"},
		),
		Entry(
			"HTTP 422 semantic validation error becomes invalid_arguments",
			http.StatusUnprocessableEntity,
			map[string]any{
				"result":  false,
				"code":    422,
				"message": "invalid step interval",
			},
			[]string{"invalid step interval"},
			nil,
		),
		Entry(
			"PromQL mentioning timeout still stays invalid_arguments on HTTP 400",
			http.StatusBadRequest,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": `parse error: unexpected identifier "context deadline exceeded"`,
			},
			[]string{`parse error: unexpected identifier "context deadline exceeded"`},
			nil,
		),
		Entry(
			"strips internal URLs and redacts token material from 400 reason",
			http.StatusBadRequest,
			map[string]any{
				"result": false,
				"code":   400,
				"message": `parse error near HTTPS://internal.invalid/uq https:\/\/escaped.invalid\/v1 ` +
					`"access_token":"tok123" 'password': 'pw1' Authorization: Basic dXNlcjpwYXNz Cookie: a=1; sid=xyz` +
					`，请求URL: http://private-uq.invalid/query`,
			},
			[]string{"parse error near", "[redacted-url]", "[redacted]"},
			[]string{
				"internal.invalid",
				"escaped.invalid",
				"private-uq.invalid",
				"tok123",
				"pw1",
				"dXNlcjpwYXNz",
				"sid=xyz",
			},
		),
		Entry(
			"falls back to flattened detail when message is absent",
			http.StatusBadRequest,
			map[string]any{
				"result": false,
				"code":   400,
				"detail": map[string]any{"promql": []any{"This field may not be blank."}},
			},
			[]string{"promql: This field may not be blank."},
			nil,
		),
		Entry(
			"legacy HTTP 200 envelope with code 400",
			http.StatusOK,
			map[string]any{
				"result":  false,
				"code":    400,
				"message": "parse error: unexpected end of input",
			},
			[]string{"parse error: unexpected end of input"},
			nil,
		),
		Entry(
			"empty 400 body falls back to generic argument guidance",
			http.StatusBadRequest,
			nil,
			[]string{"参数不符合服务端要求", "--dry-run"},
			nil,
		),
	)

	It("truncates overly long 400 error reasons", func() {
		longReason := "parse error: " + strings.Repeat("a", maxClientErrorReasonRunes+50)
		decision := classify(http.StatusBadRequest, map[string]any{"message": longReason}, "request-long")
		Expect(decision.Code).To(Equal("invalid_arguments"))
		Expect(decision.Message).To(ContainSubstring("..."))
		Expect(len([]rune(decision.Message))).To(BeNumerically("<", maxClientErrorReasonRunes+80))
	})

	It("classifies embedded execute_range_query error payloads by errorType", func() {
		badData := rangeQueryError(map[string]any{
			"status":    "error",
			"errorType": "bad_data",
			"error":     `parse error: unknown function with name "sum_without_time"`,
		}, "req-bad")
		Expect(badData.Code).To(Equal("invalid_arguments"))
		Expect(badData.ExitCode).To(Equal(output.ExitCodeUserError))
		Expect(badData.Message).To(ContainSubstring(`unknown function with name "sum_without_time"`))

		badDataWithTimeoutWord := rangeQueryError(map[string]any{
			"status":    "error",
			"errorType": "bad_data",
			"error":     `parse error: unexpected "context deadline exceeded"`,
		}, "req-bad-timeout-word")
		Expect(badDataWithTimeoutWord.Code).To(Equal("invalid_arguments"))
		Expect(badDataWithTimeoutWord.ExitCode).To(Equal(output.ExitCodeUserError))

		timeoutErr := rangeQueryError(map[string]any{
			"status":    "error",
			"errorType": "timeout",
			"error":     "context deadline exceeded SECRET",
		}, "req-timeout")
		Expect(timeoutErr.Code).To(Equal("upstream_timeout"))
		Expect(timeoutErr.ExitCode).To(Equal(output.ExitCodeSystemError))
		Expect(timeoutErr.Message).NotTo(ContainSubstring("SECRET"))

		genericErr := rangeQueryError(map[string]any{
			"status": "error",
			"error":  "SECRET",
		}, "req-generic")
		Expect(genericErr.Code).To(Equal("query_error"))
		Expect(genericErr.ExitCode).To(Equal(output.ExitCodeSystemError))
		Expect(genericErr.Message).NotTo(ContainSubstring("SECRET"))
	})

	It("classifies preview_log_etl failure payloads without exposing unknown errors", func() {
		etlBad := etlPreviewError(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "invalid_etl_config",
				"message": "invalid regex pattern",
			},
		}, "req-etl")
		Expect(etlBad.Code).To(Equal("invalid_arguments"))
		Expect(etlBad.ExitCode).To(Equal(output.ExitCodeUserError))
		Expect(etlBad.Message).To(ContainSubstring("invalid regex pattern"))

		etlUnknown := etlPreviewError(map[string]any{
			"success": false,
			"error": map[string]any{
				"code":    "internal_error",
				"message": "SECRET",
			},
		}, "req-etl-2")
		Expect(etlUnknown.Code).To(Equal("business_error"))
		Expect(etlUnknown.ExitCode).To(Equal(output.ExitCodeSystemError))
		Expect(etlUnknown.Message).NotTo(ContainSubstring("SECRET"))
	})

	It("sends only resource fields declared by the permission contract", func() {
		schema := map[string]any{"permission": map[string]any{"fallback_permission": map[string]any{
			"resource_type": "indices", "resource_arg": "index_set_id",
		}}}
		context, unused := ResourceContext(
			schema,
			map[string]any{"index_set_id": 1, "target_type": "index_set", "table_id": "x.y"},
		)
		Expect(context).To(Equal(map[string]any{"index_set_id": 1, "target_type": "index_set"}))
		Expect(unused).To(Equal([]string{"table_id"}))
	})

	It("uses the installed catalog for allowlist and next commands", func() {
		SetCatalog(
			[]string{"get_index_set_fields"},
			func(name string) string { return "bk-cli monitor log " + name },
			func(string, string) []string {
				return []string{"bk-cli monitor log list_index_sets --bk_biz_id 100100"}
			},
		)
		Expect(Supported("get_index_set_fields")).To(BeTrue())
		Expect(Supported("create_dashboard")).To(BeFalse())
		Expect(
			NextCommands("get_index_set_fields", "100100"),
		).To(
			Equal([]string{"bk-cli monitor log list_index_sets --bk_biz_id 100100"}),
		)
		Expect(IsResourceDecision("resource_not_found")).To(BeTrue())
		Expect(IsResourceDecision("permission_missing")).To(BeFalse())
	})

	It("only reports server judgments as check results", func() {
		_, ok := IsJudgment(&Decision{Code: "resource_blocked"})
		Expect(ok).To(BeTrue())
		_, ok = IsJudgment(&Decision{Code: "business_error"})
		Expect(ok).To(BeFalse())
		_, ok = IsJudgment(errors.New("network"))
		Expect(ok).To(BeFalse())
	})

	It("bounds relative windows", func() {
		start, end, err := Window("15m", time.Unix(1800000000, 0))
		Expect(err).NotTo(HaveOccurred())
		Expect(start).To(Equal("1799999100"))
		Expect(end).To(Equal("1800000000"))
		_, _, err = Window("25h", time.Unix(1800000000, 0))
		Expect(err).To(MatchError(ContainSubstring("invalid_since")))
	})
})
