"""Import a local, authorized observation manifest through the Media App MCP."""
import argparse
import csv
import hashlib
import io
import json
import os
from pathlib import Path
import stat
import sys
from urllib import error, parse, request
import uuid

SIGNALS = {"personality", "background", "clothing", "opening", "categories"}
COLUMNS = {"video_id", "url", "likes"}


class ImportFailure(Exception):
    """A message safe for terminal output, without samples or credentials."""


def require(ok, message):
    if not ok:
        raise ImportFailure(message)


def encoded(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def digest(value):
    return hashlib.sha256(encoded(value)).hexdigest()


def clean(value, limit):
    return isinstance(value, str) and value.strip() and len(value) <= limit and not any(
        ord(c) < 32 for c in value
    )


def safe_url(raw, endpoint=False):
    if not clean(raw, 1200) or len(raw.encode()) > 1200 or any(c in raw for c in "?#\\ "):
        return False
    try:
        url = parse.urlsplit(raw)
        if not url.hostname or url.username is not None or url.port == 0:
            return False
    except ValueError:
        return False
    if endpoint and not url.path.endswith("/mcp"):
        return False
    return url.scheme == "https" or (
        endpoint and url.scheme == "http" and url.hostname in ("127.0.0.1", "::1")
    )


def unique_keys(pairs):
    row = dict(pairs)
    require(len(pairs) == len(row), "JSON 包含重复键")
    return row


def csv_samples(text):
    reader = csv.DictReader(io.StringIO(text, newline=""), strict=True)
    headers = reader.fieldnames or []
    require(len(headers) == len(set(headers)) and COLUMNS <= set(headers) <= COLUMNS | SIGNALS,
            "CSV 列名缺失、重复或不在允许列表")
    for line, row in enumerate(reader, 2):
        require(None not in row and None not in row.values() and row["likes"].isdecimal(),
                f"CSV 第 {line} 行列数或点赞数错误")
        signals = {k: row[k].strip() for k in SIGNALS & row.keys() if row[k].strip()}
        yield dict(video_id=row["video_id"], url=row["url"], likes=int(row["likes"]), signals=signals)


def load_samples(path):
    require(path.is_file() and path.stat().st_size <= 4 << 20, "需要不超过 4 MiB 的本地清单")
    text = path.read_text(encoding="utf-8-sig")
    if path.suffix.lower() == ".csv":
        rows = csv_samples(text)
    else:
        require(path.suffix.lower() == ".json", "清单须为 JSON 或 CSV")
        rows = json.loads(text, object_pairs_hook=unique_keys)
        require(isinstance(rows, list), "JSON 顶层须为数组")
    result = {}
    for line, item in enumerate(rows, 1):
        msg = f"第 {line} 项格式、字段或来源地址无效"
        require(isinstance(item, dict) and item.keys() == COLUMNS | {"signals"}, msg)
        video, signals = item["video_id"], item["signals"]
        require(clean(video, 128) and len(video.encode()) <= 128 and video == video.strip(), msg)
        require(safe_url(item["url"]), msg)
        require(type(item["likes"]) is int and 0 <= item["likes"] <= 10**10, msg)
        require(isinstance(signals, dict) and signals and signals.keys() <= SIGNALS
                and all(clean(v, 200) for v in signals.values()), msg)
        require(video not in result or item == result[video], f"第 {line} 项与同 ID 样本内容冲突")
        result[video] = item
        require(len(result) <= 500, "去重后超过单项目 500 条上限")
    require(result, "清单为空")
    return list(result.values())


def read_token(path):
    # Never accept a credential on the command line or follow a symlink.
    flags = os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK
    with os.fdopen(os.open(path, flags), "rb") as stream:
        info = os.fstat(stream.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid()
                and info.st_mode & 0o077 == 0 and info.st_size <= 514,
                "令牌必须存放在当前用户拥有的私有文件中，建议权限 0600")
        token = stream.read(515).rstrip(b"\r\n")
    require(32 <= len(token) <= 512 and all(32 < b < 127 for b in token), "令牌文件格式无效")
    return token.decode("ascii")


class NoRedirect(request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class MCP:
    def __init__(self, url, token):
        require(safe_url(url, endpoint=True), "MCP 地址必须是 HTTPS 或本机回环 HTTP，路径以 /mcp 结尾")
        self.url = url
        self.headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json",
                        "Accept": "application/json, text/event-stream", "MCP-Protocol-Version": "2025-11-25"}
        self.http = request.build_opener(request.ProxyHandler({}), NoRedirect())

    def __call__(self, name, value, key=None):
        item = {"input": value}
        if key:
            item["request_key"] = key
        body = {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                "params": {"name": name, "arguments": {"items": [item]}}}
        req = request.Request(self.url, encoded(body), self.headers)
        try:
            with self.http.open(req, timeout=30) as response:
                raw = response.read((4 << 20) + 1)
        except error.HTTPError as exc:
            raise ImportFailure(f"MCP HTTP {exc.code}，请检查服务地址和当前设备的授权") from None
        except OSError:
            raise ImportFailure("连接中断或结果未知，恢复连接后使用原清单和参数重试") from None
        require(len(raw) <= 4 << 20, "MCP 回执过大")
        reply = json.loads(raw)
        require("result" in reply, "MCP 拒绝请求，请核实身份和工具写权限")
        result = reply["result"]
        row, = result["structuredContent"]["results"]
        code = row.get("code")
        if code or result.get("isError"):
            public = {"not_found", "revision_conflict", "project_state_conflict", "project_too_large",
                      "invalid_input", "request_conflict", "forbidden"}
            raise ImportFailure(f"{name} 失败，{code if code in public else '请检查服务和权限'}")
        return row["data"]


def transfer(call, samples, *, name, profile_url, device, project_id=None, page_size=50, max_pages=None):
    """Use the server's revision and stored prefix as the only source of progress."""
    meta = dict(name=name, profile_url=profile_url, device=device)
    fingerprint = digest(samples)
    if not project_id:
        # A lost creation response is recovered by replay, even across processes.
        created = call("start_research", dict(meta, authorized=True), "research:" + digest([name, profile_url]))
        project_id = created["project_id"]
    project_id = str(uuid.UUID(project_id))
    project = call("get_project", {"project_id": project_id})
    pages = 0
    while True:
        require(project["project_id"] == project_id and project["kind"] == "research" and
                all(project.get(k) == v for k, v in meta.items()), "设备、主页或项目名称不匹配，已停止")
        stored = project.get("samples", [])
        offset = len(stored)
        require(stored == samples[:offset], "已导入样本与清单不一致，已停止")
        checkpoint = project.get("checkpoint", "")
        status = project["status"]
        if status in {"collected", "review", "accepted", "rejected"}:
            require(offset == len(samples) and not checkpoint, "项目已结束，清单内容不一致")
            return project_id, status, offset
        require(status != "paused", "采集已暂停，请在人物研究页确认恢复后再重试")
        require(status == "collecting", "当前项目不可继续采集")
        expected = f"manifest:{fingerprint}:{offset}" if offset else ""
        require(checkpoint == expected and offset < len(samples), "清单已变化或检查点不属于本次导入")
        if pages == max_pages:
            return project_id, status, offset
        end = min(len(samples), offset + page_size)
        payload = dict(project_id=project_id, expected_revision=project["revision"], device=device,
                       checkpoint=checkpoint, samples=samples[offset:end])
        if end < len(samples):
            payload["next"] = f"manifest:{fingerprint}:{end}"
        project = call("append_research_page", payload, "page:" + digest(payload))
        require(len(project.get("samples", [])) == end, "服务端未确认该页全部样本，已停止")
        pages += 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path)
    parser.add_argument("--name", required=True)
    parser.add_argument("--profile-url", required=True)
    parser.add_argument("--device", required=True)
    parser.add_argument("--project-id", help="existing project with matching name, URL and device")
    parser.add_argument("--endpoint", default="http://127.0.0.1:18094/mcp")
    parser.add_argument("--token-file", type=Path)
    parser.add_argument("--authorized", action="store_true", help="confirm permission to submit the samples")
    parser.add_argument("--check-only", action="store_true", help="local validation, no network calls")
    parser.add_argument("--page-size", type=int, default=50)
    parser.add_argument("--max-pages", type=int)
    args = parser.parse_args()
    try:
        require(clean(args.name, 120) and clean(args.device, 96) and safe_url(args.profile_url),
                "名称、设备或 HTTPS 主页地址无效")
        require(1 <= args.page_size <= 50 and (args.max_pages is None or args.max_pages > 0),
                "每页限制为 1 至 50 条，页数须为正整数")
        rows = load_samples(args.manifest)
        if args.check_only:
            print(f"本地校验通过，去重后共 {len(rows)} 条")
            return 0
        require(args.authorized and args.token_file, "提交前需要 --authorized 和 --token-file")
        result = transfer(MCP(args.endpoint, read_token(args.token_file)), rows, name=args.name,
                          profile_url=args.profile_url, device=args.device, project_id=args.project_id,
                          page_size=args.page_size, max_pages=args.max_pages)
        print(f"项目 {result[0]}　状态 {result[1]}　样本 {result[2]}/{len(rows)}")
        return 0
    except ImportFailure as exc:
        print(str(exc), file=sys.stderr)
    except (OSError, ValueError, TypeError, KeyError, csv.Error, RecursionError, AttributeError):
        print("文件、项目标识或服务回执格式有误，请核对后重试", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
