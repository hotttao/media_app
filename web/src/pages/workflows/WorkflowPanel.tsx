import { PanelError, ServicePanel, type Target } from "@media-infra/panel-sdk";
import { ChevronLeft, Copy, Maximize2, Minimize2, Send, Workflow } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Catalog } from "../../api";
import { readDraft, service, workflowOptions } from "./adapter";
import { type Destination, type Draft, type Reference, reference, workflowHash } from "./model";
import "./workflows.css";

type Props = {
  api: Catalog;
  readOnly: boolean;
  target: Destination | undefined;
  fromChat: boolean;
  onClose: () => void;
  onNavigate: (next: Target) => void;
  onSaved: (ref: Reference) => void;
  onDirtyChange: (dirty: boolean) => void;
  handoff: (ref: Reference) => void;
};

export function failureMessage(error: unknown) {
  if (error instanceof PanelError && error.kind === "rejected") return "已删除或无权访问";
  return "暂时无法读取工作流，请稍后重试。";
}

function ReadOnlyDraft({ api, id }: { api: Catalog; id: string }) {
  const [data, setData] = useState<Draft | string>();
  useEffect(() => {
    const controller = new AbortController();
    readDraft(api, id, controller.signal).then(
      (row) => {
        if (!controller.signal.aborted) setData(row);
      },
      (error) => {
        if (!controller.signal.aborted) setData(failureMessage(error));
      },
    );
    return () => controller.abort();
  }, [api, id]);
  if (!data) return <p>正在核对工作流…</p>;
  if (typeof data === "string") return <p>{data}</p>;
  return (
    <section>
      <h2>{data.name}</h2>
      <small>
        只读 · 修订 {data.revision} · {data.nodes.length} 个节点
      </small>
      {data.nodes.map((node, i) => (
        <details
          key={typeof node === "object" && node && "key" in node ? String(node.key) : JSON.stringify(node)}
        >
          <summary>节点 {i + 1}</summary>
          <pre>{JSON.stringify(node, null, 2)}</pre>
        </details>
      ))}
    </section>
  );
}
function Unavailable({
  api,
  target,
  error,
  retry,
}: { api: Catalog; target: Destination; error: Error; retry: () => void }) {
  const reload =
    error instanceof PanelError &&
    ["reload_required", "script_timeout", "invalid_registration", "missing_registration"].includes(
      error.code,
    );
  return (
    <section className="wf-empty">
      <h2>工作流面板暂不可用</h2>
      <p>
        {reload ? "当前面板需要重新加载。请先保留对话中未发送的内容。" : "可重试加载，或返回制片台继续对话。"}
      </p>
      <button className="ma-secondary" type="button" onClick={reload ? () => location.reload() : retry}>
        {reload ? "刷新页面" : "重试加载"}
      </button>
      {target.kind === "draft" && (
        <ReadOnlyDraft api={api} key={target.workflow_id} id={target.workflow_id} />
      )}
    </section>
  );
}
function DraftTools({
  id,
  api,
  readOnly,
  handoff,
}: Pick<Props, "api" | "readOnly" | "handoff"> & { id: string }) {
  const cancel = useRef<AbortController>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  useEffect(() => () => cancel.current?.abort(), []);
  async function prepare(copy: boolean) {
    if (busy) return;
    const controller = new AbortController();
    cancel.current = controller;
    setBusy(true);
    setNotice("");
    try {
      if (copy) {
        const hash = workflowHash({ kind: "draft", workflow_id: id });
        if (!hash) return;
        await navigator.clipboard.writeText(new URL(hash, location.origin + location.pathname).href);
        setNotice("链接已复制");
      } else {
        const row = await readDraft(api, id, controller.signal);
        if (!controller.signal.aborted) handoff({ workflow_id: id, revision: row.revision });
      }
    } catch (error) {
      if (!controller.signal.aborted) setNotice(copy ? "请复制地址栏链接" : failureMessage(error));
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  return (
    <>
      {notice && <output>{notice}</output>}
      <button type="button" disabled={busy} onClick={() => void prepare(true)}>
        <Copy />
        复制链接
      </button>
      {!readOnly && (
        <button
          type="button"
          className="ma-primary"
          disabled={busy}
          onClick={() => void prepare(false)}
          title="将已保存的工作流 ID 填入制片对话，发送前可以修改"
        >
          <Send />
          交给制片
        </button>
      )}
    </>
  );
}
export default function WorkflowPanel({
  api,
  readOnly,
  target,
  fromChat,
  onClose,
  onNavigate,
  onDirtyChange,
  onSaved,
  handoff,
}: Props) {
  const options = useMemo(() => workflowOptions(api, readOnly), [api, readOnly]);
  const [full, setFull] = useState(false);
  return (
    <section className={full ? "wf-panel wf-full" : "wf-panel"} aria-label="工作流面板">
      <header className="wf-bar">
        <button type="button" onClick={onClose}>
          <ChevronLeft />
          {fromChat ? "返回对话" : "关闭"}
        </button>
        <h1>
          <Workflow />
          工作流
        </h1>
        {target?.kind === "draft" && (
          <DraftTools
            api={api}
            key={target.workflow_id}
            id={target.workflow_id}
            readOnly={readOnly}
            handoff={handoff}
          />
        )}
        {fromChat && (
          <button
            type="button"
            className="wf-resize"
            aria-label={full ? "恢复分栏" : "展开面板"}
            onClick={() => setFull(!full)}
          >
            {full ? <Minimize2 /> : <Maximize2 />}
          </button>
        )}
      </header>
      {!target ? (
        <div className="wf-empty">
          <h2>工作流链接无效</h2>
          <button className="ma-secondary" type="button" onClick={() => onNavigate({ kind: "home" })}>
            查看工作流列表
          </button>
        </div>
      ) : (
        <div className="wf-editor">
          <ServicePanel
            options={options}
            service={service}
            target={target}
            loading={<p className="wf-empty">正在打开工作流…</p>}
            onNavigate={onNavigate}
            onClose={onClose}
            onDirtyChange={onDirtyChange}
            onSaved={(ref) => {
              if (
                ref.kind === "draft" &&
                reference(ref) &&
                (target.kind === "home" ||
                  (target.kind === "draft" && target.workflow_id === ref.workflow_id))
              )
                onSaved(ref);
            }}
            fallback={(error, retry) => <Unavailable api={api} target={target} error={error} retry={retry} />}
          />
        </div>
      )}
    </section>
  );
}
