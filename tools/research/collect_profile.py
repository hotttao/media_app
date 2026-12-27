"""Coordinate trusted local collection and analysis adapters. No platform HTTP client."""
import argparse
import fcntl
import json
import os
from pathlib import Path
from urllib.parse import unquote, urlsplit
import re
import resource
import stat
import subprocess
import sys
import tempfile

# Resolve the sibling module even under Python's isolated mode.
sys.path.insert(0, str(Path(__file__).resolve().parent))
import import_samples as importer

from import_samples import ImportFailure, clean, digest, encoded, require, safe_url, unique_keys

LOGIN_REQUIRED = 75
MAX_MEDIA = 256 << 20
MAX_JSON = 256 << 10
PUBLIC_ID = re.compile(r"[A-Za-z0-9_-]{1,128}")
SENSITIVE = re.compile(r"(?i)(?:bearer\s+|https?://|(?:token|secret|cookie|signature|password|authorization|api[_-]?key)\s*[:=])")


class LoginRequired(Exception):
    pass


def adapter(path):
    require(path.is_absolute(), "采集器与分析器须使用绝对路径")
    resolved = path.resolve(strict=True)
    info = resolved.stat()
    require(stat.S_ISREG(info.st_mode) and os.access(resolved, os.X_OK)
            and info.st_uid in {0, os.getuid()} and not info.st_mode & 0o022,
            "仅允许当前用户或系统拥有、其他用户无法改写的可信程序")
    return str(resolved)


def atomic_json(path, value):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        f.write(encoded(value))
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name, path)


def invoke(program, message, directory, media=None):
    """Do not pass bearer tokens, inherited secrets, URLs for download, or shell strings."""
    limit = MAX_MEDIA if media else MAX_JSON

    def bounds():
        resource.setrlimit(resource.RLIMIT_FSIZE, (limit + 1, limit + 1))

    with tempfile.NamedTemporaryFile(dir=directory, delete=False) as output:
        tmp = Path(output.name)
        try:
            result = subprocess.run(
                [program], input=encoded(message) + b"\n", stdout=output,
                stderr=subprocess.DEVNULL, timeout=300, cwd=directory,
                env={"PATH": os.defpath, "HOME": str(Path.home()), "LANG": "C.UTF-8"},
                preexec_fn=bounds, umask=0o077,
            )
            if result.returncode == LOGIN_REQUIRED:
                raise LoginRequired
            require(result.returncode == 0, "本机程序执行失败，请检查适配器后重试")
            require(0 < output.tell() <= limit, "本机程序输出为空或超过上限")
            if media:
                os.fsync(output.fileno())
                os.replace(tmp, media)
                return
            output.seek(0)
            return json.load(output, object_pairs_hook=unique_keys)
        finally:
            tmp.unlink(missing_ok=True)


def evidence_url(raw):
    if not safe_url(raw):
        return False
    path = unquote(urlsplit(raw).path)
    # Permit public watch/profile paths only. Adapters must resolve signed
    # delivery addresses internally and never surface them in observations.
    return not SENSITIVE.search(path) and not any(c in path for c in "?#;=%") and not re.search(
        r"(?i)(?:/(?:token|signature|secret|password|auth|key)/|\.(?:mp4|mov|m3u8|webm|mkv|ts)$)", path
    )


def page_data(reply, seen):
    require(isinstance(reply, dict) and set(reply) <= {"items", "next"}, "采集器回执字段无效")
    items, cursor = reply.get("items"), reply.get("next", "")
    require(isinstance(items, list) and len(items) <= 50, "每页最多 50 项")
    require(cursor == "" or (clean(cursor, 256) and cursor not in seen
                              and not SENSITIVE.search(cursor)), "采集检查点无效或循环")
    for item in items:
        require(isinstance(item, dict) and item.keys() == importer.COLUMNS
                and isinstance(item["video_id"], str) and PUBLIC_ID.fullmatch(item["video_id"])
                and evidence_url(item["url"]) and type(item["likes"]) is int
                and 0 <= item["likes"] <= 10**10, "视频元数据无效，请仅提供公开证据地址和视频标识")
    return items, cursor


def observations(reply):
    require(isinstance(reply, dict) and set(reply) == {"signals"}, "分析器只能返回 signals")
    signals = reply["signals"]
    require(isinstance(signals, dict) and signals and signals.keys() <= importer.SIGNALS
            and all(clean(v, 200) and not SENSITIVE.search(v) for v in signals.values()),
            "观察内容无效，请移除链接、凭据或额外字段")
    return signals


def collect(directory, *, profile_url, device, name, collector, analyzer, max_pages=None):
    require(evidence_url(profile_url) and clean(device, 96) and clean(name, 120)
            and not SENSITIVE.search(device) and not SENSITIVE.search(name),
            "设备、研究名称或公开 HTTPS 主页无效")
    programs = (adapter(collector), adapter(analyzer))
    identity = digest([profile_url, device, name, *programs])
    directory.mkdir(mode=0o700, exist_ok=True)
    info = directory.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and not info.st_mode & 0o077,
            "工作目录必须为当前用户拥有的私有目录，建议权限 0700")
    directory = directory.resolve()
    lock = os.open(directory, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        state_file = directory / "checkpoint.json"
        if state_file.is_file() and not state_file.is_symlink():
            state = json.loads(state_file.read_bytes(), object_pairs_hook=unique_keys)
            require(state["identity"] == identity, "主页、设备、研究名称或适配器已改变，请指定新工作目录")
        else:
            require(not any(directory.iterdir()), "首次运行需要空工作目录")
            state = dict(identity=identity, seen=[], pending=[], samples=[], done=False, cursor="")
            atomic_json(state_file, state)
        source = {"device": device, "profile_url": profile_url}
        imported = {v["video_id"]: v for v in state["samples"]}
        pages = 0
        while not state["done"]:
            if not state["pending"]:
                if pages == max_pages:
                    return None
                require(len(state["seen"]) < 500, "分页数量超限，已停止")
                reply = invoke(programs[0], dict(source, op="list", cursor=state["cursor"], limit=50), directory)
                records, cursor = page_data(reply, state["seen"])
                state.update(pending=records, cursor=cursor)
                if cursor:
                    state["seen"].append(cursor)
                # Preserve the complete page before starting any downloads.
                state["done"] = not cursor and not records
                atomic_json(state_file, state)
                pages += 1
            while state["pending"]:
                item = state["pending"][0]
                video = item["video_id"]
                if video in imported:
                    require(imported[video]["url"] == item["url"], "同一视频标识对应不同证据地址")
                else:
                    require(len(imported) < 500, "单项目超过 500 条，请调整授权采集范围")
                    media = directory / (digest(video) + ".media")
                    if not state.get("downloaded"):
                        invoke(programs[0], dict(source, op="download", video_id=video), directory, media)
                        state["downloaded"] = True
                        atomic_json(state_file, state)
                    require(not media.is_symlink() and media.is_file()
                            and not media.stat().st_mode & 0o077, "已下载文件不存在或权限异常")
                    obs = invoke(programs[1], dict(op="analyze", video_id=video, media_file=str(media)), directory)
                    imported[video] = dict(item, signals=observations(obs))
                    state["samples"].append(imported[video])
                state.pop("downloaded", None)
                state["pending"].pop(0)
                state["done"] = not state["pending"] and not state["cursor"]
                atomic_json(state_file, state)
        require(state["samples"], "采集已结束，未获得样本")
        for item in state["samples"]:
            require(evidence_url(item["url"]) and PUBLIC_ID.fullmatch(item["video_id"]),
                    "本地样本含非公开证据或无效标识")
            observations({"signals": item["signals"]})
        manifest = directory / "samples.json"
        atomic_json(manifest, state["samples"])
        return importer.load_samples(manifest)
    finally:
        os.close(lock)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for arg in ("profile-url", "name", "device"):
        p.add_argument("--" + arg, required=True)
    for arg in ("directory", "collector", "analyzer"):
        p.add_argument("--" + arg, type=Path, required=True)
    p.add_argument("--authorized", action="store_true", required=True)
    p.add_argument("--max-pages", type=int)
    p.add_argument("--submit", action="store_true")
    p.add_argument("--token-file", type=Path)
    p.add_argument("--endpoint", default="http://127.0.0.1:18094/mcp")
    p.add_argument("--project-id")
    args = p.parse_args()
    try:
        require(args.max_pages is None or args.max_pages > 0, "页数必须为正整数")
        require(not args.submit or args.token_file, "提交需要指定 --token-file")
        meta = dict(profile_url=args.profile_url, device=args.device, name=args.name)
        rows = collect(args.directory, **meta, collector=args.collector, analyzer=args.analyzer,
                       max_pages=args.max_pages)
        if rows is None:
            print("已保存分页进度，可用原参数继续采集")
        elif args.submit:
            client = importer.MCP(args.endpoint, importer.read_token(args.token_file))
            pid, status, count = importer.transfer(client, rows, project_id=args.project_id, **meta)
            print(f"项目 {pid}　状态 {status}　样本 {count}/{len(rows)}")
        else:
            print(f"本地清单 samples.json 已完成，{len(rows)} 条。核对后可追加 --submit 与 --token-file 提交")
        return 0
    except LoginRequired:
        print("采集已暂停，请在原设备的授权程序中重新登录，再以原参数运行", file=sys.stderr)
        return LOGIN_REQUIRED
    except ImportFailure as exc:
        print(str(exc), file=sys.stderr)
    except (OSError, ValueError, TypeError, KeyError, subprocess.TimeoutExpired, RecursionError, AttributeError):
        print("请检查本机程序、工作目录和回执格式后重试", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
