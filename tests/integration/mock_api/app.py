# TencentBlueKing is pleased to support the open source community by making
# 蓝鲸智云 - bk-cli (BlueKing - Cli) available.
# Copyright (C) Tencent. All rights reserved.
# Licensed under the MIT License (the "License"); you may not use this file except
# in compliance with the License. You may obtain a copy of the License at
#
#     http://opensource.org/licenses/MIT
#
# Unless required by applicable law or agreed to in writing, software distributed under
# the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
# either express or implied. See the License for the specific language governing permissions and
# limitations under the License.
#
# We undertake not to change the open source license (MIT license) applicable
# to the current version of the project delivered to anyone in the future.

from __future__ import annotations

import json
import io
import time
import zipfile

from typing import Any

from flask import Flask, jsonify, request, Response

NEGATIVE_SCENARIOS: dict[str, tuple[int, dict[str, Any]]] = {
    "SYSGO-002": (
        500,
        {
            "error": "pipeline_start_failed",
            "message": "Synthetic upstream failure for integration coverage",
        },
    ),
    "CMDB-NEG-001": (
        409,
        {
            "error": "transfer_conflict",
            "message": "Synthetic CMDB transfer conflict",
        },
    ),
    "CMDB-NEG-002": (
        400,
        {
            "error": "delete_rejected",
            "message": "Synthetic CMDB delete rejection",
        },
    ),
    "JOB-NEG-001": (
        502,
        {
            "error": "job_dispatch_failed",
            "message": "Synthetic JOB dispatch failure",
        },
    ),
    "NODEMAN-NEG-001": (
        500,
        {
            "error": "install_job_failed",
            "message": "Synthetic NodeMan install failure",
        },
    ),
    "SOPS-NEG-001": (
        409,
        {
            "error": "task_operation_rejected",
            "message": "Synthetic SOPS task rejection",
        },
    ),
    "PAAS-025-ERROR": (
        400,
        {"error": "invalid_build_config", "message": "Synthetic invalid build configuration"},
    ),
}


def diagnostic_find_fixture(args: dict[str, Any]):
    fixture_metric = {"metric_id": "demo.table.value", "metric_field": "value"}
    new_fields = {"mode", "candidate_limit", "include_all_templates", "window_page", "entity_ref"}
    if "mode" not in args:
        if new_fields.intersection(args) or args.get("page") != 1 or args.get("page_size") != 20:
            return jsonify({"result": False, "message": "unexpected legacy find arguments"}), 400
        return jsonify({"result": True, "data": {"total": 1, "metrics": [fixture_metric]}})

    if (
        args["mode"] != "diagnostic"
        or {"page", "page_size"}.intersection(args)
        or args.get("bk_biz_id") != "2"
        or args.get("alert_id") != "fixture-alert"
    ):
        return jsonify({"result": False, "message": "unexpected diagnostic arguments"}), 400
    if args.get("table_id") == "demo.table" and args.get("keyword") == "demo":
        branch, group = "table_filter", "table_metrics"
        if args.get("data_source_label") != ["custom"]:
            return jsonify({"result": False, "message": "missing table data source filter"}), 400
    elif args.get("keyword") == "demo" and "table_id" not in args:
        branch, group = "keyword_search", "keyword_matches"
    elif "keyword" not in args and "table_id" not in args:
        branch, group = "alert_only", "alert_object_metrics"
        if (
            args.get("candidate_limit") != 2
            or args.get("entity_ref") != "host:42"
            or args.get("window_page") != 2
            or args.get("include_all_templates") is not True
        ):
            return jsonify({"result": False, "message": "missing diagnostic selection or page"}), 400
    else:
        return jsonify({"result": False, "message": "unexpected diagnostic branch arguments"}), 400

    template = {"promql": 'demo_value{bk_host_id="42"}', "entity_scoped": True, "recommended_step": "1m"}
    matches = {"items": [{**fixture_metric, "entity_ref": "host:42", "templates": [template]}], "total": 1}
    if branch == "table_filter":
        matches.update({"table_id": "demo.table", "table_status": "partial", "truncated": True, "has_more": True})
    return jsonify({"result": True, "data": {
        "mode": "diagnostic",
        "branch": branch,
        "status": "partial" if branch == "table_filter" else "ok",
        "entities": [{"entity_ref": "host:42", "selected": args.get("entity_ref") == "host:42"}],
        "alert": {"alert_id": "fixture-alert", "analysis_window": {"window_page": args.get("window_page")}},
        "probe_status": "not_probed",
        "strategy_promqls": [{"promql": template["promql"]}],
        "related_tables": [{"table_id": "demo.table"}],
        "trigger_metrics": {"items": [fixture_metric], "total": 1},
        group: matches,
    }})


MCP_TOKEN = "Bearer integration-mcp"
MCP_TEXT_SCHEMA = {
    "type": "object",
    "required": ["text"],
    "properties": {
        "text": {"type": "string"},
        "count": {"type": "integer"},
        "loud": {"type": "boolean"},
        "modes": {"type": "array", "enum": [["preview"]]},
    },
}
MCP_TOOLS = [
    {"name": "echo", "description": "Echo the arguments", "inputSchema": MCP_TEXT_SCHEMA},
    {"name": "fail", "description": "Report a tool error", "inputSchema": MCP_TEXT_SCHEMA},
    {
        "name": "rpc_error",
        "description": "Answer with a JSON-RPC error",
        "inputSchema": {"type": "object", "required": ["text"]},
    },
    {"name": "needs_input", "description": "Ask for more input", "inputSchema": MCP_TEXT_SCHEMA},
    {"name": "slow", "description": "Answer after one second", "inputSchema": MCP_TEXT_SCHEMA},
]


def mcp_tool_result(name: str, arguments: dict[str, Any]) -> dict[str, Any]:
    if name == "slow":
        time.sleep(1)
    if name == "needs_input":
        return {"resultType": "input_required", "inputRequests": {}, "requestState": "pending"}
    return {
        "content": [{"type": "text", "text": "integration"}],
        "structuredContent": {"arguments": arguments, "big": 9007199254740993},
        "isError": name == "fail",
    }


def mcp_reply(rpc: dict[str, Any], sse: bool) -> Response:
    """Answer one JSON-RPC request of the session-based MCP protocol."""
    method = rpc.get("method")
    params = rpc.get("params") or {}
    message: dict[str, Any] = {"jsonrpc": "2.0", "id": rpc.get("id")}
    if method == "initialize":
        message["result"] = {
            "protocolVersion": "2025-11-25",
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "integration", "version": "1"},
        }
    elif method == "tools/list":
        if sse:  # MCP-004 pages the catalog: two tools per page
            start = int(params.get("cursor") or 0)
            message["result"] = {"tools": MCP_TOOLS[start : start + 2]}
            if start + 2 < len(MCP_TOOLS):
                message["result"]["nextCursor"] = str(start + 2)
        else:
            message["result"] = {"tools": MCP_TOOLS}
    elif method == "tools/call" and request.headers.get("X-Mock-Scenario") == "MCP-003-invalid-result":
        message["result"] = {"structuredContent": None}
    elif method == "tools/call" and params.get("name") == "rpc_error":
        message["error"] = {"code": -32602, "message": "Synthetic invalid params"}
    elif method == "tools/call":
        message["result"] = mcp_tool_result(params.get("name", ""), params.get("arguments") or {})
    else:  # includes server/discover: this fixture only speaks the legacy handshake
        message["error"] = {"code": -32601, "message": "Method not found"}
    body = json.dumps(message)
    if sse:
        response = Response(f"event: message\ndata: {body}\n\n", content_type="text/event-stream")
    else:
        response = Response(body, content_type="application/json")
    if method == "initialize":
        response.headers["Mcp-Session-Id"] = "integration-session"
    return response


def create_app(test_config: dict[str, Any] | None = None) -> Flask:
    app = Flask(__name__)
    if test_config:
        app.config.update(test_config)

    def active_scenario() -> str:
        return request.headers.get("X-Mock-Scenario", "").strip()

    @app.before_request
    def verify_personal_auth():
        # Exercise the shared auth path without echoing credentials into reports.
        if active_scenario() in {"PERSONAL-TOKEN", "MONITOR-019"}:
            if (
                request.headers.get("Authorization") != "Bearer integration-personal"
                or request.headers.get("X-Bkapi-Authorization")
                or request.headers.get("X-Bk-Tenant-Id") != "personal-tenant"
            ):
                return jsonify({"error": "unexpected_personal_auth"}), 401
        return None

    def request_body() -> Any:
        payload = request.get_json(silent=True)
        if payload is not None:
            return payload
        raw = request.get_data(cache=True, as_text=True).strip()
        if raw:
            return raw
        return None

    def echo_payload(gateway: str, stage: str, tail: str) -> dict[str, Any]:
        return {
            "gateway": gateway,
            "stage": stage,
            "method": request.method,
            "path": f"/{gateway}/{stage}/{tail}",
            "query": request.args.to_dict(flat=True),
            "body": request_body(),
            "scenario": active_scenario() or "default",
        }

    def maybe_negative_response(gateway: str, stage: str, tail: str):
        scenario = active_scenario()
        response = NEGATIVE_SCENARIOS.get(scenario)
        if response is None:
            return None

        status, payload = response
        data = dict(payload)
        data.update(
            {
                "gateway": gateway,
                "stage": stage,
                "path": f"/{gateway}/{stage}/{tail}",
                "method": request.method,
                "query": request.args.to_dict(flat=True),
                "body": request_body(),
                "scenario": scenario,
            }
        )
        return jsonify(data), status

    @app.get("/healthz")
    def healthz():
        return jsonify({"ok": True, "service": "mock_api"})

    @app.get("/bk-apigateway/prod/api/v2/open/gateways/")
    def list_gateways():
        if active_scenario() == "APIGW-012":
            if request.args:
                return jsonify({"error": "unexpected gateway filter"}), 400
            return jsonify({"code": 0, "data": [{"name": "bk-iam"}]})
        name = request.args.get("name", "")
        keyword = request.args.get("keyword", "")
        payload = {
            "count": 1,
            "items": [
                {
                    "name": name or "integration-gateway",
                    "keyword": keyword,
                    "description": "Synthetic gateway for integration testing",
                }
            ],
            "echo": {
                "query": request.args.to_dict(flat=True),
                "scenario": active_scenario() or "default",
            },
        }
        return jsonify(payload)

    @app.get("/bk-apigateway/prod/api/v2/open/gateways/<gateway_name>/resources/")
    def list_gateway_apis(gateway_name: str):
        if active_scenario() == "APIGW-012":
            if gateway_name != "bk-iam" or request.args.get("keyword") != "system":
                return jsonify({"error": "unexpected API search"}), 400
            return jsonify({"code": 0, "data": [{"id": 123, "name": "list_systems"}]})
        payload = {
            "count": 1,
            "items": [
                {
                    "name": "list_apps",
                    "gateway_name": gateway_name,
                    "keyword": request.args.get("keyword", ""),
                }
            ],
            "echo": {
                "query": request.args.to_dict(flat=True),
                "scenario": active_scenario() or "default",
            },
        }
        return jsonify(payload)

    @app.get("/bk-apigateway/prod/api/v2/open/gateways/<gateway_name>/resources/<api_name>/")
    def retrieve_gateway_api_details(gateway_name: str, api_name: str):
        if active_scenario() == "APIGW-012":
            if request.args.get("stage_name") == "unreleased":
                return jsonify({"error": "no published API in this stage"}), 404
            if (gateway_name, api_name, request.args.get("stage_name")) != ("bk-iam", "list_systems", "test"):
                return jsonify({"error": "unexpected API resource or stage"}), 400
            return jsonify({"code": 0, "data": {
                "name": api_name, "method": "GET", "path": "/api/systems/",
                "schema": {"parameters": []}, "auth_config": {"app_verified_required": True},
            }})
        return jsonify(
            {
                "gateway_name": gateway_name,
                "api_name": api_name,
                "stage_name": request.args.get("stage_name", "prod"),
                "schema": {"method": "GET", "path": f"/api/{api_name}"},
                "scenario": active_scenario() or "default",
            }
        )

    @app.post("/bk-apigateway/prod/api/v2/open/gateways/<gateway_name>/permissions/apply/")
    def apply_gateway_permission(gateway_name: str):
        payload = request.get_json(silent=True) or {}
        data = {
            "record_id": 9007199254740993,
            "approval_url": "https://approval.example.com/records/9007199254740993",
            "approvers": ["gateway-admin"],
            "gateway_name": gateway_name,
            "submitted": payload,
        }
        return jsonify({"code": 0, "message": "OK", "data": data})

    @app.post("/devops/prod/v4/apigw-user/projects/<project_id>/build_start")
    def start_build(project_id: str):
        scenario = active_scenario()
        request_body_json = request.get_json(silent=True) or {}
        pipeline_id = request.args.get("pipelineId", "")

        if scenario == "SYSGO-002":
            return (
                jsonify(
                    {
                        "error": "pipeline_start_failed",
                        "message": "Synthetic upstream failure for integration coverage",
                        "projectId": project_id,
                        "pipelineId": pipeline_id,
                    }
                ),
                500,
            )

        return (
            jsonify(
                {
                    "build_id": f"build-{project_id}-{pipeline_id or 'unknown'}",
                    "projectId": project_id,
                    "pipelineId": pipeline_id,
                    "received_body": request_body_json,
                    "scenario": scenario or "default",
                    "status": "started",
                }
            ),
            201,
        )

    @app.route(
        "/<gateway>/<stage>/<path:tail>",
        methods=["GET", "POST", "PUT", "PATCH", "DELETE"],
    )
    @app.route("/alternate/<gateway>/<stage>/<path:tail>", methods=["GET", "POST"])
    def generic_gateway(gateway: str, stage: str, tail: str):
        if active_scenario() == "MCP-SEARCH-001":
            auth = json.loads(request.headers.get("X-Bkapi-Authorization", "{}"))
            if auth != {"bk_app_code": "demo", "bk_app_secret": "demo-secret"}:
                return jsonify({"error": "expected_app_identity_only"}), 401
            server = {
                "id": 42,
                "name": "bk-cmdb",
                "install": {
                    "headers": {"X-Bk-Tenant-Id": "demo", "X-Bkapi-Allowed-Headers": "X-Bk-Tenant-Id"},
                    "prompt": "Confirm the tenant before installation.",
                },
            }
            if request.path == "/bk-apigateway/prod/api/v2/open/mcp-servers/42/":
                if request.method != "GET" or request.args:
                    return jsonify({"error": "unexpected_detail_request"}), 400
                return jsonify({"data": {**server, "tools": [{"tool_name": "list_hosts"}]}})
            if request.method != "GET" or request.path != "/bk-apigateway/prod/api/v2/open/mcp-servers/":
                return jsonify({"error": "unexpected_search_request"}), 400
            query = request.args.to_dict()
            if query in ({"is_official": "true"}, {"is_official": "false"}):
                result = {"is_official": query["is_official"] == "true"}
                return jsonify({"data": {"count": 1, "results": [result]}})
            if query != {"keyword": "cmdb", "category": "official", "limit": "5", "offset": "0"}:
                return jsonify({"error": "unexpected_search_query"}), 400
            return jsonify({"data": {"count": 1, "results": [server]}})

        if gateway == "bk-apigateway" and tail.startswith("api/v2/open/skills/"):
            if not (request.headers.get("X-Bkapi-Authorization") or request.headers.get("Authorization")):
                return jsonify({"error": "authentication_required"}), 401
            if tail == "api/v2/open/skills/":
                return jsonify({"data": {"count": 1, "results": [{
                    "skill_id": "p_integration-demo", "name": "integration-demo", "version": "1.0.0",
                    "type": "platform", "related_gateways": []}], "query": request.args.to_dict()}})
            if tail == "api/v2/open/skills/p_missing/download/":
                return jsonify({"error": {"code": "NOT_FOUND", "message": "missing Skill", "details": [], "data": {}}}), 404
            if tail == "api/v2/open/skills/p_integration-demo/download/":
                archive = io.BytesIO()
                with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as package:
                    package.writestr("integration-demo/SKILL.md", "---\nname: integration-demo\ndescription: Integration Skill\n---\n# Demo\n")
                    package.writestr("integration-demo/references/api.md", "Synthetic reference\n")
                    package.writestr("integration-demo/scripts/demo.sh", "echo synthetic\n")
                return Response(archive.getvalue(), mimetype="application/octet-stream", headers={
                    "Content-Disposition": 'attachment;filename="p_integration-demo-1.0.0.zip"',
                    "X-Request-Id": "skill-trace"})

        negative = maybe_negative_response(gateway, stage, tail)
        if negative is not None:
            return negative

        if active_scenario() == "PAAS-025-UPDATE":
            expected = {
                "build_method": "buildpack",
                "tag_options": {"prefix": None, "with_version": True, "with_build_time": True, "with_commit_id": False},
                "bp_stack_name": "stack-a",
                "buildpacks": [{"id": 54}, {"id": 48}],
                "use_bk_ci_pipeline": True,
            }
            if (
                gateway != "bkpaas3"
                or stage != "prod"
                or tail != "bkapps/applications/bk-demo/modules/default/build_config/"
                or request.method != "POST"
                or request.get_json(silent=True) != expected
                or not request.headers.get("X-Bkapi-Authorization")
            ):
                return jsonify({"error": "unexpected_build_config_request"}), 400
            return "", 204

        if gateway == "bk-monitor" and active_scenario() == "MONITOR-012":
            if stage != "testing" or request.headers.get("X-Example") != "preflight":
                return jsonify({"result": False, "message": "preflight request options missing"}), 403

        if gateway == "bk-monitor" and active_scenario() == "MONITOR-019":
            payload = request_body() or {}
            if (
                request.method != "POST"
                or not tail.startswith("mcp/")
                or tail == "mcp/execute_tool/"
                or payload.get("confirm") is not True
                or str(payload.get("bk_biz_id")) != "2"
            ):
                return jsonify({"result": False, "message": "unconfirmed configuration request"}), 400
            if request.headers.get("X-Mock-Response") == "truncated":
                response = Response('{"result":', mimetype="application/json")
                response.headers["X-Bkapi-Request-Id"] = "sample-request"
                response.content_length = 100
                return response
            return jsonify({"result": True, "data": {"path": request.path}})

        if gateway == "bk-monitor" and tail == "mcp/lookup_tool/":
            payload = request_body() or {}
            return jsonify(
                {
                    "result": True,
                    "data": {
                        "tools": [
                            {
                                "name": payload.get("tool_name") or (
                                    "list_log_collectors" if active_scenario() == "MONITOR-014" else "list_alerts"
                                ),
                                "risk": "query",
                                "requires_confirmation": False,
                                "permission_state": "missing",
                            }
                        ]
                    },
                }
            )

        if gateway == "bk-monitor" and tail == "mcp/lookup_tool_schema/":
            if (request_body() or {}).get("tool_name") == "execute_sql_query":
                return jsonify({"result": True, "data": {"catalog_version": "integration", "permission": {
                    "action_id": "using_metrics_mcp", "resource_type": "space", "resource_arg": "bk_biz_id"
                }}})
            if active_scenario() == "MONITOR-014" and (request_body() or {}).get("tool_name") == "list_log_collectors":
                return jsonify({"result": True, "data": {"permission": {
                    "action_id": "using_log_collection_mcp", "additional_action_ids": ["view_business_v2"],
                    "resource_type": "space", "resource_arg": "bk_biz_id",
                }}})
            return jsonify(
                {
                    "result": True,
                    "data": {
                        "catalog_version": "integration",
                        "permission": {
                            "mode": "mcp_then_native",
                            "fallback_permission": {
                                "resource_type": "indices" if (request_body() or {}).get("tool_name") == "get_index_set_fields" else "space",
                                "resource_arg": "index_set_id" if (request_body() or {}).get("tool_name") == "get_index_set_fields" else "bk_biz_id",
                            },
                        },
                    },
                }
            )

        if gateway == "bk-monitor" and tail == "mcp/lookup_permissions/":
            payload = request_body() or {}
            tool_name = payload.get("tool_name")
            if tool_name == "execute_sql_query" and payload.get("bk_biz_id") == "100100":
                return jsonify({"result": True, "data": {"authorized": True, "missing_permissions": [], "scopes": [{
                    "tool_name": tool_name, "authorized": True, "action_id": "using_metrics_mcp",
                    "resource": {"bk_biz_id": "100100"}
                }]}})
            if active_scenario() == "MONITOR-014":
                fixture = {
                    "execute_sql_query": ["using_metrics_mcp"],
                    "list_log_collectors": ["using_log_collection_mcp", "view_business_v2"],
                }
                actions = fixture[tool_name]
                resource = {"bk_biz_id": payload["bk_biz_id"]}
                scope = {"tool_name": tool_name, "authorized": False, "action_id": actions[0], "resource": resource}
                if len(actions) > 1:
                    scope["additional_action_ids"] = actions[1:]
                missing = [
                    {"action_id": action, "resource": resource, "apply_url": f"https://iam.example.com/apply/{action}"}
                    for action in actions
                ]
                if len(actions) > 1:
                    for item in missing:
                        item.update(tool_name=tool_name, authorized=False)
                return jsonify({"result": True, "data": {
                    "authorized": False, "scopes": [scope], "missing_permissions": missing,
                }})
            # Two synthetic V2 evidence sources for MONITOR-009.
            if payload.get("bk_biz_id") in ("10007", "10008"):
                return jsonify({"result": True, "data": {"authorized": True, "scopes": [{"tool_name": tool_name, "state": "granted"}]}})
            # Synthetic scope mismatch for MONITOR-007; never a real business ID.
            if payload.get("bk_biz_id") == "900007":
                return jsonify({"result": True, "data": {"authorized": True, "scopes": [{"tool_name": "different_tool", "state": "granted"}]}})
            # Fixed synthetic profile resources; list_alerts remains denied for MONITOR-004.
            if payload.get("bk_biz_id") == "100100" and (
                tool_name == "list_time_series_metrics"
                or (tool_name == "get_index_set_fields" and (payload.get("resource_context") or {}).get("index_set_id") == 101003)
            ):
                return jsonify({"result": True, "data": {"authorized": True, "scopes": [{"tool_name": tool_name, "state": "granted"}]}})
            return jsonify(
                {
                    "result": True,
                    "data": {
                        "authorized": False,
                        "scopes": [
                            {
                                "tool_name": tool_name,
                                "state": "missing",
                                "authorized": False,
                                "legacy_permission": {
                                    "system_id": "bk_monitorv3",
                                    "action_id": "using_alarm_mcp",
                                    "resource_type": "space",
                                    "apply_url": "https://iam.example.com/apply/mcp",
                                },
                                "fallback_permission": {
                                    "system_id": "bk_monitorv3",
                                    "action_id": "view_event_v2",
                                    "resource_type": "space",
                                    "apply_url": "https://iam.example.com/apply/native",
                                },
                            }
                        ],
                    },
                }
            )

        if gateway == "bk-monitor" and tail.startswith("mcp/"):
            tool_name = tail.removeprefix("mcp/").strip("/")
            if tool_name == "execute_tool":
                return jsonify({"result": False, "message": "generic dispatch is not supported"}), 404
            args = request_body() or {}
            if request.method == "GET":
                args = {}
                for key, values in request.args.lists():
                    if len(values) > 1:
                        args[key] = values
                        continue
                    value = values[0]
                    args[key] = value
                    if key != "bk_biz_id":
                        try:
                            decoded = json.loads(value)
                        except (TypeError, ValueError):
                            continue
                        if isinstance(decoded, list):
                            return jsonify({"result": False, "message": "array query must use repeated keys"}), 400
                        args[key] = decoded
            if active_scenario() == "MONITOR-012" and tool_name == "list_time_series_metrics":
                if args.get("table_id") in ("missing.table", "bkbase.valid_table"):
                    return jsonify({"result": False, "message": "table does not exist"})
            if active_scenario() == "MONITOR-012" and tool_name == "execute_sql_query":
                return jsonify({"result": False, "message": "profile check must not execute SQL"}), 500
            if active_scenario() == "MONITOR-013":
                if tool_name in ("list_alerts", "get_alert_top_n"):
                    if args.get("bk_biz_ids") != [str(args.get("bk_biz_id"))]:
                        return jsonify({"result": False, "message": "single-business array missing"}), 400
                    if tool_name == "get_alert_top_n":
                        return jsonify({"result": True, "data": {"scope": args["bk_biz_ids"]}})
                    biz = "100200" if request.headers.get("X-Example") == "foreign-scope" else args["bk_biz_id"]
                    return jsonify({"result": True, "data": {"alerts": [{"id": "sample-alert", "bk_biz_id": biz}], "total": 1}})
                if tool_name == "get_alert_info":
                    if args.get("id") == "missing-alert":
                        return jsonify({"result": False, "code": 3324002, "message": "synthetic alert not found"})
                    return jsonify({"result": True, "data": {"id": args["id"], "bk_biz_id": args["bk_biz_id"]}})
            if active_scenario() == "MONITOR-016":
                if tool_name == "find_index_sets":
                    return jsonify({"result": False, "message": "fixture denied"}), 403
                if tool_name == "find_log_collectors":
                    page = args.get("page")
                    if (
                        request.method != "GET"
                        or args.get("bk_biz_id") != "2"
                        or args.get("keyword") != "demo"
                        or args.get("page_size") != 1
                        or page not in (1, 2)
                    ):
                        return jsonify({"result": False, "message": "unexpected collector search arguments"}), 400
                    return jsonify({"result": True, "data": {
                        "type": "log_collector", "status": "success", "total": 2, "page": page, "page_size": 1,
                        "items": [{
                            "type": "log_collector", "id": page, "name": f"demo {page}", "bk_biz_id": 2,
                            "matched_by": "name",
                            "next_tool": {"name": "get_log_collector",
                                          "arguments": {"bk_biz_id": 2, "collector_config_id": page}},
                        }],
                        "has_more": page == 1,
                        "continuation": {"bk_biz_id": 2, "keyword": "demo", "page": 2, "page_size": 1}
                        if page == 1 else None,
                    }})
            if active_scenario() == "MONITOR-017":
                if tool_name == "find_metrics" and request.method == "POST":
                    return diagnostic_find_fixture(args)
                if tool_name == "find_log_collectors" and request.method == "GET":
                    if args != {"bk_biz_id": "2", "keyword": "demo", "page": 1, "page_size": 20}:
                        return jsonify({"result": False, "message": "diagnostic arguments leaked to collectors"}), 400
                    return jsonify({"result": False, "message": "fixture denied"}), 403
            if active_scenario() == "MONITOR-018" and tool_name == "execute_range_query":
                promql = str(args.get("promql") or "")
                if "sum_without_time" in promql:
                    return jsonify({
                        "result": False,
                        "code": 400,
                        "message": '请求系统\'unify-query\'错误，{"error":"parse error: unknown function with name \\"sum_without_time\\""}',
                        "data": {"error_type": "BKAPIError", "error_code": 3301001},
                    }), 400
                if "slow_timeout_metric" in promql:
                    return jsonify({
                        "result": False,
                        "code": 500,
                        "message": "请求系统'unify-query'错误，query_sync: context deadline exceeded SECRET-UPSTREAM",
                        "data": {"error_type": "BKAPIError", "error_code": 3301001},
                    }), 500
                return jsonify({
                    "result": False,
                    "code": 500,
                    "message": "unexpected engine failure SECRET-UPSTREAM",
                    "data": {"error_type": "BKAPIError", "error_code": 3301001},
                }), 500
            if tool_name in ("find_relations", "find_relations_range"):
                code = 400 if args.get("bk_biz_id") == "900008" else 200
                items = [{"code": code, "target_list": []} for _ in args.get("query_list", [])]
                return jsonify({"result": True, "data": {"data": items}})
            return jsonify({"result": True, "data": {
                "path": f"/{gateway}/{stage}/{tail}", "request_path": request.path,
                "tool_args": args,
                **({"alerts": []} if tool_name == "list_alerts" else {}),
                "headers": {key: request.headers.get(key) for key in ("X-Example", "X-Bk-Tenant-Id")},
            }})

        # Use the context tenant to select both legs. User headers are JOB-only.
        if request.headers.get("X-Bk-Tenant-Id") == "shortcut-job":
            if request.method != "POST" or not request.headers.get("X-Bkapi-Authorization"):
                return jsonify({"error": "unexpected method or auth"}), 400
            body = request_body() or {}
            if gateway == "bk-cmdb" and tail == "api/v3/open/hosts/app/2/list_hosts":
                if active_scenario() or not body.get("host_property_filter"):
                    return jsonify({"error": "unexpected headers or missing filter"}), 400
                hosts = [
                    {"bk_host_id": 101, "bk_host_innerip": "10.0.0.1", "bk_cloud_id": 0},
                    {"bk_host_id": 102, "bk_host_innerip": "10.0.0.2", "bk_cloud_id": 27},
                ]
                return jsonify({"result": True, "code": 0, "data": {"count": 2, "info": hosts}})
            if (gateway == "bk-job" and tail == "api/v3/fast_execute_script"
                    and active_scenario() == "JOB-007" and body.get("bk_biz_id") == 2
                    and body.get("account_alias") == "ops" and request.headers.get("Accept") == "application/json"
                    and body.get("target_server") == {"host_id_list": [101, 102]}
                    and body.get("script_content") == "ZWNobyBoZWxsbw=="):
                return jsonify({"result": True, "code": 0, "data": {"job_instance_id": 42}})
            return jsonify({"error": "unexpected job dispatch"}), 400

        if gateway == "bk-cmdb" and tail == "api/v3/open/hosts/modules/read":
            return jsonify(
                [
                    {
                        "bk_biz_id": 2,
                        "bk_host_id": 101,
                        "bk_module_ids": [201, 202],
                    }
                ]
            )

        if gateway == "bk-cmdb" and (
            tail.endswith("/list_hosts")
            or tail.endswith("/list_hosts_topo")
            or tail.endswith("/list_hosts_without_app")
            or tail.endswith("/list_resource_pool_hosts")
        ):
            payload = request.get_json(silent=True) or {}
            page = payload.get("page") or {}
            start = int(page.get("start", 0))
            limit = int(page.get("limit", 500))
            hosts = [
                {
                    "bk_host_id": 101,
                    "bk_host_innerip": "10.0.0.1",
                    "bk_cloud_id": 0,
                    "bk_host_name": "host-101",
                },
                {
                    "bk_host_id": 102,
                    "bk_host_innerip": "10.0.0.2",
                    "bk_cloud_id": 0,
                    "bk_host_name": "host-102",
                },
            ]
            if active_scenario() == "CMDB-007":
                hosts = [
                    {"bk_host_id": 9007199254740992},
                    {"bk_host_id": 9007199254740993},
                    {"bk_host_id": 9223372036854775807},
                ]
            return jsonify(
                {
                    "count": len(hosts),
                    "info": hosts[start : start + limit],
                    "echo": echo_payload(gateway, stage, tail),
                }
            )

        return jsonify(echo_payload(gateway, stage, tail))

    @app.route("/mcp", methods=["POST", "DELETE"])
    def mcp_endpoint():
        if request.method == "DELETE":
            return "", 204
        if request.headers.get("Authorization") != MCP_TOKEN:
            return jsonify({"error": "unauthorized"}), 401
        # Context credentials and tenants must never reach MCP servers.
        if request.headers.get("X-Bkapi-Authorization") or request.headers.get("X-Bk-Tenant-Id"):
            return jsonify({"error": "unexpected_context_identity"}), 403
        rpc = request.get_json(silent=True) or {}
        if "id" not in rpc:  # notifications
            return "", 202
        return mcp_reply(rpc, sse=active_scenario() == "MCP-004")

    return app


if __name__ == "__main__":
    application = create_app()
    application.run(host="0.0.0.0", port=8080)
