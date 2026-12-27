import { ArrowRight, Clapperboard, Image, KeyRound, Tag, Users } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Catalog, type Session } from "./api";
import "./access.css";

export function Access({
  children,
}: { children: (api: Catalog, session: Session, logout: () => Promise<void>) => React.ReactNode }) {
  const [user, setUser] = useState<Session | null>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [client] = useState(() => new Catalog(() => setUser(null)));
  const channel = useRef<BroadcastChannel | null>(null);
  useEffect(() => {
    if (typeof BroadcastChannel === "undefined") return;
    const updates = new BroadcastChannel("media-app-session");
    channel.current = updates;
    updates.onmessage = (event) => {
      if (event.data === "logout") {
        setUser(null);
        setError("");
      }
    };
    return () => {
      channel.current = null;
      updates.close();
    };
  }, []);
  useEffect(() => {
    client
      .session()
      .then(setUser)
      .catch((e) => {
        setUser(null);
        if (e.message !== "unauthorized") setError("无法连接服务，请重试");
      });
    return () => client.close();
  }, [client]);
  async function logout() {
    try {
      await client.session("DELETE");
      channel.current?.postMessage("logout");
      setUser(null);
      setError("");
    } catch {
      setError("退出失败，请再次尝试");
    }
  }
  if (user)
    return (
      <>
        {error && <div role="alert">{error}</div>}
        {children(client, user, logout)}
      </>
    );
  if (user === undefined) return <div className="ma-wait">{"正在连接…"}</div>;
  const Brand = Clapperboard;
  const icons = { image: Image, tag: Tag, people: Users };
  return (
    <main className="ma-access">
      <aside>
        <strong>
          <Brand size={24} />
          Media App
        </strong>
        <div className="ma-art" aria-hidden="true">
          <div className="ma-orbit" />
          <div className="ma-orbit small" />
          <span>
            <Brand size={58} strokeWidth={1.45} />
          </span>
          {Object.entries(icons).map(([key, Icon]) => (
            <i key={key}>
              <Icon size={26} strokeWidth={1.6} />
            </i>
          ))}
        </div>
        <section>
          <h2>{"从创意到分镜"}</h2>
          <p>{"和制片 Agent 一起挑选素材、规划下一条短片。"}</p>
        </section>
      </aside>
      <div className="ma-login">
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            if (busy) return;
            const form = e.currentTarget;
            const token = String(new FormData(form).get("access") ?? "").trim();
            setBusy(true);
            setError("");
            try {
              setUser(await client.session("POST", token));
              form.reset();
            } catch (e) {
              setError(
                e instanceof Error && e.message === "unauthorized"
                  ? "令牌无效或已撤销，请重新输入。"
                  : "连接失败，请检查服务状态。",
              );
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="ma-sign">
            <Brand size={23} />
            Media App
          </div>
          <h1>{"登录 Media App"}</h1>
          <p>{"使用本服务签发的访问令牌登录。"}</p>
          <label>
            {"访问令牌"}
            <span>
              <KeyRound size={17} />
              <input type="password" required name="access" autoComplete="off" placeholder={"粘贴访问令牌"} />
            </span>
          </label>
          {error && (
            <div role="alert">
              <small>{error}</small>
            </div>
          )}
          <button type="submit" disabled={busy}>
            {busy ? "连接中…" : "登录"} <ArrowRight size={18} />
          </button>
        </form>
      </div>
    </main>
  );
}
