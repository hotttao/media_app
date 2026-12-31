import { History, ImagePlus, Link2, Waypoints } from "lucide-react";
import { useEffect, useState } from "react";
import { AssetArt } from "./AssetArt";
import type { Catalog } from "./api";
import "./discovery.css";

const labels: Record<string, string> = {
  main: "主图",
  packaging: "包装图",
  closeup: "特写",
  reference: "参考图",
};
type Use = {
  resource_id: string;
  role: string;
  ordinal: number;
  current: boolean;
  revision: number;
  job_id?: string;
};
type Output = {
  resource_id: string;
  name: string;
  width: number;
  height: number;
  job_id?: string;
  evidence_kind?: string;
};
type Edge = {
  job_id: string;
  node_key: string;
  input_port: string;
  output_port: string;
  input_resource_id: string;
  output_resource_id: string;
};
type Trace = { resources: Output[]; edges: Edge[]; truncated: boolean };
type Preview = { mime_type: string; data_base64: string };
type Lookup = { api: Catalog; assetId: string; resourceId: string };
function usePreview({ api, assetId, resourceId }: Lookup) {
  const [state, set] = useState({ id: "", url: "" });
  useEffect(() => {
    let active = true;
    if (resourceId)
      api
        .call<Preview>("preview_asset_resource", { asset_id: assetId, resource_id: resourceId })
        .then((data) => {
          if (active) set({ id: resourceId, url: `data:${data.mime_type};base64,${data.data_base64}` });
        })
        .catch(() => {
          if (active) set({ id: resourceId, url: "" });
        });
    return () => {
      active = false;
    };
  }, [api, assetId, resourceId]);
  return state.id === resourceId ? state.url : undefined;
}
export function AssetCover(props: Lookup) {
  const url = usePreview(props);
  return url ? <img className="ma-cover" src={url} alt="" /> : <AssetArt id={props.assetId} />;
}
function readData(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.onerror = () => reject(new Error("invalid_image"));
    reader.readAsDataURL(file);
  });
}

export function AssetResources({
  api,
  assetId,
  revision,
  writable,
  onSave,
  setBusy,
  problem,
}: {
  api: Catalog;
  assetId: string;
  revision: number;
  writable: boolean;
  onSave: (n: number) => void;
  setBusy: (v: boolean) => void;
  problem: (e: unknown) => string;
}) {
  const [items, setItems] = useState<Use[]>([]);
  const [selected, select] = useState(0);
  const [history, toggle] = useState(false);
  const [tab, switchTab] = useState("");
  const [role, setRole] = useState("main");
  const [ordinal, position] = useState(0);
  const [error, fail] = useState("");
  const [notice, tell] = useState("");
  const [outputs, setOutputs] = useState<Output[]>([]);
  const [resource, choose] = useState("");
  const [file, setFile] = useState<File>();
  const [trace, showTrace] = useState<Trace>();
  const [loading, wait] = useState(true);
  const visible = items.filter((r) => r.current || history);
  const current =
    visible.find((r) => r.revision === selected) ??
    visible.find((r) => r.current && r.role === "main") ??
    visible[0];
  const resourceId = current?.resource_id ?? "";
  const url = usePreview({ api, assetId, resourceId });
  const replacing = items.some((r) => r.current && r.role === role && r.ordinal === ordinal);
  // biome-ignore lint/correctness/useExhaustiveDependencies: each admitted revision invalidates the server gallery
  useEffect(() => {
    let active = true;
    wait(true);
    api
      .list<Use>("list_asset_resources", { asset_id: assetId, history: true })
      .then((rows) => {
        if (active) setItems(rows);
      })
      .catch((e) => {
        if (active) fail(problem(e));
      })
      .finally(() => {
        if (active) wait(false);
      });
    return () => {
      active = false;
    };
  }, [api, assetId, revision, problem]);
  useEffect(() => {
    if (tab !== "admit") return;
    let active = true;
    api
      .list<Output>("list_asset_outputs", { asset_id: assetId })
      .then((rows) => {
        if (active) setOutputs(rows);
      })
      .catch((e) => {
        if (active) fail(problem(e));
      });
    return () => {
      active = false;
    };
  }, [api, assetId, tab, problem]);
  function open(kind: string) {
    fail("");
    tell("");
    switchTab(tab === kind ? "" : kind);
    setRole(kind === "admit" ? "closeup" : "main");
    position(0);
    setFile(undefined);
    choose("");
  }
  async function save() {
    if (!writable) return;
    fail("");
    tell("");
    if (replacing && !window.confirm("确认替换这张图片？旧图将保留在版本记录中。")) return;
    setBusy(true);
    try {
      const target = { asset_id: assetId, role, ordinal, expected_revision: revision };
      let result: Use;
      if (tab === "upload") {
        if (!file || file.size > 1048576) throw new Error("invalid_image");
        result = await api.call<Use>(
          "upload_asset_image",
          { ...target, mime_type: file.type, data_base64: await readData(file) },
          true,
        );
      } else {
        result = await api.call<Use>(
          "admit_asset_resource",
          { ...target, resource_id: resource.trim() },
          true,
        );
      }
      select(result.revision);
      showTrace(undefined);
      switchTab("");
      setFile(undefined);
      onSave(result.revision);
      tell(`已入库 · 修订 ${result.revision}`);
    } catch (e) {
      fail(problem(e));
    } finally {
      setBusy(false);
    }
  }
  async function traceFrom(direction: string) {
    setBusy(true);
    fail("");
    showTrace(undefined);
    try {
      showTrace(
        await api.call<Trace>("trace_asset_resource", {
          asset_id: assetId,
          resource_id: resourceId,
          direction,
        }),
      );
    } catch (e) {
      fail(problem(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="ma-resources">
      <div className="ma-row">
        <strong>图片与来源</strong>
        {writable && (
          <>
            <button type="button" className="ma-secondary" onClick={() => open("upload")}>
              <ImagePlus />
              上传图片
            </button>
            <button type="button" className="ma-secondary" onClick={() => open("admit")}>
              <Link2 />
              关联生成结果
            </button>
          </>
        )}
      </div>
      {tab && writable && (
        <div className="ma-block">
          <div className="ma-row">
            <label className="ma-field">
              用途
              <select
                value={role}
                onChange={(e) => {
                  setRole(e.target.value);
                  position(0);
                }}
              >
                {Object.entries(labels).map(([key, v]) => (
                  <option key={key} value={key}>
                    {v}
                  </option>
                ))}
              </select>
            </label>
            {role !== "main" && (
              <label className="ma-field">
                序号
                <input
                  type="number"
                  value={ordinal}
                  min={0}
                  max={99}
                  onChange={(e) => position(Number(e.target.value))}
                />
              </label>
            )}
          </div>
          {tab === "upload" ? (
            <label className="ma-field">
              本机图片 · PNG、JPEG 或 GIF，最大 1 MiB
              <input
                type="file"
                accept="image/png,image/jpeg,image/gif"
                onChange={(e) => setFile(e.target.files?.[0])}
              />
            </label>
          ) : (
            <>
              <label className="ma-field">
                同声明生成结果
                <select value={resource} onChange={(e) => choose(e.target.value)}>
                  <option value="">选择生成结果，或在下方输入资源 ID</option>
                  {outputs.map((r) => (
                    <option key={r.resource_id} value={r.resource_id}>
                      {r.evidence_kind === "user_selection"
                        ? "本人选图 · "
                        : r.evidence_kind === "worker_generated"
                          ? "自动生成 · "
                          : ""}
                      {r.name} · {r.width} × {r.height} · {r.resource_id.slice(0, 8)}
                    </option>
                  ))}
                </select>
              </label>
              <label className="ma-field">
                生成资源 ID
                <input value={resource} onChange={(e) => choose(e.target.value.trim())} />
              </label>
            </>
          )}
          <button
            type="button"
            className="ma-primary"
            onClick={save}
            disabled={loading || (tab === "upload" ? !file : !resource)}
          >
            {replacing ? "替换并保留旧图" : "确认入库"}
          </button>
        </div>
      )}
      {error && (
        <p role="alert" className="ma-alert">
          {error}
        </p>
      )}
      {notice && <p className="ma-hint">{notice}</p>}
      {current ? (
        <>
          <div className="ma-row">
            <label className="ma-field">
              查看图片
              <select
                value={current.revision}
                onChange={(e) => {
                  select(Number(e.target.value));
                  showTrace(undefined);
                }}
              >
                {visible.map((r) => (
                  <option key={r.revision} value={r.revision}>
                    {labels[r.role]} {r.ordinal || ""} · 修订 {r.revision} · {r.current ? "当前" : "历史"}
                  </option>
                ))}
              </select>
            </label>
            <label className="ma-choice">
              <input
                type="checkbox"
                checked={history}
                onChange={(e) => {
                  toggle(e.target.checked);
                  showTrace(undefined);
                }}
              />
              <History />
              显示历史
            </label>
          </div>
          {url ? (
            <img className="ma-preview" src={url} alt={`${labels[current.role]}预览`} />
          ) : (
            <p className="ma-hint">
              {url === undefined ? "正在读取预览…" : "暂时无法读取预览，请检查资源权限。"}
            </p>
          )}
          <p className="ma-hint">资源 ID　{resourceId}</p>
          {current.job_id && <p className="ma-hint">任务 ID　{current.job_id}</p>}
          <div className="ma-row">
            <button type="button" className="ma-flat" onClick={() => traceFrom("upstream")}>
              <Waypoints />
              追溯来源
            </button>
            <button type="button" className="ma-flat" onClick={() => traceFrom("downstream")}>
              查看下游
            </button>
          </div>
          {trace && (
            <div className="ma-block">
              {trace.resources
                .filter((r) => r.evidence_kind === "user_selection" || r.evidence_kind === "worker_generated")
                .map((r) => (
                  <p key={r.resource_id}>
                    {r.evidence_kind === "user_selection" ? "本人选图" : "自动生成"} · 任务 {r.job_id} · 资源{" "}
                    {r.resource_id}
                  </p>
                ))}
              {!trace.edges.length && <p>没有可见的输入输出关联边。</p>}
              {trace.edges.map((edge) => (
                <div className="ma-path" key={[edge.job_id, edge.node_key, edge.input_port].join("/")}>
                  <strong>{edge.node_key}</strong> · 任务 {edge.job_id}
                  <p>
                    输入 {edge.input_port}　{edge.input_resource_id}
                  </p>
                  <p>
                    输出 {edge.output_port}　{edge.output_resource_id}
                  </p>
                </div>
              ))}
              {trace.truncated && <p>仅展示部分关联，请缩小查询范围。</p>}
            </div>
          )}
        </>
      ) : (
        <p className="ma-hint">{loading ? "正在读取图片…" : "暂未关联图片。"}</p>
      )}
    </div>
  );
}
