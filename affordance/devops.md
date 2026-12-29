# devops
> skill: bk-cli-devops

Use [[pipeline]] for BlueKing builds and artifacts, [[codecc]] for scan findings, or [[stream]] for pipelines defined in Gongfeng YAML.

## pipeline

Find a pipeline in a view with [[pipeline get_view_pipelines]] using the English BlueKing project name.

## pipeline get_view_pipelines

Find a pipeline ID when you know the BlueKing project and a view or part of the pipeline name.

### Tips

- Use --viewId allPipeline to search all pipelines and --filterByPipelineName to narrow the results.

## pipeline get_build_list

Find a specific build ID or compare runs of the same pipeline.

### Tips

- Start with --pipelineId from [[pipeline get_view_pipelines]]. Narrow the history with --status, --trigger, or a build number range.
- Pass the selected build ID to [[pipeline get_build_status]].

## pipeline get_build_status

Check whether a known build is still running and inspect stageStatus for the stage that failed.

### Prerequisites

- Use the b- ID from [[pipeline get_build_list]] for --buildId.

## pipeline get_build_start_info

Look up manual startup parameters before preparing the request body for [[pipeline start_build]].

### Prerequisites

- Use the pipeline ID from [[pipeline get_view_pipelines]] and the same project.

## pipeline start_build

Start a new run after checking the pipeline's manual startup parameters.

### Prerequisites

- Read [[pipeline get_build_start_info]] before supplying custom parameters via --body. The CLI sends an empty object if you omit --body.
- Confirm the project, pipeline and startup parameters before executing. Use --dry-run to preview the request.

### Tips

- Use the returned build ID with [[pipeline get_build_status]].

## pipeline stop_build

Interrupt a specific running build by matching its project, pipeline and build IDs.

### Prerequisites

- Match --projectId, --pipelineId and --buildId against [[pipeline get_build_list]], then check the current state with [[pipeline get_build_status]].
- Confirm the interruption before executing and check the build status afterward.

## pipeline get_artifactory_list

Find the artifact path produced by a particular pipeline build.

### Prerequisites

- Use the pipeline and build IDs from [[pipeline get_build_list]] and supply both --page and --pageSize.

### Tips

- Use the selected file's path with [[pipeline get_artifactory_user_download_url]] or [[pipeline get_artifactory_third_party_download_url]].

## pipeline get_artifactory_user_download_url

Get a download link for a user who needs one artifact.

### Prerequisites

- For a pipeline artifact, use --artifactoryType PIPELINE and the --path from [[pipeline get_artifactory_list]]. For a custom repository, use CUSTOM_DIR and its artifact path.

### Avoid when

- A remote service will fetch the artifact. Use [[pipeline get_artifactory_third_party_download_url]].

## pipeline get_artifactory_third_party_download_url

Get a temporary artifact link for a server-side download.

### Prerequisites

- Confirm the repository type and exact artifact path. For build outputs, look up the path with [[pipeline get_artifactory_list]].

### Tips

- Set --ttl in seconds to match the consumer's download window. Share the link only with its intended consumer.

## codecc

Choose a regular scan query by CodeCC task or pipeline ID, or a governance query by CodeCC task or Gongfeng project ID.

## codecc get_task_detail

Check the CodeCC task associated with an ID from its detail page before selecting a defect query.

### Tips

- For a regular task, continue with [[codecc get_defect_detail_by_task_id]]. For a Gongfeng governance task, use [[codecc get_gf_defect_detail_by_task_id]].

## codecc get_defect_detail_by_task_id

Read individual findings for a regular scan using the ID from the CodeCC task page.

### Tips

- Set --buildId to pin the findings to a build. Omit it to view the latest build.
- Use --pageNum and --pageSize to read additional findings.

## codecc get_gf_defect_detail_by_task_id

Read individual Gongfeng governance findings when you know the CodeCC task ID.

### Tips

- Set --buildId to inspect a specific run and --toolName to narrow findings to one scanner.
- With only a Gongfeng project ID, use [[codecc get_gf_defect_detail]].

## codecc get_gf_defect_detail

Read individual governance findings by Gongfeng project ID before you have a CodeCC task ID.

### Tips

- Use --toolName for one scanner or --dimension for a category. The scanner takes precedence when both are supplied.

## codecc get_pipeline_defect_detail

Find regular scan findings directly from the pipeline that produced them.

### Tips

- Take --pipelineId from the pipeline URL and specify --buildId to investigate a historical run.
- For counts by dimension, use [[codecc get_pipeline_defect_statistic]].

## codecc get_defect_statistic_by_task_id

Get a count of findings for a regular CodeCC task before paging through individual defects.

### Tips

- Omit --dimension to get all five dimensions. Use [[codecc get_defect_detail_by_task_id]] to inspect individual findings for the same build.

## codecc get_gf_defect_statistic_by_task_id

Compare governance defect counts for a known CodeCC task across builds.

### Tips

- Set --buildId for each build you want to compare. Omit it to use the latest build.
- Open individual findings with [[codecc get_gf_defect_detail_by_task_id]].

## codecc get_gf_defect_statistic

Get governance counts for a Gongfeng project when you have its repository project ID.

### Tips

- Omit --dimension to get counts for all five reported dimensions. Use [[codecc get_gf_defect_detail]] to inspect findings for the same project.

## codecc get_pipeline_defect_statistic

Check regular CodeCC defect counts using the pipeline ID.

### Tips

- Use --buildId to compare specific pipeline runs and --dimension to keep the comparison within one category.

## stream

Use the numeric Gongfeng project ID to list pipelines, then add the git_ prefix when looking up or triggering one.

## stream get_pipelines_list_info

Find Stream pipeline IDs and YAML paths for a Gongfeng repository.

### Prerequisites

- Supply the numeric Gongfeng project ID as --gitProjectId.

## stream get_name2pipeline_info

Resolve the Stream pipeline ID from the YAML file path in its Gongfeng repository.

### Tips

- Use the repository-relative path for --yamlPath and pass the resolved ID to [[stream get_pipelines_manual_trigger_info]].

## stream get_pipelines_manual_trigger_info

Check the manual trigger inputs for a known Stream pipeline on the branch you intend to run.

### Prerequisites

- Resolve --pipelineId with [[stream get_name2pipeline_info]] and use the target branch for --branchName.

## stream trigger

Run a Stream pipeline against the confirmed repository, YAML path and branch.

### Prerequisites

- Check [[stream get_pipelines_manual_trigger_info]] and supply the complete upstream JSON contract via --body.
- Confirm that project, pipeline, YAML path and branch refer to the same target. Use --dry-run to preview the request before executing.
