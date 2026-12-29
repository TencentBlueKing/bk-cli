# apigateway
> skill: bk-cli-apigateway

Start with [[list_gateways]] for discovery or [[query_log_by_request_id]] for a failed request.

## list_gateways

Find a public gateway when you know only its purpose or part of its name.

### Avoid when

- You already know the gateway name. Search its APIs with [[list_gateway_apis]].

### Tips

- Use --keyword for descriptions or --name with --fuzzy for partial names.

### Skills

- bk-cli-apigateway/references/discovery.md

## list_gateway_apis

Find resource names in one gateway before looking up a schema.

### Prerequisites

- Use the name from [[list_gateways]] for --gateway_name.

### Tips

- Keep name in --fields. Pass the selected name to [[retrieve_gateway_api_details]] as --api_name.
- Omit --has_openapi_schema to list APIs with and without a declared schema.

### Skills

- bk-cli-apigateway/references/discovery.md

## retrieve_gateway_api_details

Check the method, path, authentication and schema before calling an API.

### Prerequisites

- Set --gateway_name from [[list_gateways]].
- For --api_name, use the resource name from [[list_gateway_apis]]. Do not use a numeric ID or URL path.

### Tips

- --stage_name selects the target API's stage. --stage selects the stage of bk-apigateway itself.

### Skills

- bk-cli-apigateway/references/discovery.md

## query_log_by_request_id

Trace one request through the gateway.

### Prerequisites

- Set --request_id from the original X-Bkapi-Request-Id response header.

### Tips

- For a 403, distinguish gateway errors from upstream denials before checking app grants with [[list_current_app_permissions]].

### Skills

- bk-cli-shared/references/api-debug.md

## list_current_app_permissions

Check whether the calling app already has access to an API.

### Tips

- Page through gateway and resource separately. Increase --offset by the number of rows returned until you reach data.data.count for each.
- Check expiry before deciding whether [[apply_gateway_permission]] is needed.

### Skills

- bk-cli-apigateway/references/permissions.md

## apply_gateway_permission

Request missing gateway access for the authenticated app.

### Avoid when

- The upstream service denied business access. Follow the service's own access process.

### Prerequisites

- Check [[list_current_app_permissions]] first. Use app credentials and get explicit user confirmation for each submission.

### Skills

- bk-cli-apigateway/references/permissions.md

## demo_action

See how the demo combines local inputs with a gateway list response.

### Avoid when

- For a real gateway lookup, use [[list_gateways]].

### Tips

- Use --dry-run to inspect sample inputs offline. The command echoes --body and --public locally, so use dummy data.
