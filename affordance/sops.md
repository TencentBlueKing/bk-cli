# sops
> skill: bk-cli-sops

Start with [[project get_user_project_list]] to find a business, then choose [[template]] for flow definitions or [[task]] for runs.

## project

Find the accessible Standard OPS project and confirm which ID namespace to use before calling other modules.

## project get_user_project_list

Find the CMDB business ID for an accessible Standard OPS project.

### Tips

- Match the project name and environment before passing the ID to [[template get_template_list]] or [[task get_task_list]].

## project get_user_project_detail

Check project details, staff groups or executor proxy settings before running a flow.

### Prerequisites

- Start from [[project get_user_project_list]]. Use --scope project when --bk_biz_id contains a Standard OPS project ID.

## template

Find the flow definition, variables and optional nodes before creating a task or saving an execution scheme.

### Skills

- bk-cli-sops/references/modules.md

## template get_template_list

Find a template ID in the destination business before inspecting its variables.

### Tips

- Use --name_keyword to narrow the list, then pass the selected ID to [[template get_template_info]].
- For a shared template, use [[template get_common_template_list]].

## template get_template_info

Inspect a template's pipeline tree and variable definitions before creating a task.

### Tips

- Add --include_constants to inspect variables. Use --template_format yaml when you need the tree in YAML.
- Use [[template get_template_schemes]] to find saved choices of optional nodes.

## template get_common_template_list

Find a shared template before choosing the business where its task will run.

### Tips

- Use the selected template ID with [[template get_common_template_info]]. The lookup needs no business ID.

## template get_common_template_info

Inspect the shared template selected in [[template get_common_template_list]] before creating a task in a business.

### Tips

- Pass the template ID to [[task create_task]] with --template_source common and the destination business ID.

## template get_template_schemes

Find the execution scheme ID that matches the optional nodes you intend to run.

### Tips

- Add --with_constants to inspect scheme variables, then pass the chosen ID to [[task create_task]].

## template preview_task_tree

Inspect the flow tree that results from excluding a specific set of optional nodes.

### Tips

- Put the optional node IDs from [[template get_template_info]] in exclude_task_nodes_id in the body. An empty list keeps all optional nodes.
- For a saved execution scheme, inspect it with [[template get_template_schemes]] before deciding which nodes to exclude.

## template create_template

Save a complete pipeline tree as a template in the confirmed Standard OPS project.

### Prerequisites

- Supply pipeline_tree in --body and check the target business or project with --dry-run before creating it. Set the body format to match a YAML tree.

### Tips

- Check the saved definition with [[template get_template_info]]. Verify that the target gateway publishes this resource if the endpoint is missing.

### Skills

- bk-cli-sops/references/modules.md

## template create_template_scheme

Save a named selection of optional nodes for reuse when creating tasks from a template.

### Prerequisites

- Set name and a nonempty list of optional node IDs in data in the body. Get the IDs from [[template get_template_info]] and preview the write first.

### Tips

- Check the saved scheme with [[template get_template_schemes]].

### Skills

- bk-cli-sops/references/modules.md

## task

Create a task from a template, then start it separately and check its status by task ID.

### Skills

- bk-cli-sops/references/diagnostics.md

## task create_task

Create an unstarted task with the selected template, execution scheme and input values.

### Prerequisites

- Confirm the business and template, then check variables with [[template get_template_info]]. Use --dry-run before creating the task.
- Use scheme IDs from [[template get_template_schemes]]. When selecting a scheme, omit pipeline_tree and leave execute_task_nodes_id and exclude_task_nodes_id empty.

### Tips

- Include name if you supply --body. Use the returned task ID with [[task start_task]] after confirming the inputs.

## task start_task

Start execution of a task that was already created and whose inputs have been checked.

### Prerequisites

- Confirm the task ID and business with [[task get_task_detail]], then preview with --dry-run.

### Tips

- Check [[task get_task_status]] after submission. If the request times out, check [[task get_task_operate_record]] before retrying.

## task operate_task

Pause, resume or revoke a specific task after confirming its current state and the intended effect.

### Prerequisites

- Check [[task get_task_status]] and preview the selected --action on that task with --dry-run.

### Tips

- Use [[task get_task_operate_record]] to see whether the operation was recorded.

## task get_task_list

Find a task ID by name, template or creation interval within a business.

### Tips

- Use --limit 0 when you only need a count.
- Some versions ignore --template_source and --create_info. Verify the selected task with [[task get_task_detail]] before acting on it.

### Skills

- bk-cli-sops/references/diagnostics.md

## task get_task_detail

Check which template and inputs belong to a specific run before starting it or changing its state.

### Tips

- Use --include_webhook_history when investigating a webhook. Use [[task get_task_status]] to inspect execution progress.

## task get_task_status

Find a failed node or track a single task until execution finishes.

### Tips

- Add --with_failed_node_info and --with_ex_data for failure details. Use the runtime node ID with [[node get_task_node_detail]].

### Skills

- bk-cli-sops/references/diagnostics.md

## task get_tasks_status

Poll several known task IDs together within the same business or project scope.

### Tips

- Supply up to 50 positive task IDs in task_id_list in the body. Set include_children_status when you need child execution status.

### Skills

- bk-cli-sops/references/diagnostics.md

## task get_task_operate_record

Check what was recorded for a task after a start, pause, resume or revoke request.

### Tips

- Add --node_id from [[task get_task_status]] to narrow the records to an individual runtime node.

## task modify_constants_for_task

Correct input variables on a created task before it starts.

### Prerequisites

- Confirm the task is unstarted with [[task get_task_status]] and verify the variable keys from [[task get_task_detail]].
- Supply constants in --body, preserving keys such as ${version} literally. Preview the change before submitting.

## node

Use a task's execution tree to find the runtime node ID before investigating logs or attempting recovery.

### Skills

- bk-cli-sops/references/diagnostics.md

## node get_task_node_detail

Inspect a failed node's outputs and retry history before choosing a log source or recovery action.

### Prerequisites

- Take --node_id from [[task get_task_status]] and supply --component_code for a plugin node. For nested execution, pass --subprocess_stack as a JSON array.

### Skills

- bk-cli-sops/references/diagnostics.md

## node get_task_node_data

Compare the inputs supplied to a plugin node with the outputs it produced.

### Prerequisites

- Use the runtime --node_id and --component_code for the target execution. Specify --loop or --subprocess_stack when you need a particular iteration or nested node.

## node get_task_node_log

Read the log for one node execution attempt and page through its entries.

### Prerequisites

- Use the runtime node ID and execution --version from the task execution, then page with --page and --page_size.

## node get_task_plugin_log

Trace a plugin invocation when the failure details provide its trace ID.

### Prerequisites

- Supply the runtime node ID, --plugin_code and --trace_id from the execution being investigated.

### Tips

- Use --scroll_id to continue a scroll returned by the service.

## node get_node_job_executed_log

Read BlueKing JOB output when a task node launched a job and you need its execution logs.

### Tips

- Take the runtime node ID from [[task get_task_status]] and use --target_ip to narrow output to an affected host.

## node operate_node

Recover or control one runtime node after reviewing its failure details and previous attempts.

### Prerequisites

- Take node_id from [[task get_task_status]] and use [[node get_task_node_detail]] to check prior outputs and side effects. Confirm the effect of retrying or skipping before executing.
- Set node_id and action in the JSON body and check the preview with --dry-run.

### Skills

- bk-cli-sops/references/diagnostics.md

## periodic

Manage recurring task definitions and schedules by their periodic task ID.

### Skills

- bk-cli-sops/references/modules.md

## periodic get_periodic_task_list

Find the periodic task ID for a recurring run and check its current schedule.

### Tips

- Add --include_edit_info when preparing an update and set --expected_timezone for the desired IANA time zone.

## periodic get_periodic_task_info

Confirm one schedule's configuration before editing it or after submitting a change.

### Prerequisites

- Set --task_id to the periodic task ID from [[periodic get_periodic_task_list]].

## periodic create_periodic_task

Schedule recurring runs of a template once its inputs and intended frequency are confirmed.

### Prerequisites

- Check the template with [[template get_template_info]]. Provide name and a cron object in --body and preview the request before submitting.

### Tips

- Query [[periodic get_periodic_task_info]] to verify the new schedule.

### Skills

- bk-cli-sops/references/modules.md

## periodic modify_cron_for_periodic_task

Change when an existing periodic task runs.

### Prerequisites

- Check the current schedule with [[periodic get_periodic_task_info]]. Confirm the timing and frequency represented by the new cron object and preview the request.

### Tips

- Read back the schedule after submitting the change.

## periodic modify_constants_for_periodic_task

Update variable values used by future runs of an existing schedule.

### Prerequisites

- Check the periodic task and current variables with [[periodic get_periodic_task_info]] and preview the constants object in --body before submitting.

### Tips

- Preserve the variable keys exactly as defined in the template.

## periodic set_periodic_task_enabled

Enable or disable future scheduled runs by setting an explicit state.

### Prerequisites

- Confirm the periodic task ID and submit a boolean enabled in --body. Preview before executing.

### Tips

- Read back the enablement state with [[periodic get_periodic_task_info]].

## plugin

Find the plugin code and version you need to inspect within a business or project.

### Skills

- bk-cli-sops/references/modules.md

## plugin get_plugin_list

Find an available plugin code in the target business before checking a specific version.

### Tips

- Pass the chosen code to [[plugin get_plugin_detail]].

## plugin get_plugin_detail

Inspect the version of a plugin used by a template or node.

### Prerequisites

- Use --code from [[plugin get_plugin_list]] and pass --version explicitly when inspecting a version other than legacy.

## plugin get_plugin_base_info

Get business-level plugin metadata while surveying available plugins.

### Tips

- For a particular plugin release, use [[plugin get_plugin_detail]] with its code and version.

## analytics

Find mini apps in a business or investigate how much time a task spent executing.

### Skills

- bk-cli-sops/references/modules.md

## analytics get_mini_app_list

Find mini apps available in the selected business or project.

### Tips

- Use --limit 0 to get the count, or page through rows with --limit and --offset.

## analytics get_task_effective_time

Check the effective execution time of a specific Standard OPS task.

### Tips

- Use the task ID from [[task get_task_list]] and set --debug 1 when you need timing details.

## get_template_list

Find a flow template by name in a CMDB business using the flat command.

### Tips

- Pass the selected template ID to [[template get_template_info]] to inspect the tree and variables.

## get_task_list

Find a task ID by keyword in a CMDB business using the flat command.

### Tips

- Use [[task get_task_list]] if you need to filter by template, executor or creation interval.

## get_task_status

Check the execution state of a known task in a CMDB business using the flat command.

### Tips

- For exception data or failed-node details, use [[task get_task_status]].

## get_task_detail

Check a task's name, template and input parameters by task ID using the flat command.

### Tips

- Use [[task get_task_detail]] if you also need webhook history or project scope.

## create_task

Create a task from a template using the flat command and keep the resulting task ID for a separate start request.

### Prerequisites

- Read [[template get_template_info]] and confirm the inputs with --dry-run before creating the task.

### Tips

- To use a saved execution scheme, take its ID from [[template get_template_schemes]] and pass it as --template_schemes_id.

## start_task

Start an existing task by its business and task IDs using the flat command.

### Prerequisites

- Review [[get_task_detail]] and preview with --dry-run before starting execution.

### Tips

- Check [[get_task_status]] afterward. If the request times out, use [[task get_task_operate_record]] before retrying.

## operate_task

Pause, resume or revoke an existing task by task ID using the flat command.

### Prerequisites

- Use [[get_task_status]] to check the current state, then confirm the action and run a preview with --dry-run.
