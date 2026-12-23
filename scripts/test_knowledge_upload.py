#!/usr/bin/env python3
"""Upload one local file to SenseDeep. Python 3.9+; no third-party packages."""

import argparse
import getpass
import itertools
import json
import mimetypes
import os
from pathlib import Path
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from uuid import uuid4


DEFAULT_BASE = "http://192.168.2.55:8900"
DEFAULT_KB = "1ff2c7dd-79c3-4ba6-8133-cc47dc04f159"
BUFFER_SIZE = 1024 * 1024


class UploadError(Exception):
    pass


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def client(base, credential_headers):
    opener = build_opener(NoRedirect())

    def request(method, route, body=None, content_type=None, length=None):
        headers = {"Accept": "application/json", **credential_headers}
        if content_type is not None:
            headers["Content-Type"] = content_type
        if length is not None:
            headers["Content-Length"] = str(length)
        req = Request(base + "/api/v1" + route, data=body, headers=headers, method=method)
        try:
            with opener.open(req, timeout=120) as response:
                raw = response.read()
            result = json.loads(raw)
        except HTTPError as exc:
            raw = exc.read(8192)
            request_id = exc.headers.get("X-Request-ID")
            try:
                error = json.loads(raw)
                message = error.get("error") or error.get("message") or error
                if isinstance(message, dict):
                    message = message.get("message") or message
                if exc.code == 409 and isinstance(error.get("data"), dict):
                    existing_id = error["data"].get("id")
                    if existing_id:
                        message = f"{message}（已有条目 ID：{existing_id}）"
            except (ValueError, AttributeError):
                message = "服务返回 HTML，请核对识渊服务地址及反向代理路由" if b"<html" in raw.lower() else raw.decode(errors="replace")[:300]
            suffix = f"（请求 ID：{request_id}）" if request_id else ""
            raise UploadError(f"{method} {route} → HTTP {exc.code}{suffix}：{message}") from None
        except (URLError, TimeoutError) as exc:
            raise UploadError(f"{method} {route} → 连接失败或超时：{exc}") from None
        except ValueError:
            raise UploadError(f"{method} {route} → 响应不是有效 JSON，请检查服务地址") from None
        if not isinstance(result, dict) or not result.get("success") or not isinstance(result.get("data"), dict):
            raise UploadError(f"{method} {route} → 响应缺少预期的 success/data")
        return result["data"]

    return request


def upload_file(send, root, path, size, vlm_model_id):
    boundary = uuid4().hex
    name = path.name.replace("\\", "\\\\").replace('"', '\\"')
    mime = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
    prefix = b""
    if vlm_model_id:
        config = json.dumps({"vlm_config": {"enabled": True, "model_id": vlm_model_id}})
        prefix = (
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"process_config\"\r\n\r\n{config}\r\n"
        ).encode()
    prefix += (
        f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\n'
        f"Content-Type: {mime}\r\n\r\n"
    ).encode()
    suffix = f"\r\n--{boundary}--\r\n".encode()
    with path.open("rb") as stream:
        chunks = iter(lambda: stream.read(BUFFER_SIZE), b"")
        data = send("POST", root + "/file", itertools.chain((prefix,), chunks, (suffix,)),
                    f"multipart/form-data; boundary={boundary}", len(prefix) + size + len(suffix))
    return data.get("id")


def upload_video(send, root, path, size, mode):
    uploads = root + "/video-uploads"
    payload = json.dumps({
        "file_name": path.name,
        "size": size,
        "mime": "video/mp4",
        "process_config": {"video_parse_mode": mode},
    }).encode()
    session = send("POST", uploads, payload, "application/json")
    upload_id = session.get("upload_id")
    part_size = session.get("part_size")
    if not upload_id or not isinstance(part_size, int) or not 1 <= part_size <= 32 * BUFFER_SIZE:
        raise UploadError("上传会话响应缺少有效的 upload_id 或 part_size")
    session_path = uploads + "/" + quote(upload_id, safe="")
    part_count = (size + part_size - 1) // part_size
    print(f"上传会话：{upload_id}，共 {part_count} 片，解析模式：{mode}", flush=True)
    with path.open("rb") as stream:
        for part in range(1, part_count + 1):
            length = min(part_size, size - (part - 1) * part_size)
            content = stream.read(length)
            if len(content) != length:
                raise UploadError("读取文件的长度发生变化，请检查文件后重试")
            send("PUT", f"{session_path}/parts/{part}", content, "application/octet-stream")
            print(f"已上传 {part}/{part_count}", flush=True)
    result = send("POST", session_path + "/complete", b"")
    return result.get("knowledge_id")


def wait_for_parse(send, entry, video, seconds):
    deadline = time.monotonic() + seconds
    while True:
        data = send("GET", entry + ("/media-status" if video else ""))
        run = (data.get("run") or {}) if video else data
        status = run.get("status" if video else "parse_status")
        detail = run.get("failure_code") or run.get("error_message") or ""
        stage = run.get("stage") or ""
        print(f"解析状态：{status or '未知'} {stage} {detail}".rstrip(), flush=True)
        if status == "completed":
            return
        if status in {"failed", "cancelled", "canceled"}:
            raise UploadError(f"任务已提交，解析结果为 {status}")
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise UploadError("等待解析超时。任务仍可在知识库里查看，请勿为此重复上传")
        time.sleep(min(3, remaining))


def main():
    parser = argparse.ArgumentParser(description="测试识渊知识库文件上传，按扩展名自动选择普通或 MP4 分片接口。")
    parser.add_argument("file", type=Path, help="本地文件路径")
    parser.add_argument("--base", default=os.environ.get("SENSEDEEP_BASE_URL") or DEFAULT_BASE, help="识渊服务入口")
    parser.add_argument("--kb-id", default=os.environ.get("SENSEDEEP_KB_ID") or DEFAULT_KB, help="目标知识库 ID")
    parser.add_argument("--video-mode", choices=("standard", "deep"), default="standard", help="MP4 解析方式，默认 standard")
    parser.add_argument("--vlm-model-id", help="图片上传时为本次解析指定视觉模型 ID")
    parser.add_argument("--wait", type=int, default=0, metavar="SECONDS", help="轮询解析的最长等待秒数，默认仅验证上传")
    args = parser.parse_args()

    base = args.base.rstrip("/")
    if base.endswith("/api/v1"):
        base = base[:-7]
    url = urlsplit(base)
    if url.scheme not in {"http", "https"} or not url.hostname or url.username or url.password or url.query or url.fragment:
        parser.error("--base 必须是识渊部署的 HTTP/HTTPS 地址")
    if args.wait < 0:
        parser.error("--wait 必须大于或等于 0")
    path = args.file.expanduser()
    if not path.is_file():
        parser.error(f"文件不存在：{path}")
    size = path.stat().st_size
    if size == 0 or any(ch in path.name for ch in "\r\n"):
        parser.error("请提供非空文件，且文件名不能含换行")
    is_video = path.suffix.lower() == ".mp4"
    if is_video and size > 2 * 1024 ** 3:
        parser.error("MP4 超过 2 GiB 的服务端限制")
    if args.vlm_model_id and is_video:
        parser.error("--vlm-model-id 用于普通文件上传，请在识渊配置视频视觉模型")
    if args.video_mode == "deep" and not is_video:
        parser.error("--video-mode deep 只适用于 MP4")

    print(f"服务：{base}\n知识库：{args.kb_id}\n文件：{path.name}（{size} 字节）", flush=True)
    key = os.environ.get("SENSEDEEP_API_KEY", "").strip() or getpass.getpass("请输入该知识库的 API Key：").strip()
    if not key:
        parser.error("需要 API Key")
    headers = {"X-API-Key": key}
    if tenant := os.environ.get("SENSEDEEP_TENANT_ID"):
        headers["X-Tenant-ID"] = tenant
    send = client(base, headers)
    root = "/knowledge-bases/" + quote(args.kb_id, safe="") + "/knowledge"
    try:
        knowledge_id = (upload_video(send, root, path, size, args.video_mode) if is_video
                        else upload_file(send, root, path, size, args.vlm_model_id))
        if not knowledge_id:
            raise UploadError("提交响应中没有知识条目 ID")
        print(f"上传成功，知识条目 ID：{knowledge_id}", flush=True)
        entry = "/knowledge/" + quote(knowledge_id, safe="")
        if args.wait:
            wait_for_parse(send, entry, is_video, args.wait)
            if is_video and args.video_mode == "deep":
                report = send("GET", entry + "/video/analysis?limit=1")
                print(f"深度解析已发布：{report['shot_count']} 个镜头，run_id={report['run_id']}")
    except (OSError, UploadError) as exc:
        print(f"测试失败：{exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
