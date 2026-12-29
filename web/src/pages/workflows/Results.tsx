import type { ChatMessage } from "@neutree-ai/ui-sdk";
import { ArrowUpRight, Workflow } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import type { Catalog } from "../../api";
import { failureMessage } from "./WorkflowPanel";
import { readDraft } from "./adapter";
import { type Reference, conversationResults } from "./model";

type ResultProps = { api: Catalog; openWorkflow: (id: string) => void };
function Card({ api, openWorkflow, item }: { item: Reference } & ResultProps) {
  const [data, setData] = useState<{ name: string; revision: number } | string>();
  const [controller, setController] = useState(() => new AbortController());
  useEffect(() => {
    readDraft(api, item.workflow_id, controller.signal).then(
      (row) => {
        if (!controller.signal.aborted) setData({ name: row.name, revision: row.revision });
      },
      (error) => {
        if (!controller.signal.aborted) setData(failureMessage(error));
      },
    );
    return () => controller.abort();
  }, [api, item.workflow_id, controller]);
  if (!data) return <p>正在核对草稿…</p>;
  if (typeof data === "string")
    return (
      <p>
        {data}{" "}
        <button
          type="button"
          onClick={() => {
            setData(undefined);
            setController(new AbortController());
          }}
        >
          重试
        </button>
      </p>
    );
  return (
    <article>
      <Workflow aria-hidden="true" />
      <span>
        <strong>{data.name}</strong>
        <small>
          草稿 · 修订 {data.revision}
          {data.revision > item.revision ? " · 已更新" : ""}
        </small>
      </span>
      <button type="button" onClick={() => openWorkflow(item.workflow_id)}>
        打开草稿 <ArrowUpRight />
      </button>
    </article>
  );
}
export function WorkflowResults({
  messages,
  api,
  openWorkflow,
  refresh,
}: ResultProps & { messages: ChatMessage[]; refresh: number }) {
  const items = useMemo(() => conversationResults(messages), [messages]);
  if (!items.length) return null;
  return (
    <section className="wf-results" aria-label="本次对话的工作流">
      <h2>本次对话的工作流</h2>
      {items.map((item) => (
        <Card
          key={`${refresh}-${item.workflow_id}-${item.revision}`}
          api={api}
          openWorkflow={openWorkflow}
          item={item}
        />
      ))}
    </section>
  );
}
