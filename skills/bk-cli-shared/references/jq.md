# 内置 `--jq` 结果投影

`api`、MCP 子命令、`skills search/download/install` 和系统 action 支持 `--jq '<expression>'`，不需要外部 jq。表达式的根输入是完整的最终 envelope，可读取 `.ok`、`.status`、`.headers`、`.data`；网关请求的 `--dry-run` 则可读取已脱敏的 `.request`。支持分页聚合的命令在全部分页聚合完成后投影一次。

```bash
# 提取响应 data
bk-cli apigateway list_gateways --jq '.data'

# 保留状态和响应数据
bk-cli apigateway list_gateways --jq '{ok, status, data}'

# 查看预览中的请求 URL，不发送请求
bk-cli api bk-apigateway GET /api/v2/open/gateways/ --dry-run --jq '.request.url'
```

- 每个投影结果占一行 JSON（JSON Lines）；字符串保留引号，多个结果输出多行，`empty` 不输出内容。内置选项不提供外部 jq 的 `-r` / `-e`；需要无引号字符串时仍可使用外部 jq。
- 空白、语法错误或未知函数在读取 body、认证及发请求前拒绝，退出码为 1。`context`、`auth`、`doctor`、`version`、`update`、`skills list/read` 等命令不支持 `--jq`。
- `ok:false` 的 envelope 绕过投影，完整输出原结果，并保留原退出行为。投影不会新增业务成功或异步任务完成判断；`null`、`false`、`empty` 也不代表业务成功或失败。
- 投影执行失败返回 `jq_execution_error`，超出时间、结果数或输出大小预算返回 `jq_limit_exceeded`，退出码为 2。输出通道可写时，stdout 保留完整原 envelope，stderr 输出结构化错误，不输出部分投影。**真实请求此时已经执行，禁止因投影失败自动重发；先检查原结果中的任务、资源或申请单 ID，再判断下一步。** dry-run 不会提交请求。
- 投影预算为 2 秒、10,000 个结果、16 MiB 编码输出。整数及整数运算保持精度；小数、指数和浮点运算遵循 gojq 语义，不保证任意精度或保留原数字字面量。需要原始数字字面量时省略 `--jq`。
