# monitor
> skill: bk-cli-monitor

Resolve the business and data source with [[profile list]] or [[find]] before querying Monitor.

### Skills

- bk-cli-monitor/references/quick-start.md

## alarm

Locate the exact alerting configuration and verify the scope with --dry-run before seeking approval to change it.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm create_alarm_notice_group

Create a notice group with the approved receivers, channels, and duty arrangements.

### Tips

- Search for an existing group by name with [[alarm search_alarm_notice_groups]] before creating one.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm create_alarm_shield

Schedule a shield for specific alert dimensions and an approved time window.

### Tips

- Check the category, dimensions, recurrence, and notifications in the proposed configuration.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm create_alarm_strategy

Define alert conditions and route notifications for a metric or other supported scenario.

### Tips

- Resolve notice group IDs with [[alarm search_alarm_notice_groups]] and check the detection window and thresholds before submitting.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm delete_alarm_assign_group

Remove the approved alert assignment groups by ID.

### Tips

- Resolve --group_ids and verify their routing rules with [[alarm search_alarm_assign_groups]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm disable_alarm_shield

End an existing shield so that matching alert notifications can resume.

### Tips

- Verify the active shield and its scope with [[alarm get_alarm_shield]] before confirming.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm get_alarm_action_config

Read an action's enablement state and execution settings using its ID from [[alarm search_alarm_action_configs]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm get_alarm_shield

Inspect the scope and schedule of the shield selected from [[alarm search_alarm_shields]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm get_alarm_strategy

Retrieve the full strategy configuration before modifying it.

### Tips

- Use an exact strategy_id or strategy_name in --conditions. Look up candidates with [[alarm search_alarm_strategies]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm save_alarm_assign_group

Save alert routing rules and priority for an assignment group.

### Tips

- For an update, use the --assign_group_id found with [[alarm search_alarm_assign_groups]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm search_alarm_action_configs

Page through a business's action configurations to find an ID and check whether the action is enabled.

### Tips

- Use [[alarm get_alarm_action_config]] to read the full execution settings.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm search_alarm_assign_groups

Find alert routing groups and compare their rules, priorities, and sources before changing one.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm search_alarm_notice_groups

Find a notification destination by fuzzy name or known IDs before wiring it into a strategy.

### Tips

- Request --with_detail when you need to inspect the group configuration.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm search_alarm_shields

Find shields by active state, category, or time range when investigating notification suppression.

### Tips

- Use the returned ID with [[alarm get_alarm_shield]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm search_alarm_strategies

Narrow down strategies by scenario or search conditions before selecting one for [[alarm get_alarm_strategy]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm update_alarm_action_config

Update the execution settings and enabled state of one action configuration.

### Tips

- Start from the complete settings returned by [[alarm get_alarm_action_config]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm update_alarm_notice_group

Update the duty or notification settings of an existing group identified by [[alarm search_alarm_notice_groups]].

### Skills

- bk-cli-monitor/references/configuration.md

## alarm update_alarm_shield

Revise the timing, recurrence, or notifications of an existing shield.

### Tips

- Read the current schedule with [[alarm get_alarm_shield]] before preparing the change.

### Skills

- bk-cli-monitor/references/configuration.md

## alarm update_alarm_strategy

Apply an approved revision to the full strategy from [[alarm get_alarm_strategy]].

### Tips

- Keep update_time and config_version from the current configuration. Reread and compare the settings if the update conflicts.

### Skills

- bk-cli-monitor/references/configuration.md

## alert

Find an alert in its business and pivot from its details to events, targets, logs, or traces.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_event_tag_detail

Inspect event samples for a specific time bucket returned by [[alert get_alert_event_ts]].

### Tips

- Use the bucket's start time in seconds and keep the interval and source filters aligned.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_event_ts

Chart the event volume for an alert before inspecting a spike with [[alert get_alert_event_tag_detail]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_events

Inspect the individual events behind an alert ID from [[alert list_alerts]].

### Tips

- Page through events with --offset and --limit, or narrow them by source.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_host_target

Identify the hosts affected by the alert selected in [[alert get_alert_info]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_info

Retrieve one alert's details using the numeric alert ID from [[alert list_alerts]].

### Tips

- Pass the numeric alert ID as --id. Keep the original business scope when pivoting to related telemetry.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_k8s_target

Identify the Kubernetes targets associated with an alert before querying their logs or metrics.

### Tips

- Use the alert ID and business from [[alert get_alert_info]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_log_relations

Find log sources related to an alert and use the returned index set to scope [[log search_logs]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_top_n

Rank event field values across an alert window to find the most affected dimensions.

### Tips

- Use explicit --fields and keep the time, status, and search filters aligned with [[alert list_alerts]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_alert_traces

Find traces attached to an alert, then inspect a returned trace ID with [[apm get_trace_detail]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_strategy_detail

Inspect the current strategy using the strategy ID from the alert, passed as --id.

### Tips

- To investigate the configuration when the alert fired, use [[alert get_strategy_snapshot]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert get_strategy_snapshot

Inspect the strategy recorded for an alert when comparing past and current detection behavior.

### Tips

- Pass the numeric alert ID from [[alert get_alert_info]] as --id.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## alert list_alerts

Find alerts in a bounded time window and select a numeric ID for [[alert get_alert_info]].

### Tips

- Add status or query filters before expanding the window.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm

Resolve the application and service before inspecting traces, LLM flows, or profiles.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm calculate_by_range

Compare an application's APM metrics across a time window or baseline.

### Tips

- Resolve --app_name with [[apm list_apm_applications]] and choose the metric group and calculation for the question.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm create_active_profiling_plan

Schedule profiling for approved hosts and processes with explicit collection settings and resource limits.

### Tips

- Inspect business profiling defaults with [[apm get_active_profiling_config]] and confirm the target scope before scheduling.

### Skills

- bk-cli-monitor/references/configuration.md

## apm delete_active_profiling_plan

Remove a scheduled profiling plan after checking its target and schedule in [[apm list_active_profiling_plans]].

### Skills

- bk-cli-monitor/references/configuration.md

## apm find_apm_applications

Locate an APM application by keyword without fetching reporting tokens.

### Tips

- Use the selected application name with [[apm list_apm_services]] or [[apm search_spans]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_active_profiling_config

Inspect the business's active profiling settings before preparing a collection plan.

### Skills

- bk-cli-monitor/references/configuration.md

## apm get_active_profiling_execution

Inspect a scheduled profiling run before looking up its collected samples.

### Tips

- Carry --schedule_type, --scheduled_at, and any --task_id from [[apm search_active_profiling_executions]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_apm_filter_fields

Discover the filter fields supported by the chosen APM application before [[apm search_spans]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_profile_application_service

Find application and service names with profiling support before checking available sample types.

### Tips

- Use [[apm get_profile_type]] after selecting the service.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_profile_label

Discover labels for a profiled service and time window before filtering [[apm query_graph_profile]].

### Tips

- Use the sample type from [[apm get_profile_type]] when scoping labels to a profile type.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_profile_type

Find the sample types collected for an application and service during the selected window.

### Tips

- Use the application and service from [[apm get_profile_application_service]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_span_detail

Read a single operation identified by the span_id returned by [[apm search_spans]].

### Tips

- Use [[apm get_trace_detail]] when you need the full call chain.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm get_trace_detail

Inspect all spans for the trace_id returned by [[apm search_spans]] in the same APM application.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm list_active_profiling_plans

Find a plan's task ID and review its scope before changing the schedule or enabled state.

### Skills

- bk-cli-monitor/references/configuration.md

## apm list_apm_applications

List APM applications in the selected business to obtain the name accepted by [[apm list_apm_services]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm list_apm_services

Locate the service within the application selected through [[apm list_apm_applications]].

### Tips

- Use the returned service name for service-scoped LLM queries.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm llm_mcp_calculate_by_range

Compare LLM metrics over time and break them down using the relevant grouping fields.

### Tips

- Resolve the application and optional service with [[apm list_apm_services]] and choose --cal_type for the metric.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm llm_mcp_search_flows

Inspect the execution flow for a group ID returned by [[apm llm_mcp_search_traces]].

### Tips

- Reuse the grouping field from the search. Include input and output text only when needed and authorized.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm llm_mcp_search_spans

Inspect LLM operations using the trace or span IDs returned by [[apm llm_mcp_search_flows]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm llm_mcp_search_traces

Find LLM traces or conversation groups for a service from [[apm list_apm_services]].

### Tips

- Keep the grouping field and exact group ID for [[apm llm_mcp_search_flows]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm query_active_profiling_result

Rank samples from a completed profiling run, optionally narrowing to a host or process.

### Tips

- Use the run identifiers from [[apm get_active_profiling_execution]], then select a host from [[apm search_active_profiling_host_executions]] if needed.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm query_graph_profile

Build a profiling graph for a service and sample type returned by [[apm get_profile_type]].

### Tips

- Discover valid label filters with [[apm get_profile_label]] before querying or comparing profiles.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm search_active_profiling_executions

Find profiling runs by scheduled time and keep their identifiers for [[apm get_active_profiling_execution]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm search_active_profiling_host_executions

Find hosts with collected profiling data within the scheduled window before ranking samples.

### Tips

- Use the selected host scope with [[apm query_active_profiling_result]].

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm search_spans

Find span and trace IDs within an application and a short time window.

### Tips

- Discover supported filter fields with [[apm get_apm_filter_fields]] before refining the search.

### Skills

- bk-cli-monitor/references/alerts-and-traces.md

## apm switch_active_profiling_plan

Enable or disable scheduled collection for one plan identified by [[apm list_active_profiling_plans]].

### Skills

- bk-cli-monitor/references/configuration.md

## apm update_active_profiling_plan

Change a plan's schedule, targets, process selection, or collection limits using its task ID from [[apm list_active_profiling_plans]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect

Inspect ingestion and storage settings before previewing a proposed change to a collector or index set.

### Skills

- bk-cli-monitor/references/configuration.md

## collect create_bkdata_index_set

Create a searchable index set backed by BkBase tables.

### Tips

- Use [[collect list_result_tables]] with the bkdata scenario to identify the tables for --indexes.

### Skills

- bk-cli-monitor/references/configuration.md

## collect create_custom_report

Create a custom log reporting configuration for a known data link.

### Tips

- Verify --data_link_id and the reporting type, then test any parsing rules with [[collect preview_log_etl]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect create_third_party_es

Register indexes from an available Elasticsearch cluster as a log index set.

### Tips

- Resolve --storage_cluster_id with [[collect list_third_party_es_clusters]] and verify the timestamp field and unit.

### Skills

- bk-cli-monitor/references/configuration.md

## collect fast_create_log_collector

Create a log collector for the selected environment and ingestion scenario.

### Tips

- Verify target nodes or the BCS cluster before submitting and check [[collect get_log_collector_status]] afterward.

### Skills

- bk-cli-monitor/references/configuration.md

## collect fast_update_log_collector

Change the targets or inputs of a collector identified by [[collect get_log_collector]].

### Tips

- Compare the new collection scope with the current scope, then check [[collect get_log_collector_status]] after submitting.

### Skills

- bk-cli-monitor/references/configuration.md

## collect find_log_collectors

Locate a readable log collector by keyword when you need its configuration ID.

### Tips

- Use [[collect get_log_collector]] for full configuration and follow pagination when more candidates are available.

### Skills

- bk-cli-monitor/references/discovery.md

## collect get_log_collector

Inspect the ingestion and storage settings of one collector using its collector_config_id from [[collect list_log_collectors]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect get_log_collector_status

Check deployment and subscription state for a collector after an update or unexpected timeout.

### Tips

- Use the collector_config_id from [[collect get_log_collector]] and narrow to known --task_ids when available.

### Skills

- bk-cli-monitor/references/configuration.md

## collect get_log_index_set

Read an independent index set configuration using the index_set_id from [[log find_index_sets]].

### Tips

- For searchable fields, use [[log get_index_set_fields]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect list_log_collectors

Browse log access entries by scenario or access type when the collector name is unknown.

### Tips

- Use --page and --page_size to continue, then pass the chosen collector_config_id to [[collect get_log_collector]].

### Skills

- bk-cli-monitor/references/discovery.md

## collect list_log_index_set_groups

Find the business's index group IDs before assigning an index set to parent groups.

### Skills

- bk-cli-monitor/references/configuration.md

## collect list_log_storage_clusters

Find eligible log storage cluster IDs before configuring a collector's storage.

### Tips

- Use --cluster_type to narrow candidates and inspect the current storage with [[collect get_log_collector]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect list_result_tables

Find source tables or indexes for a specific access scenario.

### Tips

- Provide a storage cluster ID for the es scenario. Use the bkdata scenario to find a table for [[metric execute_sql_query]].

### Skills

- bk-cli-monitor/references/discovery.md

## collect list_third_party_es_clusters

Find an Elasticsearch cluster ID visible in the business before selecting indexes for [[collect create_third_party_es]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect preview_log_etl

Test how the proposed parser extracts fields from a representative log line before saving it.

### Tips

- Supply one authorized sample and verify field names and types before [[collect update_log_collector_clean_config]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect update_bkdata_index_set

Change the source indexes or fields of an existing BkBase-backed index set.

### Tips

- Read the current index set with [[collect get_log_index_set]] and verify replacement tables with [[collect list_result_tables]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect update_custom_report

Change settings on an existing custom reporting collector.

### Tips

- Use the collector_config_id from [[collect get_log_collector]] and preview new parsing with [[collect preview_log_etl]].

### Skills

- bk-cli-monitor/references/configuration.md

## collect update_log_collector_clean_config

Change how a collector extracts and stores fields for a specific table.

### Tips

- Validate extraction with [[collect preview_log_etl]] and use [[collect get_log_collector]] to preserve the intended storage settings.

### Skills

- bk-cli-monitor/references/configuration.md

## collect update_log_collector_storage

Change retention, cluster, replication, or shard settings for a collector.

### Tips

- Use [[collect get_log_collector]] for the current settings and [[collect list_log_storage_clusters]] for eligible destinations.

### Skills

- bk-cli-monitor/references/configuration.md

## collect update_third_party_es

Change the Elasticsearch source or field mapping for an existing index set.

### Tips

- Resolve the index set with [[collect get_log_index_set]], then verify the cluster, index patterns, and timestamp field.

### Skills

- bk-cli-monitor/references/configuration.md

## collector

Check a collector's deployment state and logs before changing its configuration or retrying a failed instance.

### Skills

- bk-cli-monitor/references/configuration.md

## collector clone_metric_collector

Duplicate an existing configuration after reviewing its plugin, targets, and parameters in [[collector get_metric_collector]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector create_metric_collector

Set up a metric collector for approved targets using a plugin from [[collector list_metric_collector_plugins]].

### Tips

- Read the plugin requirements with [[collector get_metric_collector_plugin]] and check deployment with [[collector get_metric_collector_status]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector delete_metric_collector

Remove a metric collection configuration after checking affected targets with [[collector get_metric_collector]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector get_metric_collector

Inspect one configuration's plugin and settings using its ID from [[collector list_metric_collectors]].

### Tips

- Request target resolution or agent status only when needed for the diagnosis.

### Skills

- bk-cli-monitor/references/configuration.md

## collector get_metric_collector_log

Read deployment logs for a specific collector instance and task identified by [[collector get_metric_collector_status]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector get_metric_collector_plugin

Inspect the exact plugin's configuration requirements before building or modifying a collector.

### Tips

- Resolve --plugin_id through [[collector list_metric_collector_plugins]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector get_metric_collector_status

Find failed deployment instances and task IDs after changing a collector or receiving an uncertain result.

### Tips

- Use the returned IDs with [[collector get_metric_collector_log]] to diagnose the failure.

### Skills

- bk-cli-monitor/references/configuration.md

## collector list_metric_collector_plugins

Find plugin IDs by type, status, or keyword before inspecting a candidate with [[collector get_metric_collector_plugin]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector list_metric_collectors

Find configurations by plugin, collection type, or status and select an ID for [[collector get_metric_collector]].

### Skills

- bk-cli-monitor/references/configuration.md

## collector retry_metric_collector

Retry failed metric collection deployment after checking the cause and current state.

### Tips

- Use [[collector get_metric_collector_status]] to identify the configuration and the affected --instance_id.

### Skills

- bk-cli-monitor/references/configuration.md

## collector toggle_metric_collector

Start or stop collection for the configuration identified by [[collector get_metric_collector]].

### Tips

- Verify the requested --action and check [[collector get_metric_collector_status]] afterward.

### Skills

- bk-cli-monitor/references/configuration.md

## collector update_metric_collector

Revise the plugin settings or target scope of an existing metric collector.

### Tips

- Start with [[collector get_metric_collector]], then check the resulting deployment with [[collector get_metric_collector_status]].

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard

Find a dashboard by folder and UID, then inspect its panels or variables before changing it.

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard create_dashboard

Create a Grafana dashboard with its JSON stored at the intended dashboard path.

### Tips

- Inspect dashboard_paths in the preview and obtain user confirmation. For an existing dashboard, use [[dashboard update_dashboard]].

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard get_dashboard_detail_by_uid

Read a dashboard's saved definition using the UID from [[dashboard get_dashboard_tree_list]].

### Tips

- Use its variable definitions with [[dashboard get_dashboard_variable_value]] when investigating panel filters.

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard get_dashboard_tree_list

Browse a business's dashboard folders and find the UID for [[dashboard get_dashboard_detail_by_uid]].

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard get_dashboard_variable_value

Resolve selectable values for a variable from the dashboard definition.

### Tips

- Take --type and the corresponding query parameters from [[dashboard get_dashboard_detail_by_uid]].

### Skills

- bk-cli-monitor/references/configuration.md

## dashboard update_dashboard

Update the stored dashboard definition while keeping the original UID.

### Tips

- Start with [[dashboard get_dashboard_detail_by_uid]], preview the resolved paths, and obtain user confirmation before submitting.

### Skills

- bk-cli-monitor/references/configuration.md

## event

Identify an event source and its field schema before searching a time window.

### Skills

- bk-cli-monitor/references/discovery.md

## event get_event_view_config

Discover filter fields and operators for the selected event source and window.

### Tips

- Use the source labels and table from [[event list_events]].

### Skills

- bk-cli-monitor/references/discovery.md

## event list_events

Find event tables for a data source and type, optionally including their dimensions.

### Tips

- Pass the selected table to [[event get_event_view_config]] before choosing field filters.

### Skills

- bk-cli-monitor/references/discovery.md

## event search_event_log

Search events in a selected table and bounded time window.

### Tips

- Use [[event get_event_view_config]] to check field names and operators before composing the query.

### Skills

- bk-cli-monitor/references/time-inputs.md

## extract

Inspect authorized hosts, allowed paths, and existing log extraction task status.

### Skills

- bk-cli-monitor/references/discovery.md

## extract get_log_extract_task

Check the state of an existing extraction task using the task ID from its submission record.

### Skills

- bk-cli-monitor/references/discovery.md

## extract list_log_extract_allowed_paths

Check policy-approved paths for selected hosts, topology nodes, or service templates.

### Tips

- Use hosts from [[extract search_log_extract_hosts]] or explicit nodes from [[extract list_log_extract_topology]].

### Skills

- bk-cli-monitor/references/discovery.md

## extract list_log_extract_topology

Find topology nodes visible under the current user's extraction policies before searching for hosts.

### Skills

- bk-cli-monitor/references/discovery.md

## extract search_log_extract_hosts

Find an eligible host by IP, hostname, or operating system.

### Tips

- Use --node_list from [[extract list_log_extract_topology]] to narrow the search.

### Skills

- bk-cli-monitor/references/discovery.md

## find

Discover metrics, index sets, APM applications, collectors, or business spaces when their identifiers are unknown.

### Tips

- Set --type space to resolve the business first. Select one type when advancing its page, and check permission errors per source.

### Skills

- bk-cli-monitor/references/discovery.md

## log

Choose an index set or log scene before narrowing records and following a hit into context.

### Skills

- bk-cli-monitor/references/logs.md

## log analyze_field

Measure the distribution of a field in a specific log source and time window.

### Tips

- Check field names with [[log get_index_set_fields]] or [[log get_scene_log_fields]] before selecting --field_name.

### Skills

- bk-cli-monitor/references/logs.md

## log find_index_sets

Find log index set IDs by keyword without loading each source's field metadata.

### Tips

- Check the selected index set with [[log get_index_set_fields]] before searching.

### Skills

- bk-cli-monitor/references/logs.md

## log get_index_set_fields

Find the searchable fields for the index_set_id from [[log find_index_sets]].

### Tips

- For a routed scene, inspect [[log get_scene_log_fields]].

### Skills

- bk-cli-monitor/references/logs.md

## log get_scene_log_fields

Find searchable log fields for a scene with the intended routing conditions.

### Tips

- Discover scene dimensions with [[log list_log_scenes]] and valid values with [[log list_scene_dimension_values]].

### Skills

- bk-cli-monitor/references/logs.md

## log list_index_sets

Inventory available log index sets in a business to identify a query source.

### Tips

- When you know part of the name, narrow discovery with [[log find_index_sets]].

### Skills

- bk-cli-monitor/references/logs.md

## log list_log_scenes

Find supported log scenes and the dimension keys used to route their queries.

### Tips

- Get valid routing values with [[log list_scene_dimension_values]].

### Skills

- bk-cli-monitor/references/logs.md

## log list_scene_dimension_values

Resolve values for one dynamic dimension from [[log list_log_scenes]] before building a scene query.

### Skills

- bk-cli-monitor/references/logs.md

## log search_index_set_context

Read the lines around a specific hit saved from [[log search_logs]].

### Tips

- Use --from with a successful hit and preserve its original locator fields, including serverIp. The size applies per direction.

### Skills

- bk-cli-monitor/references/logs.md

## log search_log_clustering_pattern

Group similar messages in an index set to identify recurring or new log patterns.

### Tips

- Use an index set ID from [[log find_index_sets]] and restrict the time window before broadening the search.

### Skills

- bk-cli-monitor/references/logs.md

## log search_logs

Search a selected index set or scene for a bounded time window.

### Tips

- For scenes, use --where to route to sources and --filter or --query_string to narrow matching records.

### Skills

- bk-cli-monitor/references/logs.md

## metric

Find a metric and its labels before running PromQL, or resolve a BkBase table for SQL.

### Skills

- bk-cli-monitor/references/metrics.md

## metric execute_range_query

Plot a known PromQL expression over a time window at the resolution set by --step.

### Tips

- Start with the expression and labels from [[metric find_metrics]].

### Skills

- bk-cli-monitor/references/metrics.md

## metric execute_sql_query

Query a BkBase raw-data table in a bounded time window.

### Tips

- Get --table_id from [[collect list_result_tables]] with the bkdata scenario, then keep the query and row limit scoped.

### Skills

- bk-cli-monitor/references/metrics.md

## metric find_metrics

Find PromQL templates by keyword, table, or alert and identify candidate metric sources.

### Tips

- Use --alert_id to derive labels and a time window from an alert in the same business.

### Skills

- bk-cli-monitor/references/metrics.md

## metric list_time_series_groups

Find time-series group table IDs when inspecting metrics reported to a known business.

### Tips

- For wider metric discovery across data sources, use [[metric find_metrics]].

### Skills

- bk-cli-monitor/references/metrics.md

## metric list_time_series_metrics

Read the metric and dimension names for a table ID returned by [[metric list_time_series_groups]].

### Skills

- bk-cli-monitor/references/metrics.md

## permission

Check your access in a business and obtain IAM links when the server reports a missing grant.

### Skills

- bk-cli-monitor/references/troubleshooting.md

## permission apply

Get IAM links for explicitly missing permissions for a tool or module.

### Tips

- Use the resource scope from [[permission check]]. Open the returned links to complete the request in IAM.

### Skills

- bk-cli-monitor/references/troubleshooting.md

## permission check

Check whether the selected tool and resource are authorized before querying data.

### Tips

- Copy the exact tool name from [[tools search]] and supply resource IDs in --body when the contract requires them.

### Skills

- bk-cli-monitor/references/troubleshooting.md

## permission list

Inventory the current user's permissions for a business or module.

### Tips

- For requires_resource entries, provide the concrete resource with [[permission check]].

### Skills

- bk-cli-monitor/references/troubleshooting.md

## profile

Locate and verify a team Profile before using its business and data source bindings in queries.

### Skills

- bk-cli-monitor/references/profiles.md

## profile check

Preflight configured resources and permissions without fetching log bodies or metric samples.

### Tips

- Resolve the intended scope with [[profile show]] and inspect permission_only results before relying on resource metadata.

### Skills

- bk-cli-monitor/references/profiles.md

## profile list

Find available team Profile names and business scopes in the local YAML file.

### Tips

- Use the selected name with [[profile show]] to verify data sources before querying.

### Skills

- bk-cli-monitor/references/profiles.md

## profile show

Inspect the resolved business and observability sources for a named team Profile.

### Tips

- For V2, select --component and --binding where needed to disambiguate the source.

### Skills

- bk-cli-monitor/references/profiles.md

## recording

Inspect or validate a recording rule in the intended space before a user-confirmed save or deployment.

### Skills

- bk-cli-monitor/references/configuration.md

## recording apply_recording_rule

Deploy an existing rule after checking its stored configuration and state with [[recording get_recording_rule]].

### Skills

- bk-cli-monitor/references/configuration.md

## recording create_recording_rule

Save a new recording rule after validating its proposed configuration with [[recording preview_recording_rule]].

### Tips

- Check whether --apply was requested before including it in the change.

### Skills

- bk-cli-monitor/references/configuration.md

## recording delete_recording_rule

Remove a rule identified by [[recording list_recording_rules]] after checking its definition and status.

### Skills

- bk-cli-monitor/references/configuration.md

## recording get_recording_rule

Inspect one saved rule using its ID from [[recording list_recording_rules]].

### Tips

- Request --with_status when checking whether a rule was applied.

### Skills

- bk-cli-monitor/references/configuration.md

## recording list_recording_rules

Find rule IDs by name, application, or status in the selected space.

### Skills

- bk-cli-monitor/references/configuration.md

## recording preview_recording_rule

Ask Monitor to parse a proposed rule before saving it.

### Tips

- Pass a JSON object or YAML string in --config and include the existing ID when validating a revision.

### Skills

- bk-cli-monitor/references/configuration.md

## recording update_recording_rule

Revise a saved rule after checking its ID and configuration with [[recording get_recording_rule]].

### Tips

- Validate the proposed configuration with [[recording preview_recording_rule]] and check whether --apply is needed.

### Skills

- bk-cli-monitor/references/configuration.md

## relation

Trace how resources are related at a point in time or how those relationships change during an incident.

### Skills

- bk-cli-monitor/references/discovery.md

## relation find_relations

Resolve related resources for a known entity at a specific point in time.

### Tips

- Use [[tools schema]] to check the entity and timestamp fields accepted inside --query_list.

### Skills

- bk-cli-monitor/references/discovery.md

## relation find_relations_range

Track resource relationships over an incident window to identify changes in the time series.

### Tips

- Use [[tools schema]] to check the fields accepted inside --query_list and keep the range bounded.

### Skills

- bk-cli-monitor/references/discovery.md

## space

Identify the Monitor space or container cluster that owns the data you need.

### Skills

- bk-cli-monitor/references/discovery.md

## space list_bcs_clusters

Find BCS cluster IDs in the business selected with [[space search_spaces]] before scoping a Kubernetes query.

### Skills

- bk-cli-monitor/references/discovery.md

## space search_spaces

Look up the business scope from a space name before choosing metrics, logs, or APM resources.

### Tips

- Use the exact returned business ID when multiple spaces match.

### Skills

- bk-cli-monitor/references/discovery.md

## status

Check whether local setup and authenticated Monitor access are ready before fetching data.

### Tips

- Use --offline for a local-only check, or --profile to also preflight its configured resources.

### Skills

- bk-cli-monitor/references/troubleshooting.md

## tools

Discover the server's tool names and contracts before choosing a registered command.

### Skills

- bk-cli-monitor/references/discovery.md

## tools schema

Read the current server parameter contract for an exact tool name from [[tools search]].

### Tips

- Use the registered command's help to check its local flags and examples.

### Skills

- bk-cli-monitor/references/discovery.md

## tools search

Find tool names by category or capability in the selected business.

### Tips

- Use [[permission check]] with the resource ID when a result reports requires_resource.

### Skills

- bk-cli-monitor/references/discovery.md

## uptime

Verify the probe endpoint and source nodes before changing a check, then check deployment separately.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime add_uptime_check_task

Create a synthetic check with the approved protocol, endpoint, and probe nodes.

### Tips

- Use [[uptime list_uptime_check_nodes]] for node IDs and [[uptime list_uptime_check_groups]] for optional group IDs.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime apply_uptime_check_task

Deploy a saved check after verifying its endpoint and nodes in [[uptime get_uptime_check_task]].

### Tips

- Check actual deployment with [[uptime get_uptime_check_task_status]].

### Skills

- bk-cli-monitor/references/configuration.md

## uptime clone_uptime_check_task

Copy a check using the task ID from [[uptime list_uptime_check_tasks]].

### Tips

- Inspect the source's target and probe configuration with [[uptime get_uptime_check_task]] before confirming.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime get_uptime_check_task

Inspect a saved check using the task ID from [[uptime list_uptime_check_tasks]].

### Tips

- For actual deployment health, check [[uptime get_uptime_check_task_status]].

### Skills

- bk-cli-monitor/references/configuration.md

## uptime get_uptime_check_task_metrics

Look up metrics for task IDs returned by [[uptime list_uptime_check_tasks]].

### Tips

- Check [[uptime get_uptime_check_task_status]] when a recent change may still be deploying.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime get_uptime_check_task_status

Check whether a particular synthetic test deployed after applying or updating it.

### Tips

- Use the task ID from [[uptime get_uptime_check_task]].

### Skills

- bk-cli-monitor/references/configuration.md

## uptime list_uptime_check_groups

Find group IDs for selecting tasks or assigning a new synthetic check to an existing group.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime list_uptime_check_nodes

Select probe nodes by location, carrier, or runtime availability before creating a check.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime list_uptime_check_tasks

Find check task IDs by protocol, group, node, or status before inspecting a specific task.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime remove_uptime_check_task

Delete a synthetic check after verifying its target in [[uptime get_uptime_check_task]].

### Skills

- bk-cli-monitor/references/configuration.md

## uptime toggle_uptime_check_task

Start or stop an existing check by task ID while retaining its settings.

### Tips

- Verify the requested --status and check [[uptime get_uptime_check_task_status]] afterward.

### Skills

- bk-cli-monitor/references/configuration.md

## uptime update_uptime_check_task

Revise the protocol, endpoint settings, groups, or probe nodes of an existing check.

### Tips

- Read the current configuration with [[uptime get_uptime_check_task]] before preparing the change.

### Skills

- bk-cli-monitor/references/configuration.md
