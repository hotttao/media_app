import { ChevronLeft, ChevronRight, CircleAlert, Plus, RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import type { Catalog } from "../../api";
import { ProductionForm, ProductionView } from "./Production";
import { AdmissionForm, AdmissionView, ResearchForm, ResearchView } from "./Research";
import { type Kind, type Project, type Summary, message, reasons, status } from "./model";

type Props = { kind: Kind; title: string; id?: string; api: Catalog; readOnly: boolean };
const createTitle = { production: "新建短片", research: "新建研究", admission: "登记类型" };
const description = {
  production: "选择带主图的资产，确认分镜后制作带字幕的竖屏短片。",
  research: "按获准样本提炼人物特征，核对证据并选择入库字段。",
  admission: "登记 Protobuf 资源类型，确认工作流服务返回的字段和声明 ID。",
};
export function Projects({ kind, title, id, api, readOnly }: Props) {
  const [items, setItems] = useState<Summary[]>([]);
  const [item, setItem] = useState<Project>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [lookup, setLookup] = useState({ revision: 0 });
  const { revision } = lookup;
  const setRevision = (revision: number) => setLookup({ revision });
  const creating = id === "new";
  const pending = !!item && ["processing", "approved", "registering", "cancelling"].includes(item.status);
  useEffect(() => {
    if (creating) return;
    let alive = true;
    let timer: number | undefined;
    async function update() {
      try {
        if (id) {
          const p = await api.call<Project>("get_project", { project_id: id, revision: lookup.revision });
          if (!alive) return;
          if (p.kind !== kind) throw Error("not_found");
          setItem(p);
          if (!lookup.revision && ["approved", "processing", "registering", "cancelling"].includes(p.status))
            timer = window.setTimeout(update, 1100);
        } else {
          const list = await api.list<Summary>("list_projects", { kind });
          if (alive) setItems(list);
        }
      } catch (e) {
        if (alive) setError(message(e));
      } finally {
        if (alive) setLoading(false);
      }
    }
    if (!busy) void update();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [api, kind, id, creating, busy, lookup]);
  const send = async (tool: string, input: object) => {
    if (readOnly || busy || revision) return;
    setBusy(true);
    setError("");
    try {
      const result = await api.call<Project>(tool, input, true);
      if (creating) location.hash = `${kind}/${result.project_id}`;
      else setItem(result);
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  };
  const props = { api, send, locked: busy, readOnly: readOnly || !!revision };
  const Form = { production: ProductionForm, research: ResearchForm, admission: AdmissionForm }[kind];
  const View = { production: ProductionView, research: ResearchView, admission: AdmissionView }[kind];
  return (
    <main className="pr-main">
      <header className="pr-title">
        <div>
          {id && (
            <a href={`#${kind}`}>
              <ChevronLeft />
              {title}
            </a>
          )}
          <h1>{creating ? createTitle[kind] : id ? (item?.name ?? "加载中…") : title}</h1>
          {!id && <p>{description[kind]}</p>}
        </div>
        <div className="pr-row">
          {item && (
            <>
              <span className="pr-badge">
                {status[item.status]} · 修订 {item.revision}
              </span>
              {item.revision > 1 && (
                <button
                  type="button"
                  className="ma-secondary"
                  onClick={() => {
                    setLoading(true);
                    setRevision(item.revision - 1);
                  }}
                >
                  上一修订
                </button>
              )}
              {!!revision && (
                <button
                  type="button"
                  className="ma-secondary"
                  onClick={() => {
                    setLoading(true);
                    setRevision(0);
                  }}
                >
                  返回最新
                </button>
              )}
            </>
          )}
          {!creating && (
            <button
              type="button"
              className="ma-secondary"
              disabled={busy}
              aria-label="刷新项目"
              onClick={() => {
                setLookup({ revision });
                setError("");
              }}
            >
              <RefreshCw />
            </button>
          )}
          {!id && !readOnly && (
            <button
              className="ma-primary"
              type="button"
              onClick={() => {
                location.hash = `${kind}/new`;
              }}
            >
              <Plus />
              {createTitle[kind]}
            </button>
          )}
        </div>
      </header>
      {error && (
        <p role="alert" className="pr-error">
          <CircleAlert />
          {error}
        </p>
      )}
      {creating ? (
        readOnly ? (
          <p>只读账户无法创建项目。</p>
        ) : (
          <Form {...props} />
        )
      ) : loading ? (
        <p>正在读取…</p>
      ) : !id ? (
        <div className="pr-list">
          {items.length === 0 && !error && <p className="pr-block">暂无记录。</p>}
          {items.map((x) => (
            <a className="pr-list-row" key={x.project_id} href={`#${kind}/${x.project_id}`}>
              <span>
                <strong>{x.name}</strong>
                <small>
                  修订 {x.revision} · {new Date(x.updated_at).toLocaleString("zh-CN")}
                </small>
              </span>
              <span className="pr-badge">{status[x.status]}</span>
              <ChevronRight />
            </a>
          ))}
        </div>
      ) : (
        item && (
          <>
            {revision > 0 && <p className="pr-tip">历史修订，只读查看。</p>}
            {pending && !revision && (
              <output className="pr-tip">处理中，页面将自动更新。离开页面后任务仍会继续。</output>
            )}
            {item.error && <p className="pr-error">{reasons[item.error] ?? item.error}</p>}
            <View {...props} item={item} key={item.revision} />
          </>
        )
      )}
    </main>
  );
}
