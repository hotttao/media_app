import { ArrowRight, Check, Clapperboard, Download, Film, Plus, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import type { Summary } from "../../AssetEditor";
import type { Catalog } from "../../api";
import { type Group, type Release, ShotCandidates, matchesAsset } from "./ShotCandidates";
import { type Actions, type Details, type Project, type Shot, message, useList } from "./model";
const effects: Record<string, string> = {
  "": "按字幕选择",
  "builtin.copy": "原图",
  "builtin.crop": "中心特写",
  "builtin.grayscale": "黑白",
  "builtin.flip": "水平翻转",
  release: "已发布工作流",
};
const row = () => ({ id: crypto.randomUUID(), asset_id: "", caption: "", seconds: 3, mode: "" });
export function ProductionForm({ api, locked, send }: Actions) {
  const assets = useList<Summary>(api, "list_assets");
  const groups = useList<Group>(api, "list_scope_rules");
  const releases = useList<Release>(api, "list_asset_releases");
  const [shots, set] = useState([row()]);
  return (
    <form
      className="pr-stack"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        void send("plan_production", {
          name: f.get("name"),
          brief: f.get("brief"),
          shots: shots.map(({ asset_id, caption, seconds, mode }) => ({
            asset_id,
            caption,
            seconds,
            ...(mode.startsWith("v:") ? { version_id: mode.slice(2) } : { capability: mode }),
          })),
        });
      }}
    >
      <fieldset className="pr-block" disabled={locked}>
        <label>
          短片名称
          <input name="name" required maxLength={64} placeholder="如 夏日气泡水" />
        </label>
        <label>
          创意简报
          <textarea
            name="brief"
            rows={3}
            required
            placeholder="用句号分隔各镜头。如 青柠特写。气泡在杯中升起。"
          />
        </label>
        <p>
          本地分镜按句拆解。字幕留空时沿用对应句子，包含“特写”或“黑白”会选择对应处理。批准后输出静音 MP4。
        </p>
      </fieldset>
      {(assets.error || releases.error || groups.error) && (
        <p className="pr-error">{assets.error || releases.error || groups.error}</p>
      )}
      {shots.map((x, i) => {
        const asset = assets.rows.find((a) => a.asset_id === x.asset_id);
        const update = (patch: Partial<typeof x>) =>
          set(shots.map((v) => (v === x ? { ...v, ...patch } : v)));
        return (
          <fieldset key={x.id} className="pr-block" disabled={locked}>
            <div className="pr-between">
              <h2>镜头 {i + 1}</h2>
              <button
                type="button"
                className="ma-icon"
                aria-label="移除镜头"
                disabled={shots.length === 1}
                onClick={() => set(shots.filter((v) => v !== x))}
              >
                <Trash2 />
              </button>
            </div>
            <div className="pr-fields">
              <label>
                镜头资产
                <select
                  required
                  value={x.asset_id}
                  onChange={(e) =>
                    update({ asset_id: e.target.value, mode: x.mode.startsWith("v:") ? "" : x.mode })
                  }
                >
                  <option value="">选择已上传主图的资产</option>
                  {assets.rows
                    .filter((x) => x.cover_id)
                    .map((v) => (
                      <option key={v.asset_id} value={v.asset_id}>
                        {v.name}
                      </option>
                    ))}
                </select>
              </label>
              <label>
                画面处理
                <select value={x.mode} onChange={(e) => update({ mode: e.target.value })}>
                  {Object.entries(effects)
                    .filter(([v]) => v !== "release")
                    .map(([v, t]) => (
                      <option key={v} value={v}>
                        {t}
                      </option>
                    ))}
                  {releases.rows
                    .filter((r) => matchesAsset(r, asset))
                    .map((r) => (
                      <option key={r.version_id} value={`v:${r.version_id}`}>
                        {r.name} · 修订 {r.revision}
                      </option>
                    ))}
                </select>
              </label>
              <label>
                时长（秒）
                <select value={x.seconds} onChange={(e) => update({ seconds: Number(e.target.value) })}>
                  {[1, 2, 3, 4, 5].map((n) => (
                    <option key={n}>{n}</option>
                  ))}
                </select>
              </label>
            </div>
            {asset && (
              <ShotCandidates
                key={asset.asset_id}
                api={api}
                asset={asset}
                groups={groups.rows}
                releases={releases.rows}
                mode={x.mode}
                choose={(mode) => update({ mode })}
              />
            )}
            <label>
              字幕
              <input
                maxLength={40}
                value={x.caption}
                placeholder="留空时从简报提取"
                onChange={(e) => update({ caption: e.target.value })}
              />
            </label>
          </fieldset>
        );
      })}
      <div className="pr-row">
        <button
          type="button"
          className="ma-secondary"
          disabled={locked || shots.length >= 6}
          onClick={() => set([...shots, row()])}
        >
          <Plus />
          添加镜头
        </button>
        <button type="submit" className="ma-primary" disabled={locked}>
          <Clapperboard />
          生成分镜草稿
        </button>
      </div>
    </form>
  );
}
type Media = { mime_type: string; content_base64: string };
function useResource(api: Catalog, p: Project, id: string) {
  const [src, setSrc] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    let url = "";
    api
      .call<Media>("preview_project_resource", {
        project_id: p.project_id,
        revision: p.revision,
        resource_id: id,
      })
      .then((r) => {
        if (!active) return;
        const bytes = Uint8Array.from(atob(r.content_base64), (c) => c.charCodeAt(0));
        url = URL.createObjectURL(new Blob([bytes], { type: r.mime_type }));
        setSrc(url);
      })
      .catch((e) => {
        if (active) setError(message(e));
      });
    return () => {
      active = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [api, p.project_id, p.revision, id]);
  return { src, error };
}
function Frame({ api, item, shot, index, send, locked, readOnly }: Details & { shot: Shot; index: number }) {
  const { src, error } = useResource(api, item, shot.output || shot.source);
  const [editing, edit] = useState(false);
  const [applied, apply] = useState("");
  const [issue, setIssue] = useState("");
  const [busy, saving] = useState(false);
  const mutable = !readOnly && ["review", "draft", "failed"].includes(item.status);
  async function admit() {
    setIssue("");
    saving(true);
    try {
      const asset = await api.call<{ revision: number; cover_id?: string }>("get_asset", {
        asset_id: shot.asset_id,
      });
      if (
        asset.revision !== shot.asset_revision &&
        !window.confirm(
          `资产已由修订 ${shot.asset_revision} 更新到 ${asset.revision}。确认将旧分镜的结果存入当前资产的特写位 ${index + 1}？`,
        )
      )
        return;
      const link = await api.call<{ revision: number }>(
        "admit_asset_resource",
        {
          asset_id: shot.asset_id,
          resource_id: shot.output,
          expected_revision: asset.revision,
          role: "closeup",
          ordinal: index,
        },
        true,
      );
      apply(`已入库 · 资产修订 ${link.revision}`);
    } catch (e) {
      setIssue(message(e));
    } finally {
      saving(false);
    }
  }
  return (
    <article className="pr-frame">
      <div className="pr-image">
        {src ? <img alt={shot.name} src={src} /> : <span>{error || "载入中…"}</span>}
        <span>{String(index + 1).padStart(2, "0")}</span>
      </div>
      <div className="pr-info">
        <div className="pr-between">
          <strong>{shot.name}</strong>
          <small>{shot.seconds} 秒</small>
        </div>
        <p>{shot.caption}</p>
        <small>
          {effects[shot.capability]} · 资产修订 {shot.asset_revision}
        </small>
        <details>
          <summary>查看镜头来源</summary>
          <small>原图 {shot.source}</small>
          {shot.version_id && <small>发布 {shot.version_id}</small>}
          {shot.job_id && <small>任务 {shot.job_id}</small>}
          {shot.output && <small>输出 {shot.output}</small>}
        </details>
        {mutable && !editing && (
          <button type="button" className="ma-secondary" disabled={locked} onClick={() => edit(true)}>
            {item.status === "draft" ? "修改分镜" : "返工此镜头"}
          </button>
        )}
        {editing && (
          <form
            className="pr-stack"
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              void send("review_production", {
                project_id: item.project_id,
                expected_revision: item.revision,
                action: "rework",
                confirm: true,
                shot: index + 1,
                caption: f.get("caption"),
                capability: f.get("capability"),
              });
            }}
          >
            <label>
              新字幕
              <input name="caption" required maxLength={40} defaultValue={shot.caption} />
            </label>
            <label>
              处理方式
              <select name="capability">
                <option value="">保留原流程</option>
                {Object.entries(effects)
                  .filter(([k]) => k.startsWith("builtin"))
                  .map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
              </select>
            </label>
            <div className="pr-row">
              <button className="ma-primary" type="submit" disabled={locked}>
                保存分镜
              </button>
              <button className="ma-secondary" type="button" onClick={() => edit(false)}>
                取消
              </button>
            </div>
          </form>
        )}
        {shot.output && !readOnly && item.status === "delivered" && !applied && (
          <button className="ma-secondary" type="button" disabled={busy} onClick={admit}>
            存为特写
          </button>
        )}
        {(applied || issue) && <output>{applied || issue}</output>}
      </div>
    </article>
  );
}
type Trace = {
  edges: {
    job_id: string;
    node_key: string;
    input_port: string;
    input_resource_id: string;
    output_resource_id: string;
  }[];
  truncated: boolean;
};
function FilmPreview({ item, api, id }: { item: Project; api: Catalog; id: string }) {
  const { src, error } = useResource(api, item, id);
  const [trace, setTrace] = useState<Trace>();
  const [issue, setIssue] = useState("");
  async function check() {
    try {
      setTrace(
        await api.call<Trace>("preview_project_resource", {
          project_id: item.project_id,
          revision: item.revision,
          resource_id: id,
          trace: true,
        }),
      );
    } catch (e) {
      setIssue(message(e));
    }
  }
  return (
    <div className="pr-block pr-film">
      {src ? (
        <video src={src} controls muted playsInline aria-label="短片预览" />
      ) : (
        <p>{error || "正在读取成片…"}</p>
      )}
      <div className="pr-stack">
        <h2>成片预览</h2>
        <p>竖屏 · 540 × 960 · 静音</p>
        <div className="pr-row">
          {src && (
            <a className="ma-secondary" href={src} download={`${item.name}.mp4`}>
              <Download />
              下载 MP4
            </a>
          )}
          <button className="ma-secondary" type="button" onClick={check}>
            追溯成片来源
          </button>
        </div>
        <small>装配任务 {item.assembly_job_id}</small>
        {issue && <p>{issue}</p>}
        {trace && (
          <div className="pr-lineage">
            {trace.edges.map((e) => (
              <div key={e.job_id + e.node_key + e.input_port}>
                <strong>
                  {e.node_key} · {e.input_port}
                </strong>
                <small>
                  {e.input_resource_id} <ArrowRight /> {e.output_resource_id}
                </small>
              </div>
            ))}
            {trace.truncated && <p>部分来源已截断。</p>}
          </div>
        )}
      </div>
    </div>
  );
}
export function ProductionView(props: Details) {
  const { item, send, locked, readOnly } = props;
  const shots = item.shots ?? [];
  const review = (action: string) =>
    send("review_production", {
      project_id: item.project_id,
      expected_revision: item.revision,
      action,
      confirm: true,
    });
  return (
    <div className="pr-stack">
      {item.video_id && <FilmPreview item={item} api={props.api} id={item.video_id} />}
      <div className="pr-block">
        <h2>
          {shots.length} 个镜头 · {shots.reduce((n, x) => n + x.seconds, 0)} 秒
        </h2>
        <p>{item.brief}</p>
        <details>
          <summary>查看六个角色的分工</summary>
          {item.roles?.map((r) => (
            <p key={r.name}>
              <b>{r.name}</b>　{r.note}
            </p>
          ))}
        </details>
      </div>
      <div className="pr-frames">
        {shots.map((shot, index) => (
          <Frame {...props} shot={shot} key={`${shot.source}-${String(index)}`} index={index} />
        ))}
      </div>
      {!readOnly && item.status !== "delivered" && item.status !== "cancelled" && (
        <div className="pr-block">
          {item.status === "draft" && (
            <p>批准后将按上方分镜发布所需节点并提交任务。自选的已发布工作流可能使用外部设备或产生费用。</p>
          )}
          <div className="pr-row">
            {item.status === "draft" && (
              <button
                type="button"
                className="ma-primary"
                disabled={locked}
                onClick={() => review("approve")}
              >
                <Film />
                批准并制作
              </button>
            )}
            {item.status === "review" && (
              <button type="button" className="ma-primary" disabled={locked} onClick={() => review("accept")}>
                <Check />
                验收成片
              </button>
            )}
            {item.status === "failed" && (
              <button type="button" className="ma-primary" disabled={locked} onClick={() => review("retry")}>
                重试制作
              </button>
            )}
            {item.status !== "cancelling" && (
              <button
                type="button"
                className="ma-secondary"
                disabled={locked}
                onClick={() => {
                  if (window.confirm("确认取消此项目？已完成的任务和历史记录会保留。")) void review("cancel");
                }}
              >
                取消项目
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
