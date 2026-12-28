# AIDev 上传和导入

## 上传和导入

### `upload_file`

```bash
bk-cli aidev upload_file --file ./artifact.zip --space_id demo-space
bk-cli aidev upload_file --file ./knowledge.zip --space_id demo-space --module knowledge
```

- 直接上传本地文件，返回路径、元数据和过期时间。
- 必填：`file`、`space_id`；`module` 默认 `skill`，常见值为 `skill` 或 `knowledge`。
- 不使用 `--body`。文件必须存在且为可读的常规文件；上传时流式读取，`--dry-run` 会校验路径并显示文件大小 `size`（字节）。

### `get_upload_url`

```bash
bk-cli aidev get_upload_url --body '{"space_id":"demo-space","file_name":"demo.zip","module":"skill"}'
```

- 为 Skill 或知识 ZIP 申请限时、一次性的直传地址。适用于大文件直传；取得地址后仍需上传文件并校验状态。
- `module` 默认 `knowledge`，Skill 直传必须显式指定 `"module":"skill"`；知识 ZIP 使用 `"module":"knowledge"`。
- 返回的 `upload_url` 只用于一次性上传；上传成功后，用返回的 `url` 调用 Skill upsert、知识 ZIP 导入或 `check_upload_status`。

### `check_upload_status`

```bash
bk-cli aidev check_upload_status --body '{"space_id":"demo-space","url":"bkrepo://demo.zip"}'
```

- 查询并校验直传文件是否存在、大小范围和 SHA256 格式，返回实际文件大小与摘要。调用方仍需与本地文件比对；适用于上传后或超时后确认结果，不会重新上传。
- 上传失败或超时后可查询；文件不完整时上游返回错误，不会自动重新上传。
