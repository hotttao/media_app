import type { Target } from "@media-infra/panel-sdk";
import {
  Boxes,
  Clapperboard,
  FileCode2,
  FolderKanban,
  ImagePlus,
  LogOut,
  ScanFace,
  Sparkles,
  Workflow,
} from "lucide-react";
import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Access } from "./Access";
import { BrandMark } from "./AssetArt";
import { Assets } from "./Assets";
import type { Catalog, Session } from "./api";
import { Projects } from "./pages/production/Projects";
import { type Reference, destination, workflowHash } from "./pages/workflows/model";
import "./pages/production/production.css";
const DesktopImages = lazy(() => import("./pages/images/DesktopImages"));
const WorkflowPanel = lazy(() => import("./pages/workflows/WorkflowPanel"));

const Agent = lazy(() => import("./pages/agent/Agent"));
const routes = [
  { id: "agent", label: "制片 Agent", icon: Sparkles },
  { id: "desktop-images", label: "桌面生图", icon: ImagePlus },
  { id: "workflows", label: "工作流", icon: Workflow },
  { id: "assets", label: "资产库", icon: Boxes },
  { id: "production", label: "短片制片", icon: Clapperboard },
  { id: "research", label: "人物研究", icon: ScanFace },
  { id: "admission", label: "类型登记", icon: FileCode2 },
] as const;

function Site({ api, session, logout }: { api: Catalog; session: Session; logout: () => void }) {
  const [page, setPage] = useState(() => ({ hash: location.hash, state: history.state }));
  const [handoff, setHandoff] = useState<Reference>();
  const [saved, invalidate] = useState(0);
  const dirty = useRef(false);
  const canLeave = useCallback(() => {
    if (dirty.current && !window.confirm("草稿尚未保存，确定要放弃修改吗？")) return false;
    dirty.current = false;
    return true;
  }, []);
  useEffect(() => {
    function changed() {
      if (location.hash === page.hash) return;
      if (!canLeave()) {
        history.pushState(page.state, "", page.hash || location.pathname);
        return;
      }
      setPage({ hash: location.hash, state: history.state });
    }
    function warn(event: BeforeUnloadEvent) {
      if (!dirty.current) return;
      event.preventDefault();
      event.returnValue = true;
    }
    window.addEventListener("hashchange", changed);
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("hashchange", changed);
      window.removeEventListener("beforeunload", warn);
    };
  }, [page, canLeave]);
  const { hash, state } = page;
  const [area, id] = hash.slice(1).split("/");
  const current = routes.find((r) => r.id === area) ?? routes[0];
  const workflow = current.id === "workflows";
  const split = workflow && state?.fromChat === true;
  const target = useMemo(() => {
    const parsed = destination(hash);
    if (parsed?.kind === "draft" && typeof state?.focusNodeKey === "string")
      return { ...parsed, focusNodeKey: state.focusNodeKey };
    return parsed;
  }, [hash, state]);
  function navigate(next: string, info: Record<string, unknown> | null, replace = false) {
    if (!canLeave()) return false;
    if (replace) history.replaceState(info, "", next);
    else history.pushState(info, "", next);
    setPage({ hash: next, state: info });
    return true;
  }
  function openPanel(next: Target) {
    const url = workflowHash(next);
    if (!url) return;
    const fromChat = current.id === "agent" || split;
    const scrollTop = split ? state?.scrollTop : document.querySelector(".producer-thread")?.scrollTop;
    if (current.id === "agent") history.replaceState({ scrollTop }, "");
    navigate(
      url,
      {
        fromChat,
        scrollTop,
        focusNodeKey: typeof next.focusNodeKey === "string" ? next.focusNodeKey : undefined,
      },
      workflow,
    );
  }
  function closePanel(ref?: Reference) {
    if (navigate("#agent", { scrollTop: state?.scrollTop }, true) && ref) setHandoff(ref);
  }
  const navigation = (
    <nav className="pr-nav" aria-label="应用导航">
      {routes.map(({ id: tab, label, icon: Icon }) =>
        current.id === "assets" && tab === "assets" ? null : (
          <button
            key={tab}
            type="button"
            aria-pressed={tab === current.id}
            onClick={() => {
              if (tab === "workflows") openPanel({ kind: "home" });
              else location.hash = tab;
            }}
          >
            <Icon />
            {label}
          </button>
        ),
      )}
    </nav>
  );
  if (current.id === "assets") return <Assets api={api} session={session} logout={logout} nav={navigation} />;
  return (
    <div className={split ? "ma-app pr-shell wf-split" : "ma-app pr-shell"}>
      <aside className="ma-side pr-sidebar">
        <div className="ma-brand">
          <BrandMark /> Media App
        </div>
        {navigation}
        <div className="pr-user">
          <FolderKanban />
          <span>
            {session.owner} · {session.read_only ? "只读" : "可编辑"}
          </span>
          <button
            type="button"
            className="ma-signout"
            onClick={() => {
              if (canLeave()) logout();
            }}
          >
            <LogOut aria-hidden="true" />
            退出登录
          </button>
        </div>
      </aside>
      {(current.id === "agent" || split) && (
        <Suspense fallback={<main className="pr-main">正在打开制片台…</main>}>
          <Agent
            api={api}
            session={session}
            bridge={{
              openWorkflow: (workflow_id) => openPanel({ kind: "draft", workflow_id }),
              saved,
              split,
              handoff,
              clearHandoff: () => setHandoff(undefined),
            }}
          />
        </Suspense>
      )}
      {current.id === "desktop-images" ? (
        <Suspense fallback={<main className="pr-main">正在打开桌面生图…</main>}>
          <DesktopImages
            key={hash}
            api={api}
            id={id}
            readOnly={session.read_only}
            onDirtyChange={(value) => {
              dirty.current = value;
            }}
          />
        </Suspense>
      ) : workflow ? (
        <Suspense fallback={<section className="pr-main">正在打开工作流…</section>}>
          <WorkflowPanel
            api={api}
            readOnly={session.read_only}
            target={target}
            fromChat={split}
            onDirtyChange={(value) => {
              dirty.current = value === true;
            }}
            onSaved={() => invalidate((n) => n + 1)}
            onNavigate={openPanel}
            onClose={() => closePanel()}
            handoff={closePanel}
          />
        </Suspense>
      ) : (
        current.id !== "agent" && (
          <Projects
            key={hash}
            kind={current.id}
            id={id}
            title={current.label}
            api={api}
            readOnly={session.read_only}
          />
        )
      )}
    </div>
  );
}
const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <Access>{(api, session, logout) => <Site api={api} session={session} logout={logout} />}</Access>,
  );
