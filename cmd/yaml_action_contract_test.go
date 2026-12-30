//go:build yamlcontract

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

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/api"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

const contractMarker = "X-Bk-Cli-Contract-Case"

type contractRequest struct {
	method  string
	url     url.URL
	headers http.Header
	host    string
	remote  string
	body    []byte
	err     error
}

type contractRecorder struct {
	mu       sync.Mutex
	requests []contractRequest
}

func (r *contractRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if cursorPortProbe(req) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(req.Body)
	r.mu.Lock()
	r.requests = append(r.requests, contractRequest{
		method: req.Method, url: *req.URL, headers: req.Header.Clone(), host: req.Host,
		remote: req.RemoteAddr, body: body, err: err,
	})
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"result":true,"data":{}}`)
}

func (r *contractRecorder) take() []contractRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	requests := r.requests
	r.requests = nil
	return requests
}

func (r *contractRecorder) assertQuiet(t *testing.T, phase string) {
	t.Helper()
	for _, request := range r.take() {
		t.Errorf("%s sent unexpected %s %s (source %s, user-agent %q, action marker present %t)",
			phase, request.method, request.url.EscapedPath(), request.remote,
			request.headers.Get("User-Agent"), request.headers.Get(contractMarker) != "")
	}
}

// TestYAMLActionContracts derives request tests from the qualifying coverage
// steps. The loopback server checks preview and transport consistency. The
// Compose suite still supplies upstream response fixtures and result checks.
func TestYAMLActionContracts(t *testing.T) {
	t.Run("cursor-port-probe", checkCursorPortProbe)
	groups := yamlActionGroups(t)
	steps := successfulSteps(t, groups)
	for _, prefix := range slices.Sorted(maps.Keys(groups)) {
		t.Run(prefix, func(t *testing.T) {
			recorder := &contractRecorder{}
			server := httptest.NewServer(recorder)
			t.Cleanup(server.Close)
			blocked := restrictContractTraffic(t, server.Listener.Addr().String())
			for _, action := range groups[prefix] {
				t.Run(action.Name, func(t *testing.T) {
					command := prefix + " " + action.Name
					step, ok := steps[command]
					if !ok {
						t.Fatalf(
							"%s has no qualifying success step for YAML behavior",
							command,
						)
					}
					checkYAMLActionContract(t, action, command, step, server.URL, recorder)
				})
			}
			recorder.assertQuiet(t, "outside action execution")
			if destinations := blocked(); len(destinations) > 0 {
				t.Errorf("attempted to connect outside the loopback Mock: %q", destinations)
			}
		})
	}
}

func checkYAMLActionContract(
	t *testing.T,
	action syslib.Action,
	command string,
	step coverageStep,
	baseURL string,
	recorder *contractRecorder,
) {
	t.Helper()
	args := contractArgs(t, step.step.Command)
	marker := step.scenario + "/" + command
	args = append(args, "--header", contractMarker+":"+marker)
	t.Setenv("BK_CLI_CONFIG_DIR", t.TempDir())
	if err := systemtest.SetupTestContext(baseURL); err != nil {
		t.Fatal(err)
	}
	recorder.assertQuiet(t, "before action")
	preview := executeContractCommand(t, append(slices.Clone(args), "--dry-run"))
	recorder.assertQuiet(t, "dry-run")
	if !preview.OK || !preview.DryRun || preview.Request == nil {
		t.Fatal("expected a successful dry-run envelope with a request")
	}
	if preview.Request.Method != action.Method {
		t.Errorf("preview method %q differs from configured %q", preview.Request.Method, action.Method)
	}
	actual := executeContractCommand(t, args)
	if !actual.OK || actual.DryRun || actual.Status != http.StatusOK {
		t.Errorf("execute returned ok=%t dry_run=%t status=%d", actual.OK, actual.DryRun, actual.Status)
	}
	recorded := recorder.take()
	if len(recorded) != 1 {
		t.Fatalf("execute sent %d requests, want 1", len(recorded))
	}
	if recorded[0].headers.Get(contractMarker) != marker {
		t.Error("received an unexpected request without the action marker")
	}
	host := strings.TrimPrefix(baseURL, "http://")
	assertPreviewRequest(t, preview.Request, recorded[0], host)
}

func contractArgs(t *testing.T, input []string) []string {
	t.Helper()
	fixtures, err := filepath.Abs("../tests/integration/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	fixtureFS, err := os.OpenRoot(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fixtureFS.Close() })
	args := slices.Clone(input)
	for i, arg := range args {
		// Only map the fixture name supplied by the integration harness.
		args[i] = strings.ReplaceAll(arg, "${FIXTURES_DIR}", fixtures)
		if strings.Contains(args[i], "${") {
			t.Fatalf("unsupported variable in integration argument %q", arg)
		}
		value := arg
		if strings.HasPrefix(arg, "--body=") {
			value = strings.TrimPrefix(arg, "--body=")
		} else if i == 0 || args[i-1] != "--body" {
			continue
		}
		if value == "-" {
			t.Fatal("stdin body requires an explicit fixture in a derived test")
		}
		if strings.HasPrefix(value, "@") {
			name, ok := strings.CutPrefix(value, "@${FIXTURES_DIR}/")
			if !ok || !filepath.IsLocal(name) {
				t.Fatal("derived --body file must be under ${FIXTURES_DIR}")
			}
			body, err := fs.ReadFile(fixtureFS.FS(), filepath.ToSlash(name))
			if err != nil {
				t.Fatal(err)
			}
			// Copy the file into isolated storage after checking containment.
			f := filepath.Join(t.TempDir(), "body.json")
			if err := os.WriteFile(f, body, 0o600); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(arg, "--body=") {
				args[i] = "--body=@" + f
			} else {
				args[i] = "@" + f
			}
		}
	}
	return args
}

func restrictContractTraffic(t *testing.T, host string) func() []string {
	t.Helper()
	previous := http.DefaultTransport
	dial := (&net.Dialer{Timeout: 2 * time.Second}).DialContext
	var mu sync.Mutex
	var blocked []string
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != host {
				mu.Lock()
				blocked = append(blocked, address)
				mu.Unlock()
				return nil, fmt.Errorf("unexpected destination %s", address)
			}
			return dial(ctx, network, address)
		},
	}
	http.DefaultTransport = transport
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		http.DefaultTransport = previous
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(blocked)
	}
}

func checkCursorPortProbe(t *testing.T) {
	for _, test := range []struct {
		name, method, path, agent, marker, remote string
		want                                      bool
	}{
		{"probe GET", "GET", "/", "cursor-port-probe", "", "127.0.0.1:9200", true},
		{"probe HEAD", "HEAD", "/", "cursor-port-probe", "", "127.0.0.1:9200", true},
		{"ordinary localhost traffic", "GET", "/", "bk-cli/dev", "", "127.0.0.1:9200", false},
		{"unexpected path", "GET", "/unexpected", "cursor-port-probe", "", "127.0.0.1:9200", false},
		{"unexpected query", "GET", "/?unexpected=true", "cursor-port-probe", "", "127.0.0.1:9200", false},
		{"unexpected method", "POST", "/", "cursor-port-probe", "", "127.0.0.1:9200", false},
		{"marked request", "GET", "/", "cursor-port-probe", "test", "127.0.0.1:9200", false},
		{"nonlocal request", "GET", "/", "cursor-port-probe", "", "192.0.2.1:9200", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, nil)
			req.RemoteAddr = test.remote
			req.Header.Set("User-Agent", test.agent)
			if test.marker != "" {
				req.Header.Set(contractMarker, test.marker)
			}
			if got := cursorPortProbe(req); got != test.want {
				t.Fatalf("detected probe = %t, want %t", got, test.want)
			}
		})
	}
}

func cursorPortProbe(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	probeMethod := r.Method == http.MethodGet || r.Method == http.MethodHead
	return err == nil && ip.IsLoopback() && probeMethod && r.RequestURI == "/" &&
		r.UserAgent() == "cursor-port-probe" && len(r.Header.Values(contractMarker)) == 0 && r.ContentLength == 0
}

func executeContractCommand(t *testing.T, args []string) output.Envelope {
	t.Helper()
	var stdout, stderr bytes.Buffer
	root := newRootCmd()
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	if err := executeRoot(root, args); err != nil {
		t.Fatalf("command failed: %v (%s)", err, stderr.String())
	}
	var result output.Envelope
	dec := json.NewDecoder(&stdout)
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil {
		t.Fatalf("parse CLI envelope: %v", err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		t.Fatal("expected exactly one CLI envelope")
	}
	return result
}

func assertPreviewRequest(t *testing.T, preview *output.DryRunRequest, actual contractRequest, host string) {
	t.Helper()
	expected, err := url.Parse(preview.URL)
	if err != nil {
		t.Fatal(err)
	}
	if expected.Scheme != "http" || expected.Host != host || expected.User != nil || actual.host != host {
		t.Fatalf("preview or actual request left the mock target (%s, %s)", expected.Host, actual.host)
	}
	if expected.EscapedPath() != actual.url.EscapedPath() || preview.Method != actual.method {
		t.Errorf(
			"preview method/path %s %s, observed %s %s",
			preview.Method,
			expected.EscapedPath(),
			actual.method,
			actual.url.EscapedPath(),
		)
	}
	query := expected.Query()
	if params, ok := preview.Params.(map[string]any); ok {
		for key, val := range params {
			switch val := val.(type) {
			case string:
				query.Set(key, val)
			default:
				encoded, err := json.Marshal(val)
				if err != nil {
					t.Fatal(err)
				}
				query.Set(key, string(encoded))
			}
		}
	}
	if query.Encode() != actual.url.RawQuery {
		t.Errorf("preview query %q, observed %q", query.Encode(), actual.url.RawQuery)
	}
	if actual.err != nil {
		t.Fatalf("read request body: %v", actual.err)
	}
	var body any
	if len(actual.body) > 0 {
		dec := json.NewDecoder(bytes.NewReader(actual.body))
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			t.Fatalf("observe request JSON: %v", err)
		}
		if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
			t.Fatal("expected exactly one request JSON value")
		}
	}
	if !reflect.DeepEqual(preview.Body, body) {
		t.Errorf("preview body %#v, observed %#v", preview.Body, body)
	}
	for key, value := range preview.Headers {
		got := actual.headers.Get(key)
		if api.IsAuthHeader(key) {
			if value != "{...redacted...}" || got == "" {
				t.Errorf("authentication header %s must be present and redacted in preview", key)
			}
		} else if got != value {
			t.Errorf("preview header %s differs from observed request", key)
		}
	}
	for _, header := range []string{"X-Bkapi-Authorization", "Authorization", "X-Bk-Tenant-Id"} {
		if actual.headers.Get(header) != "" {
			for key := range preview.Headers {
				if strings.EqualFold(header, key) {
					header = ""
					break
				}
			}
			if header != "" {
				t.Errorf("unexpected request header %s", header)
			}
		}
	}
}
