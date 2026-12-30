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

package system

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"

	json "github.com/goccy/go-json"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func testBuildDeps(warnWriter *bytes.Buffer) systemcmd.BuildDeps {
	var writer io.Writer
	if warnWriter != nil {
		writer = warnWriter
	}
	return systemcmd.BuildDeps{
		GetContext: func() string { return "" },
		IsDryRun:   func() bool { return false },
		IsVerbose:  func() bool { return false },
		WarnWriter: writer,
	}
}

var _ = Describe("registerSystemSpecs", func() {
	It("embeds system-local YAML files", func() {
		cmdbData, err := fs.ReadFile(actionsFS, "cmdb/actions.yaml")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(cmdbData)).To(ContainSubstring("name: cmdb"))

		apigatewayData, err := fs.ReadFile(actionsFS, "apigateway/actions.yaml")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(apigatewayData)).To(ContainSubstring("name: apigateway"))

		subsystemData, err := fs.ReadFile(actionsFS, "testdata/subsystem/actions.yaml")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(subsystemData)).To(ContainSubstring("name: subsystem"))
	})

	It("registers a YAML-driven system", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: list_items
    description: "List items"
    method: GET
    path: "/api/v1/items/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: keyword
        in: query
        type: string
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		actionCmd, _, err := root.Find([]string{"demo", "list_items"})
		Expect(err).NotTo(HaveOccurred())
		Expect(actionCmd.Flag(syslib.ActionStageFlagName)).NotTo(BeNil())
		Expect(actionCmd.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(actionCmd.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())
		Expect(actionCmd.Flag("keyword")).NotTo(BeNil())
	})

	It("surfaces YAML examples and schema hint in action help", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: update_item
    description: "Update item"
    method: PUT
    path: "/api/v1/items/{id}/"
    body_schema: |
      {
        "type": "object",
        "properties": {
          "name": {"type": "string"}
        }
      }
    body_required: true
    examples:
      - >-
        bk-cli demo update_item --id 42 --body '{"name":"demo"}'
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: id
        in: path
        type: string
        required: true
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		actionCmd, _, err := root.Find([]string{"demo", "update_item"})
		Expect(err).NotTo(HaveOccurred())

		var help bytes.Buffer
		actionCmd.SetOut(&help)
		Expect(actionCmd.Help()).To(Succeed())

		helpText := help.String()
		usageIndex := strings.Index(helpText, "Usage:")
		examplesIndex := strings.Index(helpText, "Examples:")
		schemaIndex := strings.Index(helpText, "Request body schema:")
		flagsIndex := strings.Index(helpText, "Flags:")
		Expect(usageIndex).NotTo(Equal(-1))
		Expect(examplesIndex).To(BeNumerically(">", usageIndex))
		Expect(schemaIndex).To(BeNumerically(">", examplesIndex))
		Expect(flagsIndex).To(BeNumerically(">", schemaIndex))
		Expect(helpText).To(ContainSubstring(`--body '{"name":"demo"}'`))
		Expect(helpText).To(ContainSubstring("Run with -h --body-schema"))
		Expect(helpText).To(ContainSubstring("[Required] JSON request body"))
		Expect(helpText).NotTo(ContainSubstring("Request body example:"))
		Expect(helpText).NotTo(ContainSubstring(`"properties": {`))
		Expect(actionCmd.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())
	})

	It("prints only the YAML body schema when help uses --body-schema", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: update_item
    description: "Update item"
    method: PUT
    path: "/api/v1/items/{id}/"
    body_schema: |
      {
        "type": "object",
        "properties": {
          "name": {"type": "string"}
        }
      }
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: id
        in: path
        type: string
        required: true
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		var help bytes.Buffer
		root.SetOut(&help)
		root.SetArgs([]string{"demo", "update_item", "-h", "--body-schema"})
		Expect(root.Execute()).To(Succeed())

		Expect(help.String()).To(HavePrefix("Request body schema:\n"))
		Expect(help.String()).To(ContainSubstring(`"name": {"type": "string"}`))
		Expect(help.String()).NotTo(ContainSubstring("Usage:"))
		Expect(help.String()).NotTo(ContainSubstring("Request body example:"))
	})

	It("rejects --body-schema without help before executing a YAML action", func() {
		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: update_item
    description: "Update item"
    method: PUT
    path: "/api/v1/items/{id}/"
    body_schema: |
      {"type": "object"}
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: id
        in: path
        type: string
        required: true
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		root.SetArgs([]string{"demo", "update_item", "--id", "42", "--body-schema"})
		err = root.Execute()
		Expect(err).To(MatchError("--body-schema is a help modifier; use -h --body-schema"))
	})

	It("rejects a missing required body before resolving runtime", func() {
		oldConfigDir, hadConfigDir := os.LookupEnv("BK_CLI_CONFIG_DIR")
		tmpDir := GinkgoT().TempDir()
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", tmpDir)).To(Succeed())
		DeferCleanup(func() {
			if hadConfigDir {
				Expect(os.Setenv("BK_CLI_CONFIG_DIR", oldConfigDir)).To(Succeed())
				return
			}
			Expect(os.Unsetenv("BK_CLI_CONFIG_DIR")).To(Succeed())
		})

		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: create_item
    description: "Create item"
    method: POST
    path: "/api/v1/items/"
    body_required: true
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		root.SetArgs([]string{"demo", "create_item"})
		err = root.Execute()
		Expect(err).To(HaveOccurred())

		cliErr, ok := err.(*output.CLIError)
		Expect(ok).To(BeTrue())
		Expect(cliErr.Code).To(Equal("missing_param"))
		Expect(cliErr.Message).To(ContainSubstring("required parameter --body is missing"))
	})

	It("surfaces YAML header params in --header help without generating a dedicated flag", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: traceable_action
    description: "Action with documented headers"
    method: GET
    path: "/api/v1/items/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: keyword
        in: query
        type: string
      - name: X-Request-Id
        in: header
        type: string
        description: "Request ID"
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		actionCmd, _, err := root.Find([]string{"demo", "traceable_action"})
		Expect(err).NotTo(HaveOccurred())
		Expect(actionCmd.Flag("keyword")).NotTo(BeNil())
		Expect(actionCmd.Flag("X-Request-Id")).To(BeNil())
		Expect(actionCmd.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())
		Expect(
			actionCmd.Flag(syslib.ActionHeaderFlagName).Usage,
		).To(
			ContainSubstring(`--header "X-Request-Id:value_example"`),
		)
	})

	It("registers a Go-implemented system without YAML", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "logic",
				Description: "Logic service",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{
						Use:   "orchestrate",
						Short: "Run orchestration logic",
					})
					return nil
				},
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(err).NotTo(HaveOccurred())

		actionCmd, _, err := root.Find([]string{"logic", "orchestrate"})
		Expect(err).NotTo(HaveOccurred())
		Expect(actionCmd.Name()).To(Equal("orchestrate"))
	})

	It("registers a mixed system with YAML and Go actions", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"apigateway/actions.yaml": {
				Data: []byte(`
name: apigateway
gateway_name: bk-apigateway
description: "API Gateway"
actions:
  - name: list_gateways
    description: "List gateways"
    method: GET
    path: "/api/v2/open/gateways/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "apigateway",
				Description: "API Gateway",
				YAMLFile:    "apigateway/actions.yaml",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{
						Use:   "demo_action",
						Short: "Example Go-implemented action",
					})
					return nil
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		systemCmd, _, err := root.Find([]string{"apigateway"})
		Expect(err).NotTo(HaveOccurred())
		Expect(systemCmd.Commands()).To(HaveLen(2))

		yamlCmd, _, err := root.Find([]string{"apigateway", "list_gateways"})
		Expect(err).NotTo(HaveOccurred())
		Expect(yamlCmd.Name()).To(Equal("list_gateways"))

		goCmd, _, err := root.Find([]string{"apigateway", "demo_action"})
		Expect(err).NotTo(HaveOccurred())
		Expect(goCmd.Name()).To(Equal("demo_action"))
	})

	It("registers parent actions and one-level subsystem actions independently", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"devops/actions.yaml": {
				Data: []byte(`
name: devops
gateway_name: devops
description: "DevOps parent commands"
actions:
  - name: status
    description: "Show DevOps status"
    method: GET
    path: "/status"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
`),
			},
			"devops/pipeline/actions.yaml": {
				Data: []byte(`
name: pipeline
gateway_name: devops-pipeline
description: "DevOps pipeline commands"
actions:
  - name: get_build_list
    description: "List pipeline builds"
    method: GET
    path: "/v4/projects/{project_id}/builds"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
    params:
      - name: project_id
        in: path
        type: string
        required: true
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "devops",
				Description: "DevOps commands",
				YAMLFile:    "devops/actions.yaml",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{
						Use:   "parent_go",
						Short: "Parent Go action",
					})
					return nil
				},
				Subsystems: []systemcmd.SystemSpec{
					{
						Name:        "pipeline",
						Description: "Pipeline commands",
						YAMLFile:    "devops/pipeline/actions.yaml",
						RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
							parent.AddCommand(&cobra.Command{
								Use:   "start_build",
								Short: "Start a pipeline build",
							})
							return nil
						},
					},
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		parentYAML, _, err := root.Find([]string{"devops", "status"})
		Expect(err).NotTo(HaveOccurred())
		Expect(parentYAML.Name()).To(Equal("status"))

		parentGo, _, err := root.Find([]string{"devops", "parent_go"})
		Expect(err).NotTo(HaveOccurred())
		Expect(parentGo.Name()).To(Equal("parent_go"))

		subsystemYAML, _, err := root.Find([]string{"devops", "pipeline", "get_build_list"})
		Expect(err).NotTo(HaveOccurred())
		Expect(subsystemYAML.Name()).To(Equal("get_build_list"))
		Expect(subsystemYAML.Flag("project_id")).NotTo(BeNil())

		subsystemGo, _, err := root.Find([]string{"devops", "pipeline", "start_build"})
		Expect(err).NotTo(HaveOccurred())
		Expect(subsystemGo.Name()).To(Equal("start_build"))
	})

	It("rejects unknown action names under system command groups", func() {
		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: list_items
    description: "List items"
    method: GET
    path: "/api/v1/items/"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: false
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		systemCmd, _, err := root.Find([]string{"demo"})
		Expect(err).NotTo(HaveOccurred())
		Expect(systemCmd.Args).NotTo(BeNil())

		err = systemCmd.Args(systemCmd, []string{"missing_action"})
		Expect(err).To(MatchError(ContainSubstring(`unknown command "missing_action" for "bk-cli demo"`)))
	})

	It("rejects unknown action names under subsystem command groups", func() {
		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}
		yamlFS := fstest.MapFS{
			"devops/pipeline/actions.yaml": {
				Data: []byte(`
name: pipeline
gateway_name: devops-pipeline
description: "Pipeline commands"
actions:
  - name: get_build_list
    method: GET
    path: "/builds"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "devops",
				Description: "DevOps commands",
				Subsystems: []systemcmd.SystemSpec{
					{
						Name:        "pipeline",
						Description: "Pipeline commands",
						YAMLFile:    "devops/pipeline/actions.yaml",
					},
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		subsystemCmd, _, err := root.Find([]string{"devops", "pipeline"})
		Expect(err).NotTo(HaveOccurred())
		Expect(subsystemCmd.Args).NotTo(BeNil())

		err = subsystemCmd.Args(subsystemCmd, []string{"missing_action"})
		Expect(
			err,
		).To(
			MatchError(ContainSubstring(`unknown command "missing_action" for "bk-cli devops pipeline"`)),
		)
	})

	It("rejects extra positional arguments for YAML actions", func() {
		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: list_items
    description: "List items"
    method: GET
    path: "/api/v1/items/"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: false
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		root.SetArgs([]string{"demo", "list_items", "extra"})
		err = root.Execute()
		Expect(err).To(MatchError(ContainSubstring(`unknown command "extra" for "bk-cli demo list_items"`)))
	})

	It("rejects extra positional arguments for Go actions", func() {
		root := &cobra.Command{
			Use:           "bk-cli",
			SilenceUsage:  true,
			SilenceErrors: true,
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "logic",
				Description: "Logic service",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{
						Use:   "orchestrate",
						Short: "Run orchestration logic",
						RunE: func(cmd *cobra.Command, args []string) error {
							return nil
						},
					})
					return nil
				},
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(err).NotTo(HaveOccurred())

		root.SetArgs([]string{"logic", "orchestrate", "extra"})
		err = root.Execute()
		Expect(err).To(MatchError(ContainSubstring(`unknown command "extra" for "bk-cli logic orchestrate"`)))
	})

	It("returns an error when a parent YAML action conflicts with a subsystem name", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"devops/actions.yaml": {
				Data: []byte(`
name: devops
gateway_name: devops
description: "DevOps parent commands"
actions:
  - name: pipeline
    description: "Conflicting parent action"
    method: GET
    path: "/pipeline"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
`),
			},
			"devops/pipeline/actions.yaml": {
				Data: []byte(`
name: pipeline
gateway_name: devops-pipeline
description: "Pipeline commands"
actions:
  - name: get_build_list
    method: GET
    path: "/builds"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:     "devops",
				YAMLFile: "devops/actions.yaml",
				Subsystems: []systemcmd.SystemSpec{
					{Name: "pipeline", YAMLFile: "devops/pipeline/actions.yaml"},
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).To(MatchError(ContainSubstring(`system "devops" has duplicate child command "pipeline"`)))
	})

	It("returns an error when a parent Go action conflicts with a subsystem name", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"devops/pipeline/actions.yaml": {
				Data: []byte(`
name: pipeline
gateway_name: devops-pipeline
description: "Pipeline commands"
actions:
  - name: get_build_list
    method: GET
    path: "/builds"
    authConfig:
      appVerifiedRequired: false
      userVerifiedRequired: true
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name: "devops",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{Use: "pipeline"})
					return nil
				},
				Subsystems: []systemcmd.SystemSpec{
					{Name: "pipeline", YAMLFile: "devops/pipeline/actions.yaml"},
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(err).To(MatchError(ContainSubstring(`system "devops" has duplicate child command "pipeline"`)))
	})

	It("returns an error for duplicate subsystem names under one system", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name: "devops",
				Subsystems: []systemcmd.SystemSpec{
					{
						Name: "pipeline",
						RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
							parent.AddCommand(&cobra.Command{Use: "list"})
							return nil
						},
					},
					{
						Name: "pipeline",
						RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
							parent.AddCommand(&cobra.Command{Use: "start"})
							return nil
						},
					},
				},
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(err).To(MatchError(ContainSubstring(`system "devops" has duplicate subsystem "pipeline"`)))
	})

	It("rejects nested subsystem definitions beyond one level", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name: "devops",
				Subsystems: []systemcmd.SystemSpec{
					{
						Name: "pipeline",
						Subsystems: []systemcmd.SystemSpec{
							{Name: "build"},
						},
					},
				},
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(
			err,
		).To(
			MatchError(
				ContainSubstring(
					`system "devops.pipeline" cannot define nested subsystems; only one subsystem level is supported`,
				),
			),
		)
	})

	It("registers representative shipped actions for each built-in system", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)
		Expect(err).NotTo(HaveOccurred())

		for _, path := range [][]string{
			{"apigateway", "list_gateways"},
			{"apigateway", "demo_action"},
			{"aidev", "list_spaces"},
			{"bcs", "cluster_manager", "update_auto_scaling_option"},
			{"bcs", "cluster_manager", "create_cluster"},
			{"bcs", "cluster_manager", "delete_nodes_from_cluster"},
			{"bcs", "cluster_manager", "update_node_group"},
			{"bcs", "cluster_manager", "clean_nodes_in_group_v2"},
			{"paas", "get_minimal_app_list"},
			{"paas", "get_app_info"},
			{"paas", "list_app_modules"},
			{"paas", "get_repo_branches"},
			{"paas", "get_deployments_list"},
			{"paas", "streams_history_events"},
			{"paas", "list_processes"},
			{"paas", "module_env_released_info"},
			{"paas", "module_env_released_state"},
			{"paas", "search_standard_log_with_post"},
			{"paas", "create_module"},
			{"paas", "get_deployment_result"},
			{"paas", "deploy_with_module"},
			{"paas", "create_cloud_native_app"},
			{"paas", "list_config_vars"},
			{"paas", "get_config_var"},
			{"paas", "set_config_var_value"},
			{"paas", "list_module_services"},
			{"paas", "list_service_possible_plans"},
			{"paas", "get_module_build_config"},
			{"paas", "update_module_build_config"},
			{"paas", "list_module_bp_runtimes"},
			{"paas", "bind_service"},
			{"paas", "get_service_instance_by_module"},
			{"paas", "unbind_service"},
			{"cmdb", "search_business"},
			{"cmdb", "create_set"},
			{"job", "get_job_instance_status"},
			{"job", "fast_execute_script"},
			{"sops", "get_template_list"},
			{"sops", "create_task"},
			{"gse", "list_agent_state"},
			{"gse", "list_agent_info"},
			{"devops", "pipeline", "get_build_list"},
			{"devops", "pipeline", "start_build"},
			{"devops", "codecc", "get_task_detail"},
			{"devops", "stream", "trigger"},
			{"nodeman", "install_job"},
			{"nodeman", "get_job_details"},
			{"monitor", "tools", "search"},
			{"monitor", "permission", "list"},
			{"monitor", "permission", "check"},
			{"monitor", "permission", "apply"},
			{"monitor", "profile", "list"},
			{"monitor", "profile", "show"},
			{"monitor", "profile", "check"},
			{"monitor", "status"},
			{"monitor", "space", "search_spaces"},
			{"monitor", "log", "search_logs"},
			{"monitor", "log", "search_index_set_context"},
			{"monitor", "metric", "execute_range_query"},
			{"monitor", "alert", "list_alerts"},
			{"monitor", "apm", "search_spans"},
			{"monitor", "extract", "get_log_extract_task"},
		} {
			actionCmd, _, findErr := root.Find(path)
			Expect(findErr).NotTo(HaveOccurred(), strings.Join(path, " "))
			Expect(actionCmd).NotTo(BeNil(), strings.Join(path, " "))
		}
	})

	It("registers BCS cluster_manager YAML actions with generated request flags", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)
		Expect(err).NotTo(HaveOccurred())

		updateAutoScalingOption, _, err := root.Find([]string{
			"bcs",
			"cluster_manager",
			"update_auto_scaling_option",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(updateAutoScalingOption.Flag("clusterID")).NotTo(BeNil())
		Expect(updateAutoScalingOption.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(updateAutoScalingOption.Flag(syslib.ActionBodyFlagName).Usage).To(ContainSubstring("[Required]"))
		Expect(updateAutoScalingOption.Flag(syslib.ActionStageFlagName)).NotTo(BeNil())
		Expect(updateAutoScalingOption.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())

		deleteNodes, _, err := root.Find([]string{
			"bcs",
			"cluster_manager",
			"delete_nodes_from_cluster",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(deleteNodes.Flag("clusterID")).NotTo(BeNil())
		Expect(deleteNodes.Flag("nodes")).NotTo(BeNil())
		Expect(deleteNodes.Flag("isForce")).NotTo(BeNil())
		Expect(deleteNodes.Flag("onlyDeleteInfo")).NotTo(BeNil())

		updateNodeTemplate, _, err := root.Find([]string{
			"bcs",
			"cluster_manager",
			"update_node_template",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(updateNodeTemplate.Flag("projectID")).NotTo(BeNil())
		Expect(updateNodeTemplate.Flag("nodeTemplateID")).NotTo(BeNil())

		deleteTemplateConfig, _, err := root.Find([]string{
			"bcs",
			"cluster_manager",
			"delete_template_config",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(deleteTemplateConfig.Flag("templateConfigID")).NotTo(BeNil())
		Expect(deleteTemplateConfig.Flag("businessID")).NotTo(BeNil())
		Expect(deleteTemplateConfig.Flag("projectID")).NotTo(BeNil())
	})

	It("registers PaaS YAML actions with generated flags", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)
		Expect(err).NotTo(HaveOccurred())

		getDeploymentResult, _, err := root.Find([]string{
			"paas",
			"get_deployment_result",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(getDeploymentResult.Flag("app_code")).NotTo(BeNil())
		Expect(getDeploymentResult.Flag("module")).NotTo(BeNil())
		Expect(getDeploymentResult.Flag("deployment_id")).NotTo(BeNil())
		Expect(getDeploymentResult.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(getDeploymentResult.Flag(syslib.ActionStageFlagName)).NotTo(BeNil())
		Expect(getDeploymentResult.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())

		releasedInfo, _, err := root.Find([]string{
			"paas",
			"module_env_released_info",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(releasedInfo.Flag("code")).NotTo(BeNil())
		Expect(releasedInfo.Flag("module_name")).NotTo(BeNil())
		Expect(releasedInfo.Flag("module_name").DefValue).To(Equal("default"))
		Expect(releasedInfo.Flag("environment")).NotTo(BeNil())

		minimalList, _, err := root.Find([]string{
			"paas",
			"get_minimal_app_list",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(minimalList.Flag("app_status")).NotTo(BeNil())
		Expect(minimalList.Flag("source_origin")).NotTo(BeNil())

		appInfo, _, err := root.Find([]string{
			"paas",
			"get_app_info",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(appInfo.Flag("app_code")).NotTo(BeNil())

		modules, _, err := root.Find([]string{
			"paas",
			"list_app_modules",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(modules.Flag("app_code")).NotTo(BeNil())
		Expect(modules.Flag("source_origin")).NotTo(BeNil())

		branches, _, err := root.Find([]string{
			"paas",
			"get_repo_branches",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(branches.Flag("app_code")).NotTo(BeNil())
		Expect(branches.Flag("module")).NotTo(BeNil())
		Expect(branches.Flag("module").DefValue).To(Equal("default"))

		deployments, _, err := root.Find([]string{
			"paas",
			"get_deployments_list",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(deployments.Flag("app_code")).NotTo(BeNil())
		Expect(deployments.Flag("module")).NotTo(BeNil())
		Expect(deployments.Flag("module").DefValue).To(Equal("default"))
		Expect(deployments.Flag("environment")).NotTo(BeNil())
		Expect(deployments.Flag("operator")).NotTo(BeNil())
		Expect(deployments.Flag("limit")).NotTo(BeNil())
		Expect(deployments.Flag("offset")).NotTo(BeNil())

		streamEvents, _, err := root.Find([]string{
			"paas",
			"streams_history_events",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(streamEvents.Flag("channel_id")).NotTo(BeNil())
		Expect(streamEvents.Flag("last_event_id")).NotTo(BeNil())

		processes, _, err := root.Find([]string{
			"paas",
			"list_processes",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(processes.Flag("app_code")).NotTo(BeNil())
		Expect(processes.Flag("module")).NotTo(BeNil())
		Expect(processes.Flag("module").DefValue).To(Equal("default"))
		Expect(processes.Flag("env")).NotTo(BeNil())
		Expect(processes.Flag("release_id")).NotTo(BeNil())

		releasedState, _, err := root.Find([]string{
			"paas",
			"module_env_released_state",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(releasedState.Flag("code")).NotTo(BeNil())
		Expect(releasedState.Flag("module_name")).NotTo(BeNil())
		Expect(releasedState.Flag("module_name").DefValue).To(Equal("default"))
		Expect(releasedState.Flag("environment")).NotTo(BeNil())

		standardLog, _, err := root.Find([]string{
			"paas",
			"search_standard_log_with_post",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(standardLog.Flag("app_code")).NotTo(BeNil())
		Expect(standardLog.Flag("module")).NotTo(BeNil())
		Expect(standardLog.Flag("module").DefValue).To(Equal("default"))
		Expect(standardLog.Flag("time_range")).NotTo(BeNil())
		Expect(standardLog.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(standardLog.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		createModule, _, err := root.Find([]string{
			"paas",
			"create_module",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(createModule.Flag("app_code")).NotTo(BeNil())
		Expect(createModule.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(createModule.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		deployWithModule, _, err := root.Find([]string{
			"paas",
			"deploy_with_module",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(deployWithModule.Flag("app_code")).NotTo(BeNil())
		Expect(deployWithModule.Flag("module")).NotTo(BeNil())
		Expect(deployWithModule.Flag("module").DefValue).To(Equal("default"))
		Expect(deployWithModule.Flag("env")).NotTo(BeNil())

		configVars, _, err := root.Find([]string{
			"paas",
			"list_config_vars",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(configVars.Flag("app_code")).NotTo(BeNil())
		Expect(configVars.Flag("module")).NotTo(BeNil())
		Expect(configVars.Flag("module").DefValue).To(Equal("default"))

		configVar, _, err := root.Find([]string{
			"paas",
			"get_config_var",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(configVar.Flag("app_code")).NotTo(BeNil())
		Expect(configVar.Flag("module")).NotTo(BeNil())
		Expect(configVar.Flag("module").DefValue).To(Equal("default"))
		Expect(configVar.Flag("config_var_key")).NotTo(BeNil())

		setConfigVar, _, err := root.Find([]string{
			"paas",
			"set_config_var_value",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(setConfigVar.Flag("app_code")).NotTo(BeNil())
		Expect(setConfigVar.Flag("module")).NotTo(BeNil())
		Expect(setConfigVar.Flag("module").DefValue).To(Equal("default"))
		Expect(setConfigVar.Flag("config_var_key")).NotTo(BeNil())
		Expect(setConfigVar.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(setConfigVar.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		moduleServices, _, err := root.Find([]string{
			"paas",
			"list_module_services",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(moduleServices.Flag("app_code")).NotTo(BeNil())
		Expect(moduleServices.Flag("module")).NotTo(BeNil())
		Expect(moduleServices.Flag("module").DefValue).To(Equal("default"))

		for _, name := range []string{
			"list_service_possible_plans", "get_module_build_config",
			"update_module_build_config", "list_module_bp_runtimes",
		} {
			action, _, findErr := root.Find([]string{"paas", name})
			Expect(findErr).NotTo(HaveOccurred())
			Expect(action.Name()).To(Equal(name))
			Expect(action.Flag("app_code")).NotTo(BeNil())
			Expect(action.Flag("module").DefValue).To(Equal("default"))
			Expect(action.Flag(syslib.ActionStageFlagName)).NotTo(BeNil())
			Expect(action.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())
			Expect(action.Flag("jq")).NotTo(BeNil())
		}
		possiblePlans, _, err := root.Find([]string{"paas", "list_service_possible_plans"})
		Expect(err).NotTo(HaveOccurred())
		Expect(possiblePlans.Flag("service_id")).NotTo(BeNil())
		updateBuildConfig, _, err := root.Find([]string{"paas", "update_module_build_config"})
		Expect(err).NotTo(HaveOccurred())
		Expect(updateBuildConfig.Flag(syslib.ActionBodyFlagName).Usage).To(ContainSubstring("[Required]"))
		Expect(updateBuildConfig.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		bindService, _, err := root.Find([]string{
			"paas",
			"bind_service",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(bindService.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(bindService.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		serviceInstance, _, err := root.Find([]string{
			"paas",
			"get_service_instance_by_module",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(serviceInstance.Flag("app_code")).NotTo(BeNil())
		Expect(serviceInstance.Flag("module")).NotTo(BeNil())
		Expect(serviceInstance.Flag("module").DefValue).To(Equal("default"))
		Expect(serviceInstance.Flag("service_id")).NotTo(BeNil())

		unbindService, _, err := root.Find([]string{
			"paas",
			"unbind_service",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(unbindService.Flag("app_code")).NotTo(BeNil())
		Expect(unbindService.Flag("module")).NotTo(BeNil())
		Expect(unbindService.Flag("module").DefValue).To(Equal("default"))
		Expect(unbindService.Flag("service_id")).NotTo(BeNil())
	})

	It("registers AIDev YAML actions with generated flags and body schema help", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)
		Expect(err).NotTo(HaveOccurred())

		upload, _, err := root.Find([]string{"aidev", "upload_file"})
		Expect(err).NotTo(HaveOccurred())
		Expect(upload.Flag("file")).NotTo(BeNil())
		Expect(upload.Flag("space_id")).NotTo(BeNil())
		Expect(upload.Flag("module")).NotTo(BeNil())
		Expect(upload.Flag(syslib.ActionBodyFlagName)).To(BeNil())

		listSkills, _, err := root.Find([]string{"aidev", "list_skills"})
		Expect(err).NotTo(HaveOccurred())
		Expect(listSkills.Flag("space_id")).NotTo(BeNil())
		Expect(listSkills.Flag("page")).NotTo(BeNil())
		Expect(listSkills.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(listSkills.Flag(syslib.ActionStageFlagName)).NotTo(BeNil())
		Expect(listSkills.Flag(syslib.ActionHeaderFlagName)).NotTo(BeNil())

		retrieveSkill, _, err := root.Find([]string{"aidev", "get_skill"})
		Expect(err).NotTo(HaveOccurred())
		Expect(retrieveSkill.Flag("skill_id")).NotTo(BeNil())
		Expect(retrieveSkill.Flag("space_id")).NotTo(BeNil())

		upsertSkill, _, err := root.Find([]string{"aidev", "upsert_skill"})
		Expect(err).NotTo(HaveOccurred())
		Expect(upsertSkill.Flag(syslib.ActionBodyFlagName)).NotTo(BeNil())
		Expect(upsertSkill.Flag(syslib.ActionBodyFlagName).Usage).To(ContainSubstring("[Required]"))
		Expect(upsertSkill.Flag(syslib.ActionBodySchemaFlagName)).NotTo(BeNil())

		expectedHelpExamples := map[string][]string{
			"create_mcp": {
				`"credential_type":"custom"`,
			},
			"create_credential": {
				`"credential_type":"custom"`,
				`"credential_detail":{"key":"demo-key","value":"demo-value"}`,
			},
			"bind_credential": {
				`"resource_type":"mcp"`,
			},
			"unbind_credential": {
				`"resource_type":"mcp"`,
			},
			"update_credential": {
				`"credential_type":"custom"`,
				`"credential_detail":{"key":"demo-key","value":"demo-value"}`,
			},
		}
		for actionName, expectedFragments := range expectedHelpExamples {
			action, _, findErr := root.Find([]string{"aidev", actionName})
			Expect(findErr).NotTo(HaveOccurred())
			help := action.Example
			for _, fragment := range expectedFragments {
				Expect(help).To(ContainSubstring(fragment), "action: %s", actionName)
			}
		}

		aidevCmd, _, err := root.Find([]string{"aidev"})
		Expect(err).NotTo(HaveOccurred())
		commandNames := make([]string, 0, len(aidevCmd.Commands()))
		for _, action := range aidevCmd.Commands() {
			commandNames = append(commandNames, action.Name())
		}
		Expect(commandNames).To(ConsistOf([]string{
			"append_agent_admins",
			"apply_cross_space_resources",
			"archive_agent",
			"archive_skill",
			"batch_create_knowledges",
			"batch_delete_credentials",
			"batch_delete_knowledges",
			"batch_update_knowledges",
			"bind_credential",
			"check_upload_status",
			"create_agent",
			"create_credential",
			"create_knowledge",
			"create_knowledgebase",
			"create_mcp",
			"delete_credential",
			"delete_knowledge",
			"delete_knowledgebase",
			"get_agent",
			"get_collection",
			"get_knowledge_index_info",
			"get_knowledge_stats",
			"get_knowledge_status",
			"get_knowledge_structure_header",
			"get_mcp",
			"get_mcp_by_code",
			"get_mcp_register_json",
			"get_prompt",
			"get_resource_mcp",
			"get_skill",
			"get_skill_download_url",
			"get_upload_url",
			"import_knowledge_archive",
			"list_agents",
			"list_collections",
			"list_credential_references",
			"list_credential_types",
			"list_credentials",
			"list_knowledge_update_frequencies",
			"list_knowledgebases",
			"list_knowledges",
			"list_mcps",
			"list_prompts",
			"list_resource_references",
			"list_skill_versions",
			"list_skills",
			"list_spaces",
			"list_tags",
			"preview_knowledge",
			"preview_knowledge_link",
			"publish_agent",
			"query_knowledgebase",
			"reclean_knowledge",
			"trigger_knowledge_update",
			"unbind_credential",
			"update_agent",
			"update_credential",
			"update_knowledge",
			"update_knowledgebase",
			"upload_file",
			"upsert_collection",
			"upsert_prompt",
			"upsert_skill",
			"verify_knowledge_link",
		}))

		tags, _, err := root.Find([]string{"aidev", "list_tags"})
		Expect(err).NotTo(HaveOccurred())
		Expect(tags.Flag("scope_name")).NotTo(BeNil())
		Expect(tags.Flag("space_id")).To(BeNil())
		Expect(tags.Short).To(Equal("获取当前租户指定范围的全量标签树，供智能体配置时选择标签；无需指定空间或智能体。"))
		Expect(upload.Short).To(ContainSubstring("返回上传成功不等于资源已同步"))
	})

	DescribeTable("requires an AIDev DELETE body before resolving credentials", func(name, flag string) {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		root := &cobra.Command{Use: "bk-cli", SilenceUsage: true, SilenceErrors: true}
		Expect(registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)).To(Succeed())
		root.SetArgs([]string{"aidev", name, "--" + flag, "1"})
		err := root.Execute()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("required parameter --body is missing"))
	},
		Entry("archive_skill", "archive_skill", "skill_id"),
		Entry("archive_agent", "archive_agent", "agent_id"),
		Entry("delete_knowledgebase", "delete_knowledgebase", "id"),
		Entry("delete_knowledge", "delete_knowledge", "id"),
		Entry("delete_credential", "delete_credential", "credential_id"),
	)

	DescribeTable("sends space_id in the AIDev DELETE JSON body", func(name, flag, path string) {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		var received bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			received = true
			Expect(r.Method).To(Equal(http.MethodDelete))
			Expect(r.URL.Path).To(Equal("/bk-aidev/prod/openapi/aidev/private/v1/" + path + "/1/"))
			Expect(r.URL.RawQuery).To(BeEmpty())
			Expect(r.Header.Get("Content-Type")).To(Equal("application/json"))
			var body map[string]any
			Expect(json.NewDecoder(r.Body).Decode(&body)).To(Succeed())
			Expect(body).To(Equal(map[string]any{"space_id": "demo-space"}))
			_, _ = w.Write([]byte(`{"deleted":true}`))
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		root := &cobra.Command{Use: "bk-cli"}
		Expect(registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)).To(Succeed())
		root.SetArgs([]string{"aidev", name, "--" + flag, "1", "--body", `{"space_id":"demo-space"}`})
		_, err := systemtest.CaptureCommandStdout(root.Execute)
		Expect(err).NotTo(HaveOccurred())
		Expect(received).To(BeTrue())
		action, _, err := root.Find([]string{"aidev", name})
		Expect(err).NotTo(HaveOccurred())
		Expect(action.Flag("body").Usage).To(ContainSubstring("[Required]"))
		var out bytes.Buffer
		action.SetOut(&out)
		root.SetArgs([]string{"aidev", name, "-h", "--body-schema"})
		Expect(root.Execute()).To(Succeed())
		var schema struct {
			Required []string `json:"required"`
		}
		Expect(
			json.Unmarshal([]byte(strings.TrimPrefix(out.String(), "Request body schema:\n")), &schema),
		).To(
			Succeed(),
		)
		Expect(schema.Required).To(ContainElement("space_id"))
	},
		Entry("archive_skill", "archive_skill", "skill_id", "skills"),
		Entry("archive_agent", "archive_agent", "agent_id", "agents"),
		Entry("delete_knowledgebase", "delete_knowledgebase", "id", "knowledgebase"),
		Entry("delete_knowledge", "delete_knowledge", "id", "knowledges"),
		Entry("delete_credential", "delete_credential", "credential_id", "credentials"),
	)

	It("shows the updated AIDev knowledge request schema", func() {
		root := &cobra.Command{Use: "bk-cli"}
		Expect(registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)).To(Succeed())

		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"aidev", "create_knowledge", "-h", "--body-schema"})
		Expect(root.Execute()).To(Succeed())

		var schema struct {
			Required   []string                   `json:"required"`
			Properties map[string]json.RawMessage `json:"properties"`
		}
		Expect(
			json.Unmarshal([]byte(strings.TrimPrefix(out.String(), "Request body schema:\n")), &schema),
		).To(
			Succeed(),
		)
		Expect(schema.Required).To(ConsistOf("space_id", "knowledge_base_id", "knowledge_name", "file_name"))
		Expect(schema.Properties).To(HaveKey("parent_anchor_path"))
		var tags struct {
			Items struct {
				Type  string `json:"type"`
				Items struct {
					Type string `json:"type"`
				} `json:"items"`
			} `json:"items"`
		}
		Expect(json.Unmarshal(schema.Properties["tag_names"], &tags)).To(Succeed())
		Expect(tags.Items.Type).To(Equal("array"))
		Expect(tags.Items.Items.Type).To(Equal("string"))
		Expect(string(schema.Properties["file_path"])).To(ContainSubstring(`"default": ""`))
	})

	It("does not register empty systems", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "empty",
				Description: "No actions yet",
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Commands()).To(BeEmpty())
	})

	It("returns an error for duplicate system names", func() {
		root := &cobra.Command{Use: "bk-cli"}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name: "demo",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{Use: "first"})
					return nil
				},
			},
			{
				Name: "demo",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{Use: "second"})
					return nil
				},
			},
		}, testBuildDeps(nil), fstest.MapFS{})
		Expect(err).To(MatchError(ContainSubstring(`system "demo" is already registered`)))
	})

	It("skips conflicting YAML actions and emits a warning", func() {
		root := &cobra.Command{Use: "bk-cli"}
		warnBuf := &bytes.Buffer{}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: valid_action
    method: GET
    path: "/api/v1/resources/{id}/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: id
        in: path
        type: string
        required: true
  - name: broken_action
    method: GET
    path: "/api/v1/resources/{id}/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: id
        in: path
        type: string
        required: true
      - name: id
        in: query
        type: string
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(warnBuf), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		systemCmd, _, err := root.Find([]string{"demo"})
		Expect(err).NotTo(HaveOccurred())
		Expect(systemCmd.Commands()).To(HaveLen(1))
		Expect(systemCmd.Commands()[0].Name()).To(Equal("valid_action"))
		Expect(warnBuf.String()).To(ContainSubstring("skip registering action demo.broken_action"))
		Expect(warnBuf.String()).To(ContainSubstring("param name conflict \"id\" between path and query"))
	})

	It("skips YAML actions with invalid int defaults and emits a warning", func() {
		root := &cobra.Command{Use: "bk-cli"}
		warnBuf := &bytes.Buffer{}
		yamlFS := fstest.MapFS{
			"demo/actions.yaml": {
				Data: []byte(`
name: demo
gateway_name: bk-demo
description: "Demo service"
actions:
  - name: valid_action
    method: GET
    path: "/api/v1/resources/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
  - name: broken_action
    method: GET
    path: "/api/v1/resources/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - name: limit
        in: query
        type: int
        default: "abc"
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "demo",
				Description: "Demo service",
				YAMLFile:    "demo/actions.yaml",
			},
		}, testBuildDeps(warnBuf), yamlFS)
		Expect(err).NotTo(HaveOccurred())

		systemCmd, _, err := root.Find([]string{"demo"})
		Expect(err).NotTo(HaveOccurred())
		Expect(systemCmd.Commands()).To(HaveLen(1))
		Expect(systemCmd.Commands()[0].Name()).To(Equal("valid_action"))
		Expect(warnBuf.String()).To(ContainSubstring("skip registering action demo.broken_action"))
		Expect(warnBuf.String()).To(ContainSubstring(`param "limit"`))
		Expect(warnBuf.String()).To(ContainSubstring(`invalid int default value "abc"`))
	})

	It("returns an error when YAML and Go actions share the same name", func() {
		root := &cobra.Command{Use: "bk-cli"}
		yamlFS := fstest.MapFS{
			"apigateway/actions.yaml": {
				Data: []byte(`
name: apigateway
gateway_name: bk-apigateway
description: "API Gateway"
actions:
  - name: list_gateways
    method: GET
    path: "/api/v2/open/gateways/"
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
`),
			},
		}

		err := registerSystemSpecs(root, []systemcmd.SystemSpec{
			{
				Name:        "apigateway",
				Description: "API Gateway",
				YAMLFile:    "apigateway/actions.yaml",
				RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
					parent.AddCommand(&cobra.Command{
						Use:   "list_gateways",
						Short: "Duplicate action",
					})
					return nil
				},
			},
		}, testBuildDeps(nil), yamlFS)
		Expect(
			err,
		).To(
			MatchError(
				ContainSubstring(`system "apigateway" has duplicate child command "list_gateways"`),
			),
		)
	})

	It("rejects broken system examples before execution", func() {
		root := &cobra.Command{Use: "bk-cli"}
		Expect(registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)).To(Succeed())
		create, _, err := root.Find([]string{"paas", "create_module"})
		Expect(err).NotTo(HaveOccurred())
		create.Example = `bk-cli paas create_module --app_code demo --context demo --dry-run \
  --body '{
    "name": "demo --not-a-flag"
  }'
bk-cli paas create_module --app_code demo`
		task, _, err := root.Find([]string{"devops", "codecc", "get_task_detail"})
		Expect(err).NotTo(HaveOccurred())
		task.Example = "bk-cli devops codecc get_task_detail --taskId 123 --renamed 2\n" +
			"bk-cli devops codecc get_task_detail --taskId invalid"
		Expect(systemExampleProblems(root)).To(ConsistOf(
			ContainSubstring("missing required flag --body"),
			ContainSubstring("unknown flag: --renamed"),
			ContainSubstring("invalid argument"),
		))
	})

	It("provides concrete help examples for every public system action", func() {
		root := &cobra.Command{Use: "bk-cli"}
		Expect(registerSystemSpecs(root, systemCatalog(), testBuildDeps(nil), actionsFS)).To(Succeed())

		problems := systemExampleProblems(root)
		Expect(problems).To(BeEmpty(), "%s", strings.Join(problems, "\n"))
	})

	It("validates the embedded system catalog without warnings", func() {
		root := &cobra.Command{Use: "bk-cli"}
		warnBuf := &bytes.Buffer{}

		err := registerSystemSpecs(root, systemCatalog(), testBuildDeps(warnBuf), actionsFS)
		Expect(err).NotTo(HaveOccurred())
		Expect(warnBuf.String()).To(BeEmpty())

		actionCmd, _, err := root.Find([]string{"apigateway", "list_gateways"})
		Expect(err).NotTo(HaveOccurred())
		Expect(actionCmd.Name()).To(Equal("list_gateways"))

		aidevCmd, _, err := root.Find([]string{"aidev", "list_spaces"})
		Expect(err).NotTo(HaveOccurred())
		Expect(aidevCmd.Name()).To(Equal("list_spaces"))

		cmdbCmd, _, err := root.Find([]string{"cmdb", "search_business"})
		Expect(err).NotTo(HaveOccurred())
		Expect(cmdbCmd.Name()).To(Equal("search_business"))

		cmdbYAMLCmd, _, err := root.Find([]string{"cmdb", "get_biz_internal_module"})
		Expect(err).NotTo(HaveOccurred())
		Expect(cmdbYAMLCmd.Name()).To(Equal("get_biz_internal_module"))

		cmdbGoCmd, _, err := root.Find([]string{"cmdb", "search_set"})
		Expect(err).NotTo(HaveOccurred())
		Expect(cmdbGoCmd.Name()).To(Equal("search_set"))
	})
})

func systemExampleProblems(root *cobra.Command) []string {
	placeholder := regexp.MustCompile(`<[^<>\s]+>|\[\.\.\.\]|\{\.\.\.\}`)
	// Recognize the literal words, quoted values and continuations used in help.
	// Never evaluate shell expressions, read @files or execute a command.
	word := regexp.MustCompile(`(?:'[^']*'|"[^"]*"|[^'"\s]+)+|\n`)
	quoted := regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	var problems []string
	var check func(*cobra.Command)
	check = func(cmd *cobra.Command) {
		if cmd.HasSubCommands() {
			for _, child := range cmd.Commands() {
				if child.IsAvailableCommand() {
					check(child)
				}
			}
			return
		}

		path := cmd.CommandPath()
		prefix := strings.Fields(path)
		found := false
		var args []string
		lines := strings.ReplaceAll(cmd.Example, "\\\n", " ")
		for _, token := range word.FindAllString(lines+"\n", -1) {
			if token != "\n" {
				args = append(args, quoted.ReplaceAllString(token, "$1$2"))
				continue
			}
			if len(args) >= len(prefix) && slices.Equal(args[:len(prefix)], prefix) {
				found = true
				if problem := exampleFlagProblem(cmd, args[len(prefix):]); problem != "" {
					problems = append(problems, path+": "+problem)
				}
			}
			args = nil
		}
		if !found {
			problems = append(problems, path+": missing example with the full command path")
		}
		if token := placeholder.FindString(cmd.Example); token != "" {
			problems = append(problems, path+": replace "+token+" with an example value")
		}
	}
	check(root)
	return problems
}

func exampleFlagProblem(cmd *cobra.Command, args []string) string {
	// This test registers only the systems. Include the persistent flags from cmd/root.go.
	flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	flags.String("context", "", "")
	flags.Bool("dry-run", false, "")
	flags.BoolP("verbose", "v", false, "")
	flags.Bool("insecure", false, "")
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		local := *f // Keep Changed local to each example, including repeated invocations.
		flags.AddFlag(&local)
	})
	if err := flags.Parse(args); err != nil {
		return err.Error()
	}

	var problem string
	flags.VisitAll(func(f *pflag.Flag) {
		required := len(f.Annotations[cobra.BashCompOneRequiredFlag]) > 0 ||
			(f.Name == "body" && strings.HasPrefix(f.Usage, "[Required]"))
		if required && !f.Changed {
			problem = "missing required flag --" + f.Name
		}
	})
	if flags.Changed("body") {
		body, _ := flags.GetString("body")
		if body != "-" && !strings.HasPrefix(body, "@") && !json.Valid([]byte(body)) {
			return "invalid JSON in --body"
		}
	}
	return problem
}
