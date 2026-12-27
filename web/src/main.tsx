import { Boxes, Clapperboard, FileCode2, FolderKanban, LogOut, ScanFace, Sparkles } from "lucide-react";
import { Suspense, lazy, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Access } from "./Access";
import { BrandMark } from "./AssetArt";
import { Assets } from "./Assets";
import type { Catalog, Session } from "./api";
import { Projects } from "./pages/production/Projects";
import "./pages/production/production.css";

const Agent = lazy(() => import("./pages/agent/Agent"));
const routes = [
  { id: "agent", label: "制片 Agent", icon: Sparkles },
  { id: "assets", label: "资产库", icon: Boxes },
  { id: "production", label: "短片制片", icon: Clapperboard },
  { id: "research", label: "人物研究", icon: ScanFace },
  { id: "admission", label: "类型登记", icon: FileCode2 },
] as const;

function Site({ api, session, logout }: { api: Catalog; session: Session; logout: () => void }) {
  const [hash, setHash] = useState(location.hash);
  useEffect(() => {
    const refresh = () => setHash(location.hash);
    window.addEventListener("hashchange", refresh);
    return () => window.removeEventListener("hashchange", refresh);
  }, []);
  const [area, id] = hash.slice(1).split("/");
  const current = routes.find((r) => r.id === area) ?? routes[0];
  const navigation = (
    <nav className="pr-nav" aria-label="应用导航">
      {routes.map(({ id: tab, label, icon: Icon }) =>
        current.id === "assets" && tab === "assets" ? null : (
          <button
            key={tab}
            type="button"
            aria-pressed={tab === current.id}
            onClick={() => {
              location.hash = tab;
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
    <div className="ma-app pr-shell">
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
          <button type="button" className="ma-signout" onClick={logout}>
            <LogOut aria-hidden="true" />
            退出登录
          </button>
        </div>
      </aside>
      {current.id === "agent" ? (
        <Suspense fallback={<main className="pr-main">正在打开制片台…</main>}>
          <Agent api={api} session={session} />
        </Suspense>
      ) : (
        <Projects
          key={hash}
          kind={current.id}
          id={id}
          title={current.label}
          api={api}
          readOnly={session.read_only}
        />
      )}
    </div>
  );
}
const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <Access>{(api, session, logout) => <Site api={api} session={session} logout={logout} />}</Access>,
  );
