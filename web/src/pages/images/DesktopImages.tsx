import {
  ArrowDown,
  ArrowUp,
  ChevronRight,
  CircleCheck,
  ImagePlus,
  Monitor,
  RefreshCw,
  X,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Catalog } from "../../api";
import { validId } from "../workflows/model";
import "./images.css";

const base = "/desktop-images";
const states: Record<string, string> = {
  waiting: "等待桌面接单",
  running: "桌面处理中",
  paused: "等待本人核对",
  succeeded: "已交付",
  failed: "未完成",
  cancelled: "已取消",
};
const errors: Record<string, string> = {
  desktop_not_configured: "当前方式尚未配置。请切换生成方式，或核对已发布的能力和设备队列。",
  workflow_unconfigured: "当前账号尚未连接 Infra。",
  workflow_unauthorized: "当前账号没有相应的 Workflow 权限。",
  forbidden: "当前账号不可执行此操作。",
  review_expired: "确认内容已经失效，请返回重新核对。",
  request_conflict: "请求内容已变化，请重新核对。",
  definition_mismatch: "参考图的类型与当前能力不一致，请刷新后重新选择。",
  resource_unavailable: "无法读取参考图，请重新选择。",
  evidence_unavailable: "交付记录与任务不符，结果暂不展示。",
  not_found: "找不到此桌面任务，或你无权查看。",
  invalid_input: "请检查提示词和所选参考图。",
  job_not_cancellable: "任务已结束，请刷新状态。",
};
function explain(error: unknown) {
  return (
    (error instanceof Error && errors[error.message]) || "暂时无法确认操作结果，请查看任务记录或重试原请求。"
  );
}
type Picture = {
  resource_id: string;
  name: string;
  width: number;
  height: number;
  evidence_kind?: string;
  mime_type: string;
  content_base64?: string;
};
type Page<T> = { items: T[]; next_after?: string };
type Mode = "manual" | "auto";
const modes = { manual: "手动选图", auto: "自动生成" } as const;
type Options = Page<Picture> & { mode: Mode; binding: string; definition_id: string; read_only: boolean };
type Review = { mode: Mode; confirmation: string; prompt: string; binding: string; references: Picture[] };
type Job = {
  mode: Mode;
  read_only?: boolean;
  job_id: string;
  created_at: string;
  status: string;
  images: string[];
  result?: Picture;
  error?: string;
};
type Props = { api: Catalog; id?: string; readOnly: boolean; onDirtyChange: (value: boolean) => void };

function Preview({ picture, alt }: { picture: Picture; alt: string }) {
  return (
    <div className="pr-frame">
      <div className="pr-image">
        <img src={`data:${picture.mime_type};base64,${picture.content_base64}`} alt={alt} />
      </div>
      <div className="pr-info">
        <strong>{alt}</strong>
        <small>
          {picture.width} × {picture.height} · {picture.resource_id}
        </small>
      </div>
    </div>
  );
}

function History({ api }: { api: Catalog }) {
  const [list, setList] = useState<Page<Job>>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [after, setAfter] = useState("");
  const [refresh, reload] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: refresh reissues the read even when the cursor or job is unchanged.
  useEffect(() => {
    const ctl = new AbortController();
    setLoading(true);
    setError("");
    api
      .app<Page<Job>>(`${base}/jobs${after ? `?after=${after}` : ""}`, "GET", undefined, ctl.signal)
      .then((page) =>
        setList((previous) => ({
          ...page,
          items: after ? [...(previous?.items ?? []), ...page.items] : page.items,
        })),
      )
      .catch((e) => {
        if (!ctl.signal.aborted) setError(explain(e));
      })
      .finally(() => {
        if (!ctl.signal.aborted) setLoading(false);
      });
    return () => ctl.abort();
  }, [api, after, refresh]);
  return (
    <section className="pr-block di-history">
      <div className="pr-between">
        <h2>最近任务</h2>
        <button
          type="button"
          className="ma-flat"
          disabled={loading}
          onClick={() => {
            setAfter("");
            reload((n) => n + 1);
          }}
        >
          <RefreshCw />
          刷新
        </button>
      </div>
      {error && (
        <p role="alert" className="pr-error">
          {error}
        </p>
      )}
      {list?.items.map((j) => (
        <a key={j.job_id} className="di-entry" href={`#desktop-images/${j.job_id}`}>
          <div>
            <strong>
              {modes[j.mode]} · {states[j.status]}
            </strong>
            <small>
              {j.images.length ? `${j.images.length} 张参考图` : "文生图"} · {j.job_id.slice(0, 8)}
            </small>
            <small>{new Date(j.created_at).toLocaleString("zh-CN")}</small>
          </div>
          <ChevronRight />
        </a>
      ))}
      {loading && <small>正在读取任务…</small>}
      {!loading && !error && !list?.items.length && <small>此页暂无桌面生图任务。</small>}
      {list?.next_after && !error && (
        <button
          type="button"
          className="ma-secondary"
          disabled={loading}
          onClick={() => setAfter(list.next_after ?? "")}
        >
          更早的任务
        </button>
      )}
    </section>
  );
}

function Compose({ api, readOnly, onDirtyChange }: Props) {
  const [mode, setMode] = useState<Mode>("manual");
  const [options, setOptions] = useState<Options>();
  const [selected, choose] = useState<Picture[]>([]);
  const [text, setText] = useState("");
  const [review, setReview] = useState<Review>();
  const [error, setError] = useState("");
  const [busy, wait] = useState(false);
  const [refresh, reload] = useState(0);
  const [next, setNext] = useState("");
  const [refID, selectRef] = useState("");
  // biome-ignore lint/correctness/useExhaustiveDependencies: refresh reissues the read even when the cursor or job is unchanged.
  useEffect(() => {
    const ctl = new AbortController();
    wait(true);
    setError("");
    const query = new URLSearchParams();
    if (mode === "auto") query.set("mode", mode);
    if (next) query.set("after", next);
    api
      .app<Options>(base + (query.size ? `?${query}` : ""), "GET", undefined, ctl.signal)
      .then((v) => {
        if (ctl.signal.aborted) return;
        if (v.mode !== mode) throw new Error("desktop_not_configured");
        setOptions((old) => ({
          ...v,
          items: next && old?.definition_id === v.definition_id ? [...old.items, ...v.items] : v.items,
        }));
      })
      .catch((e) => {
        if (!ctl.signal.aborted) setError(explain(e));
      })
      .finally(() => {
        if (!ctl.signal.aborted) wait(false);
      });
    return () => ctl.abort();
  }, [api, mode, next, refresh]);
  function update(items: Picture[]) {
    choose(items);
    onDirtyChange(!!text || !!items.length);
  }
  function changeMode(value: Mode) {
    if (busy || mode === value) return;
    setMode(value);
    setOptions(undefined);
    setNext("");
    selectRef("");
    update([]);
    setReview(undefined);
    setError("");
  }
  function move(index: number, delta: number) {
    const items = selected.slice();
    items.splice(index + delta, 0, ...items.splice(index, 1));
    update(items);
  }
  const count = Array.from(text).length;
  const writable = options && !options.read_only && !readOnly;
  async function proceed() {
    if (!writable || busy || !text.trim() || count > 7500) return;
    wait(true);
    setError("");
    try {
      if (review) {
        const job = await api.app<Job>(`${base}/jobs`, "POST", {
          confirmation: review.confirmation,
          ...(review.mode === "auto" && { mode: review.mode }),
          confirmed: true,
        });
        onDirtyChange(false);
        location.hash = `desktop-images/${job.job_id}`;
      } else {
        const draft = await api.app<Review>(`${base}/review`, "POST", {
          ...(mode === "auto" && { mode }),
          prompt: text,
          images: selected.map((p) => p.resource_id),
          request_key: crypto.randomUUID(),
        });
        if (draft.mode !== mode || draft.binding !== options.binding) throw new Error("review_expired");
        setReview(draft);
      }
    } catch (e) {
      setError(explain(e));
    } finally {
      wait(false);
    }
  }
  return (
    <section className="pr-block">
      <div className="pr-between">
        <h2>{review ? "确认本次生图" : "创作内容"}</h2>
        <span className="pr-badge">
          <Monitor size={15} />
          {options?.binding ?? "桌面队列"}
        </span>
      </div>
      {!review && (
        <div className="pr-row">
          {(["manual", "auto"] as const).map((value) => (
            <button
              key={value}
              type="button"
              className="ma-secondary"
              aria-pressed={mode === value}
              disabled={busy}
              onClick={() => changeMode(value)}
            >
              {modes[value]}
            </button>
          ))}
        </div>
      )}
      {options && !writable && <p className="pr-tip">当前账号为只读，可查看已有任务。</p>}
      {review ? (
        <div className="pr-stack">
          <p className="di-preview">{review.prompt}</p>
          <div className="pr-frames">
            {review.references.map((p, index) => (
              <Preview
                picture={p}
                key={`${index}-${p.resource_id}`}
                alt={`参考图 ${index + 1} · ${p.name}`}
              />
            ))}
          </div>
          <p className="pr-tip">
            {review.mode === "auto" ? (
              <>
                确认后，Worker 将通过 image-use 把以上提示词和 {review.references.length} 张参考图自动发送到
                ChatGPT，使用设备上已登录账号的额度，并将生成结果回传到当前任务。提交后无法撤回已发送的内容。
              </>
            ) : (
              <>
                将提示词和 {review.references.length} 张参考图发送到 {review.binding}。请在 Media Desktop
                核对目标浏览器和账号，亲自在 ChatGPT 网页提交、保存，再选图交付。网页可能使用你的额度。
              </>
            )}
          </p>
        </div>
      ) : options ? (
        <div className="pr-stack">
          {mode === "auto" && (
            <p className="pr-tip">
              预览后仍需确认。确认后，Worker 会自动向 ChatGPT 提交内容并回传图片，可能消耗账号额度。
            </p>
          )}
          <label>
            提示词
            <textarea
              rows={6}
              placeholder="例如，把图 1 中的蓝色陶杯放在原木桌上，使用柔和的侧光。"
              disabled={!writable || busy}
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                onDirtyChange(!!e.target.value || !!selected.length);
              }}
            />
            <small>{count} / 7500 字</small>
          </label>
          <div className="pr-between">
            <strong>参考图 · {selected.length} / 4</strong>
            <small>留空即可文生图</small>
          </div>
          <div className="di-picker">
            <label>
              我的图片
              <select
                disabled={!writable || busy || selected.length >= 4}
                value={refID}
                onChange={(e) => selectRef(e.target.value)}
              >
                <option value="">选择已登记的 PNG 或 JPEG</option>
                {options.items.map((p) => (
                  <option key={p.resource_id} value={p.resource_id}>
                    {p.evidence_kind === "user_selection"
                      ? "本人选图 · "
                      : p.evidence_kind === "worker_generated"
                        ? "自动生成 · "
                        : ""}
                    {p.name} · {p.width} × {p.height} · {p.resource_id.slice(0, 8)}
                  </option>
                ))}
              </select>
            </label>
            <button
              type="button"
              className="ma-secondary"
              disabled={!writable || busy || !refID || selected.length >= 4}
              onClick={() => {
                const p = options.items.find((i) => i.resource_id === refID);
                if (p) update([...selected, p]);
                selectRef("");
              }}
            >
              <ImagePlus />
              添加
            </button>
          </div>
          {options.next_after && (
            <button
              type="button"
              className="ma-flat"
              disabled={busy}
              onClick={() => setNext(options.next_after ?? "")}
            >
              继续加载图片
            </button>
          )}
          {selected.map((p, i) => (
            <div key={`${p.resource_id}-${i}`} className="di-selected">
              <div>
                <strong>
                  图 {i + 1} · {p.name}
                </strong>
                <small>{p.resource_id}</small>
              </div>
              <button
                type="button"
                className="ma-flat"
                aria-label={`上移图 ${i + 1}`}
                disabled={busy || !i}
                onClick={() => move(i, -1)}
              >
                <ArrowUp />
              </button>
              <button
                type="button"
                className="ma-flat"
                aria-label={`下移图 ${i + 1}`}
                disabled={busy || i === selected.length - 1}
                onClick={() => move(i, 1)}
              >
                <ArrowDown />
              </button>
              <button
                type="button"
                className="ma-flat"
                aria-label={`移除图 ${i + 1}`}
                disabled={busy}
                onClick={() => update(selected.filter((_, idx) => i !== idx))}
              >
                <X />
              </button>
            </div>
          ))}
          <small>按图号描述图片用途。下一步可预览所选图片。仅列出与生图能力使用相同资源声明的图片。</small>
        </div>
      ) : busy ? (
        <p>正在读取生图方式…</p>
      ) : null}
      {error && (
        <p role="alert" className="pr-error">
          {error}
        </p>
      )}
      <div className="pr-row">
        {review && (
          <button
            type="button"
            className="ma-secondary"
            disabled={busy}
            onClick={() => {
              setReview(undefined);
              setError("");
            }}
          >
            返回修改
          </button>
        )}
        {writable && (
          <button
            type="button"
            className="ma-primary"
            disabled={busy || count > 7500 || !text.trim()}
            onClick={proceed}
          >
            {review ? (review.mode === "auto" ? "确认发送并自动生成" : "确认并提交任务") : "预览与核对"}
            <ChevronRight />
          </button>
        )}
        {!options && !busy && (
          <button type="button" className="ma-secondary" onClick={() => reload((n) => n + 1)}>
            重新连接
          </button>
        )}
      </div>
    </section>
  );
}

function Result({ api, id, readOnly }: Props) {
  const [job, setJob] = useState<Job>();
  const [error, setError] = useState("");
  const [refresh, reload] = useState(0);
  const [busy, wait] = useState(false);
  const [cancelError, setCancelError] = useState("");
  // biome-ignore lint/correctness/useExhaustiveDependencies: refresh reissues the read even when the cursor or job is unchanged.
  useEffect(() => {
    if (!validId(id)) {
      setError("无效的任务编号。");
      return;
    }
    if (busy) return;
    const ctl = new AbortController();
    let timer: number | undefined;
    const update = async () => {
      try {
        const j = await api.app<Job>(`${base}/jobs/${id}`, "GET", undefined, ctl.signal);
        setJob(j);
        setError("");
        if (["waiting", "running"].includes(j.status)) timer = window.setTimeout(update, 4000);
      } catch (e) {
        if (!ctl.signal.aborted) setError(explain(e));
      }
    };
    void update();
    return () => {
      ctl.abort();
      window.clearTimeout(timer);
    };
  }, [api, id, busy, refresh]);
  async function cancel() {
    if (
      !validId(id) ||
      busy ||
      readOnly ||
      !window.confirm("确定取消这个任务？已经在网页提交的生成不会被撤回。")
    )
      return;
    wait(true);
    try {
      setJob(await api.app<Job>(`${base}/jobs/${id}/cancel`, "POST", { confirmed: true }));
    } catch (e) {
      setCancelError(explain(e));
    } finally {
      wait(false);
    }
  }
  return (
    <section className="pr-block">
      <div className="pr-between">
        <h2>{job ? states[job.status] : "任务查询"}</h2>
        <button type="button" className="ma-secondary" onClick={() => reload((n) => n + 1)}>
          <RefreshCw />
          刷新状态
        </button>
      </div>
      <small>
        {job && `${modes[job.mode]} · `}任务 ID　{id}
      </small>
      {cancelError && job && ["waiting", "running", "paused"].includes(job.status) && (
        <p role="alert" className="pr-error">
          {cancelError}
        </p>
      )}
      {error && (
        <p role="alert" className="pr-error">
          {error}
        </p>
      )}
      {job && (
        <>
          {(job.status === "waiting" || job.status === "running") && (
            <p className="pr-tip">
              {job.mode === "auto"
                ? "Worker 接单后会自动生成并回传图片。此页会自动刷新，请勿重复提交。"
                : "请在 Media Desktop 启用接单，核对浏览器后由本人完成网页创作。此页会自动刷新。"}
            </p>
          )}
          {job.status === "paused" && (
            <p className="pr-tip">任务已暂停。请在桌面核对原操作，避免重复发送。</p>
          )}
          {job.result &&
            job.result.evidence_kind === (job.mode === "auto" ? "worker_generated" : "user_selection") && (
              <>
                <Preview picture={job.result} alt={job.mode === "auto" ? "自动生成" : "本人选图"} />
                {job.mode === "auto" ? (
                  <p>Worker 已自动回传这张图片。请核对结果后再关联资产。</p>
                ) : (
                  <p>工作流已接收你选定的图片。此记录只确认选图，无法证明图片由哪个网站或模型生成。</p>
                )}
                <div className="pr-row">
                  <a href={`#workflows/resources/${job.result.resource_id}`}>
                    查看资源来源
                    <ChevronRight />
                  </a>
                  <a href="#assets">
                    前往资产库
                    <ChevronRight />
                  </a>
                </div>
                <small>入库时，在同一声明的资产里选择“关联生成结果”，按上方资源 ID 核对。</small>
              </>
            )}
          {job.images.map((ref, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: repeated references have distinct immutable job input positions.
            <a key={`${ref}-${i}`} href={`#workflows/resources/${ref}`}>
              图 {i + 1} · {ref}
            </a>
          ))}
          {!readOnly && !job.read_only && ["waiting", "running", "paused"].includes(job.status) && (
            <div>
              <button className="ma-secondary" type="button" disabled={busy} onClick={cancel}>
                取消任务
              </button>
            </div>
          )}
        </>
      )}
    </section>
  );
}

export default function DesktopImages(props: Props) {
  return (
    <main className="pr-main di-main">
      <header className="pr-title">
        <div>
          <h1>桌面生图</h1>
          <p>默认由你在 ChatGPT 网页创作并选图，也可单次授权 Worker 自动生成。</p>
        </div>
        {props.id && (
          <a href="#desktop-images">
            <CircleCheck />
            返回创作
          </a>
        )}
      </header>
      <div className="di-grid">
        {props.id ? <Result {...props} /> : <Compose {...props} />}
        <History api={props.api} />
      </div>
    </main>
  );
}
