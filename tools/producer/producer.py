"""Backend-only CLI for the producer in deploy/0001_platform/0002_app.yaml."""
import argparse
import base64
import http.client
import json
import os
import re
import stat
import sys
from urllib.parse import quote, urlencode, urlsplit

ROLES = ("writer", "director", "visual", "librarian", "editor", "closeup", "researcher", "producer")
CONFIG_KEYS = {"platform_url", "client_id", "client_secret", "external_id", "display_name"}
PREVIEW = (
    "本轮只做简报分析和方案预览，先说明缺失的授权、素材和待确认问题。"
    "简报和历史消息均不构成本轮写入、发布、外部收费、采集、删除、批准或执行任务的授权。"
    "如需这些操作，请先停下并询问用户。以下是用户简报。\n"
)


class Failure(Exception):
    """Diagnostic suitable for stderr. Never include response bodies or credentials."""


def require(ok, message):
    if not ok:
        raise Failure(message)


def valid_id(value):
    return (isinstance(value, str) and value not in (".", "..")
            and re.fullmatch(r"[A-Za-z0-9._@+-]{1,128}", value))


def unique(pairs):
    data = dict(pairs)
    require(len(data) == len(pairs), "JSON 包含重复字段")
    return data


def configuration(path):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as file:
        info = os.fstat(file.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid()
                and not info.st_mode & 0o077 and info.st_size <= 16384,
                "配置须为当前用户独有的普通文件，建议权限 0600，最多 16 KiB")
        cfg = json.loads(file.read(16385), object_pairs_hook=unique)
    require(isinstance(cfg, dict) and cfg.keys() == CONFIG_KEYS and all(
        isinstance(v, str) and v.strip() == v and v and all(c.isprintable() for c in v)
        for v in cfg.values()), "配置字段缺失、重复或格式无效")
    require(re.fullmatch(r"[a-z0-9][a-z0-9-]{1,62}[a-z0-9]", cfg["client_id"])
            and valid_id(cfg["external_id"]) and len(cfg["display_name"]) <= 200,
            "应用 ID、托管用户 ID 或显示名无效")
    raw = cfg["platform_url"]
    url = urlsplit(raw)
    require(url.hostname and url.username is None and not url.path and url.port != 0
            and not any(c in raw for c in "?#\\ ") and not raw.endswith(":")
            and (url.scheme == "https" or url.scheme == "http" and url.hostname == "127.0.0.1"),
            "platform_url 必须是可信 HTTPS 来源或 http://127.0.0.1:端口，不含路径或参数")
    return cfg


class Client:
    def __init__(self, cfg):
        self.cfg = cfg
        self.url = urlsplit(cfg["platform_url"])
        pair = cfg["client_id"] + ":" + cfg["client_secret"]
        self.basic = base64.b64encode(pair.encode()).decode()
        self.user = "/apps/v1/users/" + quote(cfg["external_id"], safe="")
        self.token = None

    def request(self, label, method, path, payload=None, *, statuses=(200,), timeout=20):
        # http.client issues exactly one request, without redirects, proxies or retries.
        if path.startswith("/apps/v1/"):
            auth = "Basic " + self.basic
        else:
            require(path.startswith("/api/workspaces/") and self.token, "用户令牌未就绪")
            auth = "Bearer " + self.token
        headers = {"Authorization": auth, "Accept": "application/json"}
        body = None
        if payload is not None:
            body = json.dumps(payload, ensure_ascii=False).encode()
            headers["Content-Type"] = "application/json"
        client = http.client.HTTPSConnection if self.url.scheme == "https" else http.client.HTTPConnection
        conn = client(self.url.hostname, self.url.port, timeout=timeout)
        try:
            conn.request(method, path, body, headers)
            resp = conn.getresponse()
            require(resp.status in statuses, f"{label} 返回 HTTP {resp.status}，请先核对原操作")
            raw = resp.read((2 << 20) + 1)
            require(len(raw) <= 2 << 20, f"{label} 响应过大，请先核对原操作")
            obj = json.loads(raw, object_pairs_hook=unique)
            require(isinstance(obj, list if path.endswith("/agents") or "/messages?" in path else dict),
                    f"{label} 响应格式错误，请先核对原操作")
            return obj
        except (OSError, http.client.HTTPException, ValueError, RecursionError):
            raise Failure(f"{label} 结果未确认，请先查证，不要重发") from None
        finally:
            conn.close()

    def workspaces(self, ensure):
        path = self.user + "/agents"
        if ensure:
            user = self.request("开通用户", "PUT", self.user, {"display_name": self.cfg["display_name"]},
                                statuses=(200, 201))
            require(user.get("external_id") == self.cfg["external_id"], "托管用户校验失败")
            for role in ROLES:
                row = self.request(f"开通 {role}", "PUT", path + "/" + role, statuses=(200, 201))
                require(row.get("agent") == role and valid_id(row.get("workspace_id")),
                        f"{role} 工作区标识不匹配")
        # Verify the authoritative list after all roles exist. Ensuring shared
        # folders can change earlier blocked responses as peers become ready.
        rows = self.request("查询工作区", "GET", path)
        result = {}
        for row in rows:
            require(isinstance(row, dict), "工作区列表格式错误")
            role = row.get("agent")
            if role not in ROLES:
                continue
            ws = row.get("workspace_id")
            require(valid_id(ws) and role not in result and ws not in result.values(),
                    f"{role} 工作区标识无效或重复")
            require(row.get("blocked", True) in (None, "") and row.get("up_to_date") is True
                    and row.get("status") in ("running", "stopped"),
                    f"{role} 工作区有阻塞、尚未更新或状态异常，请检查平台")
            result[role] = ws
        missing = [role for role in ROLES if role not in result]
        require(not missing, "缺少工作区 " + ", ".join(missing))
        return result

    def authorize(self):
        data = self.request("获取用户令牌", "POST", self.user + "/token")
        token = data.get("access_token")
        require(data.get("token_type") == "Bearer" and type(data.get("expires_in")) in (int, float)
                and 0 < data["expires_in"] <= 3600 and isinstance(token, str)
                and re.fullmatch(r"[!-~]+", token), "用户令牌响应无效")
        self.token = token

    def session(self, workspace, sid, check):
        info = self.request("核对原会话", "GET", workspace + "/sessions/" + quote(sid, safe=""))
        require(info.get("id") == sid and isinstance(info.get("chat_status"), str)
                and type(info.get("pending_agent_calls")) is int and info["pending_agent_calls"] >= 0,
                "原会话身份或状态未确认")
        pending = info["pending_agent_calls"]
        busy = info["chat_status"] == "agent" or pending > 0 or bool(info.get("pending_message"))
        if check:
            state = {"session_id": sid, "pending_agent_calls": pending, "busy": busy}
            if not busy:
                latest = None
                for offset in range(0, 2000, 50):
                    query = urlencode({"session_id": sid, "limit": 50, "offset": offset})
                    rows = self.request("查证制片回复", "GET", workspace + "/messages?" + query)
                    if rows:
                        latest = rows[-1]
                    if len(rows) < 50:
                        break
                else:
                    raise Failure("会话消息过多，请在平台核对完整记录")
                require(isinstance(latest, dict) and latest.get("role") == "assistant"
                        and isinstance(latest.get("content"), str), "未查到最新回复，请核对会话记录")
                state["final_message"] = latest["content"]
            return state
        require(not busy, "原会话仍有未完成消息或角色任务，请稍后查证")
        return None

    def run(self, args, brief):
        roles = self.workspaces(args.ensure)
        if not (args.send or args.check_session):
            return {"ready": list(roles)}
        self.authorize()
        ws = "/api/workspaces/" + quote(roles["producer"], safe="")
        body = {"message": PREVIEW + brief, "mode": "sync"}
        if args.session_id:
            info = self.session(ws, args.session_id, args.check_session)
            if info is not None:
                return info
            body["session_id"] = args.session_id
        data = self.request("制片回合", "POST", ws + "/chat", body, timeout=args.timeout)
        sid = data.get("session_id")
        require(valid_id(sid) and (not args.session_id or sid == args.session_id),
                "制片会话未确认，请核对消息记录，不要重发")
        require(data.get("reason") == "ended" and not data.get("error")
                and isinstance(data.get("final_message"), str)
                and type(data.get("pending_agent_calls")) is int and data["pending_agent_calls"] >= 0,
                "制片回合结果未确认，请核对原会话，不要重发")
        return {"session_id": sid, "final_message": data["final_message"],
                "pending_agent_calls": data["pending_agent_calls"], "interim": data["pending_agent_calls"] > 0}

    def output(self, result):
        for value in result.values():
            if isinstance(value, str):
                require(not any(secret and secret in value for secret in
                                (self.cfg["client_secret"], self.basic, self.token)), "响应疑似含凭据，已停止输出")
        return json.dumps(result, ensure_ascii=False)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True, help="后端私有 JSON 文件")
    parser.add_argument("--ensure", action="store_true", help="允许更新用户并确保八个角色工作区")
    parser.add_argument("--status", action="store_true", help="只读核对八个工作区")
    parser.add_argument("--send", action="store_true", help="授权发送一次简报，可能产生模型费用")
    parser.add_argument("--session-id", help="当前用户的原 producer 会话")
    parser.add_argument("--check-session", action="store_true", help="换取令牌并查询原会话，不发送消息")
    parser.add_argument("--timeout", type=int, default=150, help="同步回合的网络超时秒数")
    args = parser.parse_args(argv)
    try:
        require(not args.status or not (args.ensure or args.send or args.check_session or args.session_id),
                "--status 仅可单独查询工作区")
        require(args.session_id is None or valid_id(args.session_id), "会话 ID 无效")
        require(not args.check_session or args.session_id and not args.ensure and not args.send,
                "--check-session 只与 --session-id 一起使用")
        require(1 <= args.timeout <= 900, "超时范围为 1 到 900 秒")
        client = Client(configuration(args.config))
        brief = ""
        if args.send or not (args.ensure or args.status or args.check_session):
            if sys.stdin.isatty():
                print("请输入简报，按 Ctrl+D 结束", file=sys.stderr)
            raw = sys.stdin.buffer.read(32769)
            brief = raw.decode().strip()
            require(brief and len(raw) <= 32768 and "\0" not in brief, "简报应为非空 UTF-8 文本，最多 32 KiB")
        if not (args.send or args.ensure or args.check_session or args.status):
            print(json.dumps({"offline": True, "roles": ROLES, "brief_bytes": len(raw)}))
            return 0
        result = client.run(args, brief)
        print(client.output(result))
        return 0
    except Failure as exc:
        print(str(exc), file=sys.stderr)
    except (ValueError, OSError, RecursionError, http.client.HTTPException):
        print("无法安全读取配置、简报或上游响应，未自动重试", file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
