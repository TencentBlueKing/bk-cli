# paas
> skill: bk-cli-paas

Find applications with [[get_minimal_app_list]], then identify the target module with [[list_app_modules]] before inspecting, configuring, or deploying it.

## get_minimal_app_list

Find the PaaS app code for an application the current user can access.

### Tips

- Pass results[].application.code to [[get_app_info]] or [[list_app_modules]] as --app_code.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## get_app_info

Check an application's type, language, modules, and last deployment using its PaaS app code.

### Tips

- Check application.type for cloud_native before using [[create_module]].

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## list_app_modules

Identify the module to target when an application has several deployable components.

### Tips

- Supply --app_code from [[get_minimal_app_list]]. Check is_default and carry the chosen module name into later commands.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## get_repo_branches

Resolve a source revision before deploying a module backed by a code repository.

### Avoid when

- The application uses a prebuilt image and has no code repository.

### Tips

- Copy the selected result's name, type, and revision to version_name, version_type, and revision in [[deploy_with_module]].

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## get_deployments_list

Find past deployment tasks for a module by environment or operator.

### Tips

- Use --limit and --offset to page through history. Use the selected deployment ID with [[get_deployment_result]] or [[streams_history_events]].

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## streams_history_events

Inspect build and rollout log events for a specific deployment task.

### Tips

- Set --channel_id to the task ID from [[get_deployments_list]] and use --last_event_id to continue from a known event.
- Space out requests to stay within the server's rate limit.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## list_processes

Check replica and instance readiness or diagnose restarts in a deployed environment.

### Tips

- Use --env to choose the environment and --release_id when inspecting a specific release.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## module_env_released_info

Inspect release information for a specific application module and environment.

### Tips

- Pass the PaaS app code as --code and the module name as --module_name.
- For offline state and access URLs, use [[module_env_released_state]].

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## module_env_released_state

Check whether a deployed environment is offline and find its access URLs.

### Tips

- Check is_offlined and default_access_entrance.url. An environment with no prior release may return APP_NOT_RELEASED.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## search_standard_log_with_post

Search a module's application stdout for runtime errors.

### Tips

- Filter environment and process_id in the body's query.terms. For a custom window, supply both --start_time and --end_time with --time_range customized.
- For deployment logs, use [[streams_history_events]].

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## create_module

Add a deployable component to an existing cloud-native application.

### Prerequisites

- Verify application.type with [[get_app_info]] and check the proposed name with [[list_app_modules]].

### Tips

- Preview the body with --dry-run after setting name, source_config, and bkapp_spec.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## get_deployment_result

Check whether one deployment task completed and inspect its result.

### Prerequisites

- Use the deployment ID returned by [[deploy_with_module]] or found in [[get_deployments_list]]. Keep the same app and module.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## deploy_with_module

Start a deployment for a particular module and environment.

### Prerequisites

- Confirm the target module and --env. For repository deployments, map the selected result from [[get_repo_branches]] to the version fields in the body.

### Tips

- Keep the returned task ID and check [[get_deployment_result]] for the outcome.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## create_cloud_native_app

Register a new cloud-native application with its source and build method.

### Prerequisites

- Confirm the app code and whether it should build from source or deploy a prebuilt image. For custom_image, specify the image_repository.

### Skills

- bk-cli-paas/references/applications-and-deployments.md

## list_config_vars

Inspect the keys and scopes of environment variables configured for a module.

### Tips

- Set --module explicitly on multi-module applications. Use [[get_config_var]] for a specific key and protect sensitive values in any output you share.

### Skills

- bk-cli-paas/references/config-vars.md

## get_config_var

Check how one environment variable is configured before changing it.

### Tips

- Set --config_var_key from [[list_config_vars]] and keep the same app and module. Sensitive values may be masked.

### Skills

- bk-cli-paas/references/config-vars.md

## set_config_var_value

Create a missing environment variable or update its value for the selected scope.

### Prerequisites

- Check the existing key with [[get_config_var]]. Choose the intended environment_name in the body. _global_ affects the whole module.

### Tips

- Include value when creating the variable and mark sensitive values with is_sensitive.

### Skills

- bk-cli-paas/references/config-vars.md

## list_module_services

Discover which add-on services are bound, shared, or available to a module.

### Tips

- Use the chosen unbound item's uuid as --service_id for [[list_service_possible_plans]].

### Skills

- bk-cli-paas/references/services.md

## list_service_possible_plans

Find the plans a module can use when binding an add-on service.

### Tips

- Take the service UUID from [[list_module_services]]. For [[bind_service]], select plan_id from static_plans or populate env_plan_id_map from env_specific_plans.

### Skills

- bk-cli-paas/references/services.md

## get_module_build_config

Read the current module build settings before preparing a replacement.

### Tips

- Extract the configuration object with --jq '.data' before editing it for [[update_module_build_config]].

### Skills

- bk-cli-paas/references/build-config.md

## update_module_build_config

Replace a module's build settings before its next deployment.

### Prerequisites

- Start with the full object from [[get_module_build_config]]. Preserve use_bk_ci_pipeline explicitly if it should stay enabled because omission resets it to false.

### Tips

- For buildpack builds, choose the stack and ordered buildpack IDs from [[list_module_bp_runtimes]]. Redeploy to apply the change.

### Skills

- bk-cli-paas/references/build-config.md

## list_module_bp_runtimes

Find valid base image and buildpack combinations before changing a module's build configuration.

### Tips

- Copy image to bp_stack_name and use buildpack IDs from that same image entry when calling [[update_module_build_config]].

### Skills

- bk-cli-paas/references/build-config.md

## bind_service

Attach an add-on service to the chosen application module.

### Prerequisites

- Confirm the app code, module, and service UUID. Pick the plan form supported by [[list_service_possible_plans]].

### Tips

- Set module_name explicitly in the body for a multi-module app. Check the binding with [[get_service_instance_by_module]].

### Skills

- bk-cli-paas/references/services.md

## get_service_instance_by_module

Inspect the binding details for an add-on service on a specific module.

### Tips

- Take --service_id from [[list_module_services]]. Check the binding before running [[unbind_service]].

### Skills

- bk-cli-paas/references/services.md

## unbind_service

Detach an add-on service from a module that no longer needs it.

### Prerequisites

- Confirm the service and module with [[get_service_instance_by_module]]. Check that the workload can operate without the binding.

### Skills

- bk-cli-paas/references/services.md
