import {
  AskUserQuestionPanel,
  Composer,
  type ComposerHandle,
  type MarkdownComponent,
  TooltipProvider,
  Transcript,
  WaitingOnAgentsNotice,
  useRemoteTurnSync,
} from "@neutree-ai/ui-sdk";
import { ArrowUpRight, Clapperboard, History, Plus, Sparkles, SquarePen } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { useStore } from "zustand";
import type { Catalog, Session } from "../../api";
import { type Summary, status } from "../production/model";
import { WorkflowResults } from "../workflows/Results";
import type { Reference } from "../workflows/model";
import { type Chat, producerStore } from "./session";
import "./agent.css";

type Access = Session & { agent: "producer" | null; mode: "trial" | "platform" | "disabled" };
const prompt = "帮我给青柠气泡水制作一条两镜短片，先看分镜";
const touch = window.matchMedia("(pointer: coarse)").matches;

const Reply: MarkdownComponent = ({ children, className }) => (
  <div className={`producer-md ${className ?? ""}`}>
    <ReactMarkdown
      skipHtml
      remarkPlugins={[remarkGfm]}
      disallowedElements={["img"]}
      components={{
        a: ({ href, children }) =>
          href && /^https?:\/\//.test(href) && !href.includes("#workflows") ? (
            <a href={href} rel="noopener noreferrer" target="_blank">
              {children}
            </a>
          ) : (
            <span>{children}</span>
          ),
      }}
    >
      {children}
    </ReactMarkdown>
  </div>
);

function RecentFilms({ api }: { api: Catalog }) {
  const [films, setFilms] = useState<Summary[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    api.call<{ items: Summary[] }>("list_projects", { kind: "production", limit: 3 }).then(
      ({ items }) => {
        if (!active) return;
        setFilms(items ?? []);
        setFailed(false);
      },
      () => {
        if (active) setFailed(true);
      },
    );
    return () => {
      active = false;
    };
  }, [api]);
  if (!failed && !films.length) return null;
  return (
    <section className="producer-films" aria-live="polite">
      <a href="#production">
        <Clapperboard />
        近期短片
        <ArrowUpRight />
      </a>
      {failed ? (
        <span>暂时无法刷新，请打开短片制片查看。</span>
      ) : (
        films.map((film) => (
          <a key={film.project_id} href={`#production/${film.project_id}`} title={film.name}>
            <span>{film.name}</span>
            <small>{status[film.status] ?? film.status}</small>
          </a>
        ))
      )}
    </section>
  );
}

type WorkflowBridge = {
  openWorkflow: (id: string) => void;
  saved: number;
  handoff?: Reference;
  clearHandoff: () => void;
  split: boolean;
};
function Conversation({ api, access, bridge }: { api: Catalog; access: Access; bridge: WorkflowBridge }) {
  const [chats, setChats] = useState<Chat[]>([]);
  const [chatError, setChatError] = useState(false);
  const [revision, refresh] = useState(0);
  const [calls, setCalls] = useState(0);
  const [text, setText] = useState("");
  const draft = useRef(text);
  draft.current = text;
  const composer = useRef<ComposerHandle>(null);
  const transcript = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const [toolUpdates, hint] = useState(0);
  const { handoff, clearHandoff, split } = bridge;
  useEffect(() => {
    if (!handoff) return;
    const prompt = `请读取工作流草稿 ${handoff.workflow_id}（交接时修订 ${handoff.revision}），核对最新内容并说明节点。`;
    setText((value) => (value ? `${value}\n${prompt}` : prompt));
    clearHandoff();
    composer.current?.focus({ caret: "end" });
  }, [handoff, clearHandoff]);
  useEffect(() => {
    if (split) return;
    const pane = transcript.current;
    if (pane && typeof history.state?.scrollTop === "number") {
      pane.scrollTop = history.state.scrollTop;
      history.replaceState({ ...history.state, scrollTop: undefined }, "");
    }
  }, [split]);
  const storageKey = `media:producer:${access.mode}:${access.owner}`;
  const [store] = useState(() =>
    producerStore(
      api,
      {
        onSessionCreated(id) {
          sessionStorage.setItem(storageKey, id);
        },
        onTurnComplete() {
          refresh((n) => n + 1);
        },
        invalidateSessions() {},
        invalidateWorkspaces() {},
      },
      {
        get: () => draft.current,
        clear: () => setText(""),
        migrate() {},
      },
      (id, count) => {
        if (id === store.getState().activeSessionId) setCalls(count);
      },
      () => hint((n) => n + 1),
    ),
  );
  const {
    activeSessionId: current,
    messages,
    isLoading: running,
    pendingQuestion: question,
    isSwitching,
    pendingMessage: pending,
    returnedDraft,
    error,
    loadedSessionId,
    switchSession,
    syncRemoteTurn,
    clearPendingMessage,
    clearReturnedDraft,
  } = useStore(store);

  useEffect(() => {
    let active = true;
    api.app<{ items: Chat[] }>("/nap/chats").then(
      ({ items }) => {
        if (!active) return;
        const list = items ?? [];
        setChats(list);
        setChatError(false);
        // Restore only a conversation returned for this account. Never replay its last prompt.
        const saved = sessionStorage.getItem(storageKey);
        if (!revision && saved && list.some((c) => c.id === saved) && !store.getState().messages.length) {
          void switchSession(saved);
        }
      },
      () => {
        if (active) setChatError(true);
      },
    );
    return () => {
      active = false;
    };
  }, [api, revision, storageKey, store, switchSession]);
  useEffect(() => () => store.getState().destroy(), [store]);
  useEffect(() => {
    if (!returnedDraft) return;
    setText((value) => value || returnedDraft.content);
    clearReturnedDraft();
  }, [returnedDraft, clearReturnedDraft]);
  useEffect(() => {
    if (!pending) return;
    setText((value) => value || pending.content);
    if (!running) clearPendingMessage();
  }, [pending, running, clearPendingMessage]);

  // A child can complete between the final event and our first poll. Always do
  // one catch-up after a turn, then stay subscribed while calls are outstanding.
  const [checked, setChecked] = useState(0);
  useRemoteTurnSync({
    enabled: !!current && !running && !isSwitching && (calls > 0 || revision !== checked),
    async syncRemoteTurn() {
      const before = store.getState();
      await syncRemoteTurn();
      const after = store.getState();
      if (before.activeSessionId !== after.activeSessionId || after.isBusy) return;
      setChecked(revision);
      if (before.messages.length !== after.messages.length) refresh((n) => n + 1);
    },
  });
  useEffect(() => {
    const pane = transcript.current;
    if (pane && (messages.length || question) && follow.current) pane.scrollTop = pane.scrollHeight;
  }, [messages, question]);
  function select(id?: string) {
    if (id) sessionStorage.setItem(storageKey, id);
    else sessionStorage.removeItem(storageKey);
    setText("");
    setCalls(0);
    follow.current = true;
    void switchSession(id);
    composer.current?.focus();
  }
  const landing = !current && messages.length === 0;
  return (
    <TooltipProvider>
      <header className="producer-top">
        <h1>制片 Agent</h1>
        {access.mode === "trial" && <strong>本机演示 · 未调用模型</strong>}
        <label>
          <History />
          <select
            aria-label="历史对话"
            value={current ?? ""}
            onChange={(e) => select(e.target.value || undefined)}
          >
            <option value="">历史对话</option>
            {current && !chats.some((c) => c.id === current) && <option value={current}>当前对话</option>}
            {chats.map((c) => (
              <option key={c.id} value={c.id}>
                {(c.preview || c.name || c.id).slice(0, 64)} ·{" "}
                {new Date(c.last_active_at).toLocaleDateString("zh-CN")}
              </option>
            ))}
          </select>
        </label>
        <button type="button" className="ma-secondary" onClick={() => select()}>
          <Plus />
          新对话
        </button>
      </header>
      {chatError && (
        <div role="alert">
          无法读取历史对话。
          <button type="button" onClick={() => refresh((n) => n + 1)}>
            重试
          </button>
        </div>
      )}
      <div className={landing ? "producer-stage welcome" : "producer-stage"}>
        {landing ? (
          <div className="producer-intro">
            <div className="producer-mark" aria-hidden="true">
              <Clapperboard />
              <Sparkles />
            </div>
            <h2>今天想拍点什么？</h2>
            <p>告诉我产品、风格和时长，我来找素材、写分镜。方案由你确认。</p>
          </div>
        ) : (
          <div
            className="producer-thread"
            ref={transcript}
            onScroll={(e) => {
              const pane = e.currentTarget;
              follow.current = pane.scrollHeight - pane.clientHeight - pane.scrollTop < 80;
            }}
          >
            {isSwitching ? (
              <p>正在读取对话…</p>
            ) : (
              <>
                <Transcript locale="zh-CN" messages={messages} markdown={Reply} />
                {current && loadedSessionId === current && (
                  <WorkflowResults
                    key={current}
                    api={api}
                    messages={messages}
                    refresh={bridge.saved + toolUpdates}
                    openWorkflow={bridge.openWorkflow}
                  />
                )}
              </>
            )}
          </div>
        )}
        {error && (
          <div role="alert">
            {error}{" "}
            {current && (
              <button
                type="button"
                onClick={() => void (loadedSessionId ? syncRemoteTurn() : switchSession(current))}
              >
                重新连接
              </button>
            )}
          </div>
        )}
        {question && (
          <AskUserQuestionPanel
            key={question.requestId}
            locale="zh-CN"
            request={question}
            onRespond={(answers) => void store.getState().respondToQuestion(answers)}
          />
        )}
        {!running && <WaitingOnAgentsNotice count={calls} locale="zh-CN" />}
        <Composer
          className="producer-compose"
          ref={composer}
          value={text}
          onChange={setText}
          onSubmit={(message) => {
            if (!message.trim()) return;
            follow.current = true;
            store.getState().sendMessage(message);
            if (!running) setText("");
          }}
          onStop={() => void store.getState().stop()}
          disabled={isSwitching || (!!current && !loadedSessionId)}
          running={running}
          pending={pending ? { dirty: text !== pending.content, onDiscard: clearPendingMessage } : null}
          locale="zh-CN"
          sendKey="enter"
          placeholder={
            landing ? (touch ? "描述你的短片创意…" : "描述你的短片创意，按 Enter 发送") : "继续补充你的想法…"
          }
          toolbar={!touch && <span className="producer-hint">Shift + Enter 换行</span>}
        />
        {landing && (
          <button
            type="button"
            className="producer-example"
            onClick={() => {
              setText(prompt);
              composer.current?.focus({ caret: "end" });
            }}
          >
            <SquarePen />
            {prompt}
          </button>
        )}
        <RecentFilms api={api} key={revision} />
      </div>
    </TooltipProvider>
  );
}

export default function Agent({
  api,
  session,
  bridge,
}: { api: Catalog; session: Session; bridge: WorkflowBridge }) {
  const [access, setAccess] = useState<Access | null>();
  useEffect(() => {
    let active = true;
    api.app<Access>("/me").then(
      (value) => {
        if (active) setAccess(value);
      },
      () => {
        if (active) setAccess(null);
      },
    );
    return () => {
      active = false;
    };
  }, [api]);
  const readOnly = session.read_only || access?.read_only;
  return (
    <main className="producer">
      {access && !readOnly && access.mode !== "disabled" && access.agent === "producer" ? (
        <Conversation api={api} access={access} bridge={bridge} />
      ) : (
        <section className="producer-intro">
          <div className="producer-mark">
            <Clapperboard />
          </div>
          <h1>制片 Agent</h1>
          <p>
            {readOnly
              ? "当前账号只读，无法开通或发送对话。可从菜单查看已有资产和短片。"
              : access === undefined
                ? "正在连接制片台…"
                : access === null
                  ? "暂时无法读取制片服务状态，请刷新重试。"
                  : "尚未配置制片 Agent，请联系管理员配置平台连接和制片角色。"}
          </p>
          <a href="#production">
            查看短片制片 <ArrowUpRight />
          </a>
        </section>
      )}
    </main>
  );
}
