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

import "fmt"

type catalogAction struct {
	gatewayName string
	definition  *Action
	inputSpec   *ActionInputSpec
}

// ActionCatalog holds the YAML actions available for in-process calls.
type ActionCatalog struct {
	actions map[string]catalogAction
}

// NewActionCatalog creates an empty catalog to populate during system registration.
func NewActionCatalog() *ActionCatalog {
	return &ActionCatalog{actions: make(map[string]catalogAction)}
}

// Add records a validated YAML action and its compiled input spec under its full
// dotted command path. The action and input spec are treated as read-only.
func (c *ActionCatalog) Add(name, gatewayName string, definition *Action, inputSpec *ActionInputSpec) error {
	if definition == nil || inputSpec == nil {
		return fmt.Errorf("action %q requires a validated definition and input spec", name)
	}
	if c.Has(name) {
		return fmt.Errorf("YAML action %q is already registered", name)
	}
	c.actions[name] = catalogAction{gatewayName, definition, inputSpec}
	return nil
}

// Has reports whether a YAML action was registered under the given full path.
func (c *ActionCatalog) Has(name string) bool {
	_, ok := c.actions[name]
	return ok
}

// Call executes a registered YAML action and returns its unprojected result.
func (c *ActionCatalog) Call(runtime *Runtime, name string, input ActionInput) (*RequestResult, error) {
	action, ok := c.actions[name]
	if !ok {
		return nil, fmt.Errorf("unknown YAML action %q", name)
	}

	return executeAction(runtime, action.gatewayName, action.definition, action.inputSpec, input)
}
