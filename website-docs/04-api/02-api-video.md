# API 参考：视频上传与解析

识渊 SenseDeep 将 MP4 分片上传到文档知识库，合并后异步执行标准或深度解析。外部系统可以查询状态、读取解析结果并下载报告。

## 接入准备

- 请求发往你自己的识渊部署地址。本文路径包含 /api/v1。
- 实例需启用 VIDEO_INGEST_ENABLED=1 并运行媒体 Worker。深度解析还需开启系统运行设置 video.deep_analysis_enabled，并配置可用的深度视觉模型。
- 受限 X-API-Key 需要目标库的 ingest 权限来上传、管理上传会话、重解析和取消，另需 retrieve 权限来查状态、读结果和导出。平台 Key 还需传 X-Tenant-ID。用户可用 Bearer JWT，操作仍受空间角色和知识库读写权限限制。见[认证与权限](01-api-overview.md#认证方式)。

## 分片上传 {#upload}

| 操作 | HTTP 路径 | 成功状态 |
| --- | --- | --- |
| 创建会话 | POST /api/v1/knowledge-bases/{kb_id}/knowledge/video-uploads | 201 |
| 查询会话 | GET /api/v1/knowledge-bases/{kb_id}/knowledge/video-uploads/{upload_id} | 200 |
| 上传或重传分片 | PUT /api/v1/knowledge-bases/{kb_id}/knowledge/video-uploads/{upload_id}/parts/{part_number} | 200 |
| 合并并提交解析 | POST /api/v1/knowledge-bases/{kb_id}/knowledge/video-uploads/{upload_id}/complete | 200 |
| 取消未完成的会话 | DELETE /api/v1/knowledge-bases/{kb_id}/knowledge/video-uploads/{upload_id} | 200 |

创建会话使用 application/json：

~~~json
{
  "file_name": "product-demo.mp4",
  "size": 5242880,
  "mime": "video/mp4",
  "process_config": {"video_parse_mode": "deep"}
}
~~~

文件名、原文件字节数和 MIME 必填，单文件最大 2 GiB。可选 folder_path 和 tag_ids。video_parse_mode 可选 standard（抽帧和 OCR，按配置补充画面描述与转写）或 deep（rea-video 逐镜拆解）。省略时继承知识库默认，旧库缺省为 standard。解析时长另受 Worker 配置限制。

创建响应的 data 返回 upload_id、part_size、completed_parts 和 status。按服务端返回的 part_size 切分原文件，从 1 开始编号。分片请求使用原始二进制请求体（application/octet-stream），除最后一片外必须等于 part_size，最后一片发送剩余字节。中断后查询 completed_parts，只补传缺失片。

下例使用 Bash、curl、jq 和 GNU dd，按会话返回的大小上传每个分片。将 standard 改为 deep 即可提交深度解析。

~~~bash
# 先在调用环境设置 BASE、KB_ID、API_KEY。
set -euo pipefail
video=product-demo.mp4
uploads="$BASE/api/v1/knowledge-bases/$KB_ID/knowledge/video-uploads"
auth=(-H "X-API-Key: $API_KEY")
size=$(wc -c < "$video" | tr -d '[:space:]')
session=$(jq -nc --arg name "$(basename "$video")" --argjson size "$size" \
  '{file_name:$name,size:$size,mime:"video/mp4",process_config:{video_parse_mode:"standard"}}' |
  curl --fail-with-body -sS "${auth[@]}" -H 'Content-Type: application/json' -d @- "$uploads")
upload_id=$(jq -er '.data.upload_id' <<< "$session")
part_size=$(jq -er '.data.part_size' <<< "$session")
part_count=$(( (size + part_size - 1) / part_size ))
for (( part=1; part<=part_count; part++ )); do
  dd if="$video" bs="$part_size" skip="$((part - 1))" count=1 status=none |
    curl --fail-with-body -sS -X PUT "${auth[@]}" -H 'Content-Type: application/octet-stream' \
      --data-binary @- "$uploads/$upload_id/parts/$part"
done
completed=$(curl --fail-with-body -sS -X POST "${auth[@]}" "$uploads/$upload_id/complete")
knowledge_id=$(jq -er '.data.knowledge_id' <<< "$completed")
printf '%s\n' "$knowledge_id"
~~~

complete 返回的 knowledge_id 是视频知识条目 ID，后续查询和重解析使用它。上传会话的 status=completed 表示文件已合并，解析仍在后台执行。如果未收到完成响应，保留 upload_id，查询同一会话，需要时重试 complete。

## 解析状态与标准结果 {#status}

| HTTP 路径 | 用途 |
| --- | --- |
| GET /api/v1/knowledge/{id}/media-status | 返回 upload_status、process_status、asset 和当前 run。 |
| GET /api/v1/knowledge/{id}/video | 返回 asset、run、segments、evidences、keyframes、next_offset。offset 默认 0，limit 默认 100，范围 1–100。可传 segment_id 定位片段。 |

建议每隔几秒查询状态，并给调用方设置总超时。run.status 为 queued 或 processing 时继续等待，completed 表示完成，failed 或 cancelled 时查看 stage 和 failure_code。旧运行缺少 parse_mode 时按 standard 读取。时间字段使用毫秒，next_offset 为 null 表示读取完毕。

asset.current_run_id 表示当前任务，asset.active_run_id 表示已发布版本。重解析期间两者可能不同，视频详情优先返回已发布版本。调用方可记录当前 run.id，并在读取最新结果时校对版本。

## 重新解析与取消 {#reparse}

POST /api/v1/knowledge/{id}/reparse，按需传入：

~~~json
{"process_config":{"video_parse_mode":"deep"}}
~~~

也可指定 standard。传入 process_config 时会替换之前保存的覆盖项，需要保留的覆盖配置请一并发送。省略请求体会沿用已有覆盖和知识库默认配置。请求成功表示已提交，随后轮询状态。POST /api/v1/knowledge/{id}/cancel-parse 可取消正在处理的任务。

同库批量重解析使用 POST /api/v1/knowledge/batch-reparse：

~~~json
{"kb_id":"知识库ID","ids":["视频知识ID-1","视频知识ID-2"],"video_parse_mode":"deep"}
~~~

批量请求的顶层 video_parse_mode 仅对视频生效，会合并进各视频自己的处理覆盖配置。

## 深度结果、关键帧与导出 {#analysis}

| HTTP 路径 | 返回内容 |
| --- | --- |
| GET /api/v1/knowledge/{id}/video/analysis?offset=0&limit=50 | 已发布的深度分析，默认每页 50 镜，最多 100 镜。 |
| GET /api/v1/knowledge/{id}/video/analysis/export?format=zip | 可下载文件。format 支持 zip（默认）、html、md、json。 |
| GET /api/v1/knowledge/{id}/video/frame/{frame_id} | 已发布的 JPEG 关键帧。可将镜头的 thumbnail_id 作为 frame_id。 |

分析接口的 data 包含版本信息、run_id、duration_ms、shot_count、pacing、可选 overview、pending、budget、shots 和 next_offset。逐镜含起止时间、画面描述、分析维度、关键帧时间及可选的 segment_id、thumbnail_id、prompt。pending 说明缺失证据或待复核项。跨页发现 run_id 改变时，回到第一页重读。没有已发布的深度结果时，分析和导出返回 404。

JSON 导出直接返回完整分析对象。ZIP 包含 VIDEO.md、report.md、report.html、analysis.json 和可读取的代表性关键帧。

~~~bash
curl --fail-with-body -sS -H "X-API-Key: $API_KEY" \
  "$BASE/api/v1/knowledge/$knowledge_id/video/analysis/export?format=zip" -o analysis.zip
~~~

## 原视频播放 {#playback}

用户端用 Bearer JWT 请求 POST /api/v1/knowledge/{id}/video/playback-token，获得约 5 分钟有效的 token 和 expires_at。播放请求是 GET /api/v1/knowledge/{id}/video/stream?token=…，支持 HEAD 和 Range。播放器关键帧请求为 GET /api/v1/knowledge/{id}/video/keyframes/{frame_id}?token=…。播放不接受 API Key。服务端如需读取原文件，可使用[知识文件下载](02-api-knowledge.md)，如需读取关键帧，可使用上面的 frame 接口。

## 常见错误

| 现象 | 检查项 |
| --- | --- |
| 400 上传数据无效 | 检查 MP4 文件名、声明的字节数、MIME、分片尺寸与模式配置。 |
| 401 / 403 | 检查凭证、空间、目标库和 ingest / retrieve 权限。 |
| 404 深度结果不存在 | 用 media-status 和视频详情核对运行模式，确认首次深度解析已发布。 |
| 文件上传成功但解析失败 | 查看 run.stage、failure_code 和媒体 Worker 日志，检查文件内容、时长、模型与预算。 |
