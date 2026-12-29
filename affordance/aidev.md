# aidev
> skill: bk-cli-aidev

Find the target space with [[list_spaces]], then resolve the exact resource ID before changing an Agent, Skill, credential, or knowledge base.

## list_spaces

Find the space ID for the Agent, knowledge, or Skill workflow you want to run.

### Tips

- Filter by space name with --keyword. Use the returned space_id to scope later queries and writes.

## list_skills

Locate a Skill ID before adding an Agent reference or publishing a replacement.

### Tips

- Search within the intended space and page through the fuzzy results. Verify the exact skill_code before using [[get_skill]].

### Skills

- bk-cli-aidev/references/resources.md

## get_skill

Inspect an existing Skill's configuration before reusing or replacing it.

### Tips

- Take --skill_id from [[list_skills]]. Omit --version for the latest version or select one from [[list_skill_versions]].

### Skills

- bk-cli-aidev/references/resources.md

## list_skill_versions

Find available releases of a Skill before selecting a version to inspect.

### Tips

- Use the Skill ID and space from [[list_skills]]. Pass the chosen version to [[get_skill]].

### Skills

- bk-cli-aidev/references/resources.md

## get_skill_download_url

Retrieve a temporary link to download an existing Skill artifact.

### Tips

- Use --skill_id and --space_id from [[list_skills]]. Keep the expiring link out of shared logs.

### Skills

- bk-cli-aidev/references/resources.md

## upsert_skill

Create or replace a Skill using a previously uploaded ZIP.

### Prerequisites

- Check skill_code and its existing versions. Set url to the stored artifact reference from [[upload_file]] or a verified direct upload.

### Tips

- Set allow_version_overwrite to false to protect an existing version from replacement.

### Skills

- bk-cli-aidev/references/resources.md

## archive_skill

Archive a Skill that should no longer be used.

### Prerequisites

- Resolve --skill_id with [[list_skills]], check Agent dependencies with [[list_resource_references]], and confirm the archive with the user. Include its space_id in the body.

### Skills

- bk-cli-aidev/references/resources.md

## list_mcps

Find available MCP candidates by space, code, or server type.

### Tips

- Filter --mcp_type by apigw or resource. Resolve the intended candidate with [[get_mcp_by_code]] before adding an Agent reference.

### Skills

- bk-cli-aidev/references/resources.md

## get_mcp_by_code

Resolve an exact MCP code to the ID and type needed for an Agent reference.

### Tips

- Specify --mcp_type and --space_id when known. For APIGW MCPs, supply the target --agent_code to check its scope.

### Skills

- bk-cli-aidev/references/resources.md

## get_mcp

Inspect an APIGW or resource MCP after resolving its identity.

### Tips

- Set --mcp_id and --mcp_type from [[get_mcp_by_code]]. Use the owning --space_id.

### Skills

- bk-cli-aidev/references/resources.md

## get_mcp_register_json

Retrieve the registration JSON for configuring an existing MCP in an external client.

### Prerequisites

- Resolve the ID, type, and space with [[get_mcp_by_code]]. Include --agent_code if the APIGW MCP is scoped to that Agent.

### Skills

- bk-cli-aidev/references/resources.md

## get_resource_mcp

Inspect a resource-type MCP's configuration using its known ID.

### Avoid when

- The MCP is type apigw. Use [[get_mcp]] with the matching type.

### Skills

- bk-cli-aidev/references/resources.md

## create_mcp

Register a new MCP service configuration in a space.

### Prerequisites

- Check for an existing code with [[get_mcp_by_code]] and confirm the service's HTTP(S) URL. For custom credentials, obtain credential_id from [[list_credentials]].

### Skills

- bk-cli-aidev/references/resources.md

## list_prompts

Find a reusable Prompt by code or name before referencing or editing it.

### Tips

- Scope the search with --space_id and --prompt_code, then use the selected ID with [[get_prompt]].

### Skills

- bk-cli-aidev/references/resources.md

## get_prompt

Read the content and settings of an existing standalone Prompt.

### Prerequisites

- Use --prompt_id and --space_id from [[list_prompts]].

### Skills

- bk-cli-aidev/references/resources.md

## upsert_prompt

Create or update a reusable standalone Prompt in a space.

### Avoid when

- The instructions are specific to one Agent and can be set inline with [[update_agent]].

### Prerequisites

- Check the exact prompt_code with [[list_prompts]]. Reusing an existing code updates its content.

### Skills

- bk-cli-aidev/references/resources.md

## list_agents

Find an Agent ID before comparing configuration or starting a change.

### Tips

- Filter by --space_id and --agent_code, check all relevant pages, and match the code exactly before using [[get_agent]].

### Skills

- bk-cli-aidev/references/agents.md

## get_agent

Read an Agent's draft for comparison or inspect a published version's configuration.

### Tips

- Use --agent_id from [[list_agents]]. Set --version for a specific published configuration or omit it for the draft.

### Skills

- bk-cli-aidev/references/agents.md

## create_agent

Register a new Agent and obtain the ID used for configuring it.

### Prerequisites

- Confirm the space, name, and code with the user. Check [[list_agents]] for the exact code before creating resources in Developer Center.

### Skills

- bk-cli-aidev/references/agents.md

## update_agent

Apply model, Prompt, or dependency changes to an existing Agent.

### Prerequisites

- Read the draft with [[get_agent]]. Resolve Skill, MCP, and knowledge base references in the target scope before submitting the body.

### Tips

- Check the saved draft before [[publish_agent]].

### Skills

- bk-cli-aidev/references/agents.md

## publish_agent

Submit an Agent draft for publication and get its assigned version.

### Prerequisites

- Review the draft with [[get_agent]] and confirm it is ready to publish.

### Tips

- Omit version to let the platform choose it. Pending and running states indicate that publication is still in progress.

### Skills

- bk-cli-aidev/references/agents.md

## archive_agent

Archive an Agent whose published plugin may then be taken offline asynchronously.

### Prerequisites

- Verify its --agent_id with [[list_agents]] and check its references with [[list_resource_references]]. Confirm the impact with the user and include the real space_id in the body.

### Skills

- bk-cli-aidev/references/agents.md

## append_agent_admins

Add Developer Center plugin administrators while preserving existing members.

### Prerequisites

- Verify the target Agent with [[get_agent]] and confirm each new admin username. Set admins to the selected usernames in the body.

### Skills

- bk-cli-aidev/references/agents.md

## list_tags

Find tag IDs in the current tenant before assigning Agent tags.

### Tips

- Omit --scope_name for the configured Agent tag scope. Use BUSINESS for business tags.

### Skills

- bk-cli-aidev/references/agents.md

## create_knowledgebase

Create a knowledge base container before adding documents.

### Prerequisites

- Check the exact knowledgebase_code in the intended space with [[list_knowledgebases]].

### Tips

- Use the returned base ID as knowledge_base_id when calling [[create_knowledge]].

### Skills

- bk-cli-aidev/references/knowledge.md

## list_knowledgebases

Resolve a knowledge base ID or inspect its current configuration.

### Tips

- The read-only POST accepts filters in the body. Match knowledgebase_code exactly because the filter returns partial matches.

### Skills

- bk-cli-aidev/references/knowledge.md

## get_knowledge_stats

Check knowledge base and document counts or total file sizes in a space.

### Tips

- Use --space_id from [[list_spaces]]. Use [[list_knowledgebases]] to inspect individual bases.

### Skills

- bk-cli-aidev/references/knowledge.md

## update_knowledgebase

Change an existing knowledge base's settings independently of its documents.

### Prerequisites

- Use --id from [[list_knowledgebases]] and compare its settings before applying the body.

### Skills

- bk-cli-aidev/references/knowledge.md

## delete_knowledgebase

Remove a confirmed knowledge base and assess the impact on its documents and consumers.

### Prerequisites

- Confirm the ID, inspect [[list_knowledges]] and [[list_resource_references]], and get user confirmation. Include the real space_id in the body.

### Skills

- bk-cli-aidev/references/knowledge.md

## query_knowledgebase

Test which indexed passages a query retrieves in the target space.

### Tips

- Use the space_id and query in the body. Use [[list_knowledgebases]] when you need configuration or a base ID.

### Skills

- bk-cli-aidev/references/knowledge.md

## list_knowledges

Find document IDs or inspect the contents of a knowledge base directory.

### Tips

- Pass a real space_id in the body and narrow the read-only search by base or directory. Use the returned document ID with [[preview_knowledge]].

### Skills

- bk-cli-aidev/references/knowledge.md

## create_knowledge

Add one document to an existing knowledge base.

### Prerequisites

- Use the ID from [[list_knowledgebases]] as knowledge_base_id and an uploaded artifact URL. Match file_name to the last segment of file_path.

### Skills

- bk-cli-aidev/references/knowledge.md

## batch_create_knowledges

Add several independently specified documents in one submission.

### Prerequisites

- Check the knowledge_base_id and artifact URL for each item.

### Avoid when

- You need to synchronize a directory from one ZIP. Use [[import_knowledge_archive]].

### Skills

- bk-cli-aidev/references/knowledge.md

## update_knowledge

Change one document's content or processing settings.

### Prerequisites

- Use the document --id from [[list_knowledges]]. Review the current content with [[preview_knowledge]] or the settings with [[get_knowledge_index_info]].

### Skills

- bk-cli-aidev/references/knowledge.md

## batch_update_knowledges

Apply a set of edits to several existing documents.

### Prerequisites

- Resolve each document ID using [[list_knowledges]] and verify that each item in the body targets the intended document.

### Skills

- bk-cli-aidev/references/knowledge.md

## delete_knowledge

Remove one confirmed document from a knowledge base.

### Prerequisites

- Verify the document with [[list_knowledges]] and [[preview_knowledge]], then confirm deletion with the user. Set its space_id in the body.

### Skills

- bk-cli-aidev/references/knowledge.md

## batch_delete_knowledges

Remove a confirmed set of documents from a knowledge base.

### Prerequisites

- Match every body ids entry to a document from [[list_knowledges]] in the target space. Confirm the full deletion list with the user.

### Skills

- bk-cli-aidev/references/knowledge.md

## preview_knowledge

Inspect the stored content of an existing document by ID.

### Tips

- Use --id from [[list_knowledges]]. To inspect chunking and retrieval settings, use [[get_knowledge_index_info]].

### Skills

- bk-cli-aidev/references/knowledge.md

## get_knowledge_index_info

Inspect a document's chunking, cleaning, and retrieval settings.

### Tips

- Use the document --id from [[list_knowledges]]. For the stored text, use [[preview_knowledge]].

### Skills

- bk-cli-aidev/references/knowledge.md

## get_knowledge_status

Inspect processing progress or check for an existing ZIP import task.

### Tips

- Reuse the same --space_id and --anchor_path as [[import_knowledge_archive]] when monitoring an import.

### Skills

- bk-cli-aidev/references/knowledge.md

## preview_knowledge_link

Inspect what a remote link returns before importing it as knowledge.

### Tips

- Pass the source URL in the body. For a validity check, use [[verify_knowledge_link]].

### Skills

- bk-cli-aidev/references/knowledge.md

## verify_knowledge_link

Check whether a link is valid for the intended knowledge base type before saving it.

### Tips

- Set url and knowledgebase_type in the body. Use [[preview_knowledge_link]] to inspect the content before import.

### Skills

- bk-cli-aidev/references/knowledge.md

## get_knowledge_structure_header

Inspect the fields in a remote structured file before creating knowledge from it.

### Tips

- Pass space_id and url in the body. Compare the returned headers with the intended field mapping before [[create_knowledge]].

### Skills

- bk-cli-aidev/references/knowledge.md

## list_knowledge_update_frequencies

Discover supported scheduling values before enabling periodic refresh on a document.

### Tips

- Use the chosen value in the creation or update body. Use [[trigger_knowledge_update]] for a one-time refresh.

### Skills

- bk-cli-aidev/references/knowledge.md

## trigger_knowledge_update

Start a refresh of existing knowledge from its configured source.

### Prerequisites

- Use the confirmed document id from [[list_knowledges]] or the intended anchor_path in the body.

### Skills

- bk-cli-aidev/references/knowledge.md

## reclean_knowledge

Rebuild processed knowledge using the current or specified cleaning configuration.

### Prerequisites

- Review [[get_knowledge_index_info]] and supply id or nonempty ids for the intended documents. This starts background processing.

### Skills

- bk-cli-aidev/references/knowledge.md

## import_knowledge_archive

Synchronize a directory from a ZIP by replacing the contents at the target anchor.

### Prerequisites

- Verify the artifact URL and confirm the overwrite with the user. Set anchor_path to /<knowledge-base-id> or a directory below that base.

### Tips

- Track the asynchronous task with [[get_knowledge_status]] using the same anchor_path.

### Skills

- bk-cli-aidev/references/knowledge.md

## list_credential_types

Find the supported credential types and the fields needed to configure each one.

### Tips

- Use the selected type and its field definitions to prepare the body for [[create_credential]].

### Skills

- bk-cli-aidev/references/credentials.md

## list_credentials

Locate an existing credential ID before changing it or using it in a binding.

### Tips

- Filter by --credential_name and --credential_types in the target space. Check references with [[list_credential_references]].

### Skills

- bk-cli-aidev/references/credentials.md

## create_credential

Store a new credential and obtain the ID for later bindings.

### Prerequisites

- Confirm the credential change with the user. Choose the credential_type and required detail fields using [[list_credential_types]]. Keep secret values out of shared logs.

### Skills

- bk-cli-aidev/references/credentials.md

## update_credential

Change an existing credential's configuration or secret values.

### Prerequisites

- Resolve --credential_id with [[list_credentials]], check affected resources with [[list_credential_references]], and confirm the change with the user.

### Skills

- bk-cli-aidev/references/credentials.md

## bind_credential

Associate a stored credential with a confirmed target resource.

### Prerequisites

- Get credential_id from [[list_credentials]]. Verify resource_type, resource_id, and space_id in the body with the user.

### Skills

- bk-cli-aidev/references/credentials.md

## unbind_credential

Remove a credential association from a resource that can operate without it.

### Prerequisites

- Use [[list_credential_references]] to verify the exact binding and confirm with the user before removing access.

### Skills

- bk-cli-aidev/references/credentials.md

## list_credential_references

Find which resources depend on a credential before changing or deleting it.

### Tips

- Pass --credential_id and --space_id from [[list_credentials]]. Use the results to check each affected binding.

### Skills

- bk-cli-aidev/references/credentials.md

## delete_credential

Delete a single credential after confirming its dependencies.

### Prerequisites

- Check [[list_credential_references]] and get user confirmation. Pass the exact --credential_id and put the real space_id in the body.

### Skills

- bk-cli-aidev/references/credentials.md

## batch_delete_credentials

Delete several confirmed credentials in one request.

### Prerequisites

- Verify every credential_ids entry in the target space, check [[list_credential_references]] for each, and confirm the full list with the user.

### Skills

- bk-cli-aidev/references/credentials.md

## list_resource_references

Find the Agents that depend on a resource before changing or archiving it.

### Tips

- Set --instance_id to the resource's ID, then supply its --resource_type and --space_id.

### Skills

- bk-cli-aidev/references/collections.md

## list_collections

Find the collection ID for shared role messages used by an Agent.

### Tips

- Filter by --collection_code in the target space and verify the exact match before using [[get_collection]].

### Skills

- bk-cli-aidev/references/collections.md

## get_collection

Review a role Prompt Collection's messages before referencing or updating it.

### Prerequisites

- Take --collection_id and --space_id from [[list_collections]].

### Skills

- bk-cli-aidev/references/collections.md

## upsert_collection

Create or update role messages shared through a Prompt Collection.

### Prerequisites

- Check the collection_code with [[list_collections]]. Start content with a system message and use nonempty content for every message.

### Tips

- An existing code updates the shared messages. Check [[list_resource_references]] for affected Agents.

### Skills

- bk-cli-aidev/references/collections.md

## apply_cross_space_resources

Request approval for a space to use resources it cannot access yet.

### Prerequisites

- Confirm the target space, resource type, and resource IDs before submitting the approval request.

### Tips

- Keep the returned request ID and check approval before adding the references.

### Skills

- bk-cli-aidev/references/collections.md

## upload_file

Upload a local file and obtain an artifact reference for later processing.

### Tips

- Supply --file and --space_id. The --module default is skill, so choose knowledge for knowledge artifacts. Verify the returned reference before upsert or import.

### Skills

- bk-cli-aidev/references/uploads.md

## get_upload_url

Reserve a temporary single-use upload endpoint for a large artifact.

### Tips

- Set module to skill for Skill ZIPs or use the knowledge default. After uploading, pass the returned url to [[check_upload_status]]. Keep upload_url private.

### Skills

- bk-cli-aidev/references/uploads.md

## check_upload_status

Verify the stored file after a direct upload or an upload timeout.

### Tips

- Use the artifact url from [[get_upload_url]]. Compare the returned size and SHA256 with the local file before syncing the artifact.

### Skills

- bk-cli-aidev/references/uploads.md
