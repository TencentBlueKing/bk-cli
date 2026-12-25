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

package mcpclient_test

import (
	"encoding/json"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

func decodeSchema(raw string) map[string]any {
	schema, err := mcpclient.DecodeObject([]byte(raw))
	Expect(err).NotTo(HaveOccurred())
	return schema
}

var schema = `{"type":"object","required":["keyword"],"properties":{
	"keyword":{"type":"string","description":"Search text"},
	"limit":{"type":"integer"},
	"ratio":{"type":"number"},
	"enabled":{"type":"boolean"},
	"ids":{"type":"array"},
	"filter":{"type":"object"},
	"mode":{"type":"string","enum":["fast","full"]},
	"level":{"type":"integer","enum":[1,2]},
	"body":{"type":"string"},
	"bad name":{"type":"string"},
	"maybe":{"type":["string","null"]},
	"either":{"anyOf":[{"type":"string"},{"type":"integer"}]}}}`

var _ = Describe("Arguments", func() {
	Describe("Parameters", func() {
		It("maps single basic types to options and explains the rest", func() {
			parameters := map[string]mcpclient.Parameter{}
			for _, parameter := range mcpclient.Parameters(decodeSchema(schema)) {
				parameters[parameter.Name] = parameter
			}
			for _, name := range []string{"keyword", "limit", "ratio", "enabled", "ids", "filter", "mode", "level"} {
				Expect(parameters[name].BodyOnly).To(BeEmpty(), name)
			}
			Expect(parameters["keyword"].Required).To(BeTrue())
			Expect(parameters["keyword"].Description).To(Equal("Search text"))
			Expect(parameters["body"].BodyOnly).To(ContainSubstring("reserved"))
			Expect(parameters["bad name"].BodyOnly).To(ContainSubstring("cannot be used as an option"))
			Expect(parameters["maybe"].BodyOnly).To(ContainSubstring("not a single basic type"))
			Expect(parameters["either"].BodyOnly).To(ContainSubstring("not a single basic type"))
		})

		It("lists required parameters first", func() {
			Expect(mcpclient.Parameters(decodeSchema(schema))[0].Name).To(Equal("keyword"))
		})

		It("tolerates schemas without properties", func() {
			Expect(mcpclient.Parameters(decodeSchema(`{"type":"object"}`))).To(BeEmpty())
		})
	})

	Describe("BuildArguments", func() {
		build := func(named []mcpclient.NamedArgument, body map[string]any) (string, error) {
			arguments, err := mcpclient.BuildArguments(decodeSchema(schema), named, body)
			if err != nil {
				return "", err
			}
			encoded, err := json.Marshal(arguments)
			Expect(err).NotTo(HaveOccurred())
			return string(encoded), nil
		}
		arg := func(name, value string) mcpclient.NamedArgument {
			return mcpclient.NamedArgument{Name: name, Value: value}
		}

		It("converts each type and sends only explicit values", func() {
			encoded, err := build([]mcpclient.NamedArgument{
				arg("keyword", "00123"),
				arg("limit", "123456789012345678901234567890"),
				arg("ratio", "1.10000000000000000000001e-3"),
				arg("enabled", "false"),
				arg("ids", "[1, 9007199254740993]"),
				arg("filter", `{"status":"$(whoami)\n\"q\""}`),
			}, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(Equal(`{"enabled":false,"filter":{"status":"$(whoami)\n\"q\""},` +
				`"ids":[1,9007199254740993],"keyword":"00123","limit":123456789012345678901234567890,` +
				`"ratio":1.10000000000000000000001e-3}`))
		})

		It("preserves Unicode strings in named arguments", func() {
			encoded, err := build([]mcpclient.NamedArgument{arg("keyword", "蓝鲸 🐋")}, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(Equal(`{"keyword":"蓝鲸 🐋"}`))
		})

		It("keeps empty strings and zero values distinct from missing ones", func() {
			encoded, err := build([]mcpclient.NamedArgument{arg("keyword", ""), arg("limit", "0")}, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(Equal(`{"keyword":"","limit":0}`))
		})

		It("matches identical nested numbers without expanding their exponents", func() {
			spec := decodeSchema(`{"properties":{"ids":{"type":"array","enum":[[1e-10001]]}}}`)
			_, err := mcpclient.BuildArguments(spec, nil, decodeSchema(`{"ids":[1e-10001]}`))
			Expect(err).NotTo(HaveOccurred())
		})

		It("compares array and object enum values recursively", func() {
			spec := decodeSchema(`{"properties":{
				"mode":{"type":"array","enum":[["preview","read"]]},
				"filter":{"type":"object","enum":[{"id":9007199254740993,"values":[1,null]}]}
			}}`)
			_, err := mcpclient.BuildArguments(spec, []mcpclient.NamedArgument{
				arg("mode", `["read","preview"]`),
			}, nil)
			expectError(err, mcpclient.CodeInvalidArguments)
			_, err = mcpclient.BuildArguments(spec, nil,
				decodeSchema(`{"filter":{"values":[1,null],"id":9007199254740992}}`))
			expectError(err, mcpclient.CodeInvalidArguments)
			_, err = mcpclient.BuildArguments(
				spec,
				nil,
				decodeSchema(
					`{"mode":["preview","read"],"filter":{"values":[1.0,null],"id":9007199254740993}}`,
				),
			)
			Expect(err).NotTo(HaveOccurred())
		})

		It("accepts enum values by JSON value", func() {
			encoded, err := build(
				[]mcpclient.NamedArgument{
					arg("keyword", "x"),
					arg("mode", "full"),
					arg("level", "2.0"),
				},
				nil,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(ContainSubstring(`"level":2.0`))
		})

		DescribeTable(
			"rejects invalid named arguments before any call",
			func(named []mcpclient.NamedArgument, fragment string) {
				_, err := build(named, nil)
				failure := expectError(err, mcpclient.CodeInvalidArguments)
				Expect(failure.Message).To(ContainSubstring(fragment))
			},
			Entry(
				"missing required",
				[]mcpclient.NamedArgument{arg("limit", "1")},
				"missing required arguments: keyword",
			),
			Entry(
				"invalid UTF-8 string",
				[]mcpclient.NamedArgument{arg("keyword", "search\xff")},
				"--keyword: expected valid UTF-8",
			),
			Entry(
				"unknown option",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("nope", "1")},
				"unknown option --nope",
			),
			Entry(
				"body-only property",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("either", "1")},
				"use --body",
			),
			Entry(
				"fractional integer",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("limit", "1.5")},
				"expected a JSON integer",
			),
			Entry(
				"integer string",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("limit", `"1"`)},
				"expected a JSON integer",
			),
			Entry(
				"not a number",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("ratio", "NaN")},
				"expected a JSON number",
			),
			Entry(
				"huge integer exponent",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("limit", "1e99999999")},
				"expected a JSON integer",
			),
			Entry(
				"huge number exponent",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("ratio", "1e10001")},
				"expected a JSON number",
			),
			Entry(
				"oversized number literal",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("limit", strings.Repeat("9", 4097))},
				"expected a JSON integer",
			),
			Entry(
				"implicit boolean",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("enabled", "yes")},
				"expected true or false",
			),
			Entry(
				"comma list",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("ids", "1,2")},
				"expected a JSON array",
			),
			Entry(
				"duplicate JSON key",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("filter", `{"a":1,"a":2}`)},
				"expected a JSON object",
			),
			Entry(
				"enum",
				[]mcpclient.NamedArgument{arg("keyword", "x"), arg("mode", "slow")},
				`one of ["fast","full"]`,
			),
		)

		It("uses --body as the complete object without merging named values", func() {
			body := decodeSchema(`{"keyword":"from-body","either":7,"maybe":null}`)
			encoded, err := build(
				[]mcpclient.NamedArgument{arg("keyword", "from-flag"), arg("limit", "1")},
				body,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(Equal(`{"either":7,"keyword":"from-body","maybe":null}`))
		})

		It("still rejects unknown options when --body is given", func() {
			_, err := build([]mcpclient.NamedArgument{arg("nope", "1")}, decodeSchema(`{"keyword":"x"}`))
			expectError(err, mcpclient.CodeInvalidArguments)
		})

		DescribeTable("validates the final --body object",
			func(body, fragment string) {
				_, err := build(nil, decodeSchema(body))
				failure := expectError(err, mcpclient.CodeInvalidArguments)
				Expect(failure.Message).To(ContainSubstring(fragment))
			},
			Entry("missing required", `{"limit":1}`, "missing required arguments: keyword"),
			Entry("wrong type", `{"keyword":1}`, `"keyword" must be a JSON string`),
			Entry("enum", `{"keyword":"x","level":3}`, `"level" must be one of [1,2]`),
		)

		It("passes reserved-name properties through --body", func() {
			encoded, err := build(nil, decodeSchema(`{"keyword":"x","body":"value"}`))
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(ContainSubstring(`"body":"value"`))
		})
	})

	Describe("DecodeArguments", func() {
		It("preserves numbers exactly", func() {
			arguments, err := mcpclient.DecodeObject(
				[]byte(
					`{"a":12345678901234567890123,"b":0.1000000000000000000001,"c":-1E+400,"d":"00123"}`,
				),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(arguments["a"]).To(Equal(json.Number("12345678901234567890123")))
			Expect(arguments["c"]).To(Equal(json.Number("-1E+400")))
			Expect(arguments["d"]).To(Equal("00123"))
		})

		DescribeTable(
			"rejects anything but one strict object",
			func(input, fragment string) {
				_, err := mcpclient.DecodeObject([]byte(input))
				Expect(err).To(MatchError(ContainSubstring(fragment)))
				Expect(err.Error()).NotTo(ContainSubstring(secret))
			},
			Entry("empty", ``, "incomplete JSON"),
			Entry("array", `[1]`, "must be an object"),
			Entry("scalar", `"`+secret+`"`, "must be an object"),
			Entry("invalid", `{"a":`+secret+`}`, "invalid JSON"),
			Entry("trailing data", `{} {}`, "unexpected data"),
			Entry("duplicate key", `{"a":1,"a":2}`, `duplicate JSON key "a"`),
			Entry("invalid utf8", "{\"a\":\"\xff\"}", "valid UTF-8"),
			Entry(
				"too deep",
				strings.Repeat(`{"a":`, 129)+"1"+strings.Repeat("}", 129),
				"nesting exceeds 128",
			),
		)

		It("accepts the maximum nesting depth", func() {
			_, err := mcpclient.DecodeObject(
				[]byte(strings.Repeat(`{"a":`, 128) + "1" + strings.Repeat("}", 128)),
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
