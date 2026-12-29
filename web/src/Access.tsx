import { panelHostInstalled } from "@media-infra/panel-sdk";
import { ArrowRight, Clapperboard, Image, KeyRound, Tag, User, Users } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Catalog, type Session } from "./api";
import "./access.css";

export function Access({
  children,
}: {
  children: (api: Catalog, session: Session, logout: () => Promise<void>) => React.ReactNode;
}) {
  const [user, setUser] = useState<Session | null>();
  const [error, setError] = useState("");
  const [useToken, setUseToken] = useState(false);
  const [busy, setBusy] = useState(false);
  const expire = useCallback(() => {
    setUser(null);
    setError("");
    for (const key of Object.keys(sessionStorage))
      if (key.startsWith("media:producer:")) sessionStorage.removeItem(key);
  }, []);
  const [client] = useState(() => new Catalog(expire));
  useEffect(() => {
    // An executed extension can retain globals. Unmount, abort, then reset the document before signing in again.
    if (user === null && panelHostInstalled()) {
      client.close();
      location.reload();
      return;
    }
    if (!user) return;
    const check = () => {
      if (!panelHostInstalled()) return;
      client.session().then(
        (next) => {
          if (next.owner !== user.owner || next.read_only !== user.read_only) expire();
        },
        () => {},
      );
    };
    window.addEventListener("focus", check);
    return () => window.removeEventListener("focus", check);
  }, [client, expire, user]);
  const channel = useRef<BroadcastChannel | null>(null);
  useEffect(() => {
    if (typeof BroadcastChannel === "undefined") return;
    const updates = new BroadcastChannel("media-app-session");
    channel.current = updates;
    updates.onmessage = (event) => {
      if (event.data === "logout" || event.data === "login") expire();
    };
    return () => {
      channel.current = null;
      updates.close();
    };
  }, [expire]);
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
      expire();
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
            const data = new FormData(form);
            const credentials = useToken
              ? { token: String(data.get("access") ?? "").trim() }
              : {
                  username: String(data.get("username") ?? "").trim(),
                  password: String(data.get("password") ?? ""),
                };
            setBusy(true);
            setError("");
            try {
              setUser(await client.session("POST", credentials));
              channel.current?.postMessage("login");
              form.reset();
              setUseToken(false);
            } catch (e) {
              setError(
                e instanceof Error && e.message === "unauthorized"
                  ? useToken
                    ? "令牌无效或已撤销，请重新输入。"
                    : "用户名或密码错误。"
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
          <p>{useToken ? "使用本服务签发的访问令牌登录。" : "使用 Media App 账号登录。"}</p>
          {useToken ? (
            <label>
              {"访问令牌"}
              <span>
                <KeyRound size={17} />
                <input
                  type="password"
                  required
                  name="access"
                  autoComplete="off"
                  placeholder={"粘贴访问令牌"}
                />
              </span>
            </label>
          ) : (
            <>
              <label>
                用户名
                <span>
                  <User size={17} />
                  <input name="username" autoComplete="username" defaultValue="tao" required />
                </span>
              </label>
              <label>
                密码
                <span>
                  <KeyRound size={17} />
                  <input
                    type="password"
                    name="password"
                    autoComplete="current-password"
                    placeholder="输入密码"
                    required
                  />
                </span>
              </label>
            </>
          )}
          {error && (
            <div role="alert">
              <small>{error}</small>
            </div>
          )}
          <button type="submit" disabled={busy}>
            {busy ? "连接中…" : "登录"} <ArrowRight size={18} />
          </button>
          <button
            className="ma-switch"
            type="button"
            disabled={busy}
            onClick={() => {
              setError("");
              setUseToken(!useToken);
            }}
          >
            {useToken ? "使用账号密码登录" : "使用访问令牌登录"}
          </button>
        </form>
      </div>
    </main>
  );
}
