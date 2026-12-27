import {
  ArrowDownAZ,
  Check,
  Folder,
  FolderOpen,
  Grid2x2,
  Layers3,
  List,
  LogOut,
  Menu,
  Network,
  Plus,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { AssetArt, BrandMark } from "./AssetArt";
import { AssetEditor, type Scope, ScopeEditor, type Summary, problem } from "./AssetEditor";
import { Discovery } from "./Discovery";
import type { Catalog, Session } from "./api";
import { ListPagination } from "./foundation/components/resource-list-layout";
import { AssetCategories } from "./pages/assets/app";
import { AssetList } from "./pages/assets/list";
import type { Definition } from "./profile";
import "./assets.css";

type Props = { nav?: React.ReactNode; api: Catalog; session: Session; logout: () => void };
type Editor = { kind: "asset"; asset?: Summary } | { kind: "scope" } | { kind: "discovery" };
const perPage = 20;
const byName = (a: { name: string }, b: { name: string }) =>
  a.name.localeCompare(b.name, "zh-Hans-CN", { numeric: true });
export function Assets({ api, session, logout, nav }: Props) {
  const [assets, setAssets] = useState<Summary[]>([]);
  const [scopes, setScopes] = useState<Scope[]>([]);
  const [loaded, setLoaded] = useState(-1);
  const [failed, setFailed] = useState("");
  const [reload, setReload] = useState(0);
  const loading = loaded !== reload;
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [unassigned, setUnassigned] = useState(false);
  const [page, setPage] = useState(1);
  const [resource, setResource] = useState("");
  const [definitions, setDefinitions] = useState<Definition[]>([]);
  const [categoryError, setCategoryError] = useState("");
  const [list, setList] = useState(false);
  const [sorted, setSorted] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [editor, setEditor] = useState<Editor>();
  const [notice, setNotice] = useState("");
  const writable = !session.read_only;
  const refresh = () => setReload((n) => n + 1);

  useEffect(() => {
    let active = true;

    setFailed("");
    setCategoryError("");
    api
      .list<Definition>("list_asset_definitions")
      .then((rows) => {
        if (!active) return;
        setDefinitions(rows);
        setResource((id) => (rows.some((d) => d.definition_id === id) ? id : ""));
      })
      .catch((e) => {
        if (!active) return;
        setDefinitions([]);
        setResource("");
        if (e.message !== "workflow_unconfigured") setCategoryError(problem(e));
      });
    // Load only summaries, across cursor pages. Filter against complete
    // memberships so editing while a scope is selected keeps other scopes.
    Promise.all([api.list<Summary>("list_assets"), api.list<Scope>("list_scopes")])
      .then(([items, groups]) => {
        if (!active) return;
        setAssets(items);
        setScopes(groups.sort(byName));
      })
      .catch((e) => {
        if (active) setFailed(problem(e));
      })
      .finally(() => {
        if (active) setLoaded(reload);
      });
    return () => {
      active = false;
    };
  }, [api, reload]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(""), 3500);
    return () => window.clearTimeout(timer);
  }, [notice]);
  useEffect(() => {
    if (!mobile) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMobile(false);
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [mobile]);

  const counts = useMemo(() => {
    const map = new Map<string, number>();
    for (const item of assets) for (const id of item.scope_ids) map.set(id, (map.get(id) ?? 0) + 1);
    return map;
  }, [assets]);
  const scopeNames = new Map(scopes.map((s) => [s.scope_id, s.name]));
  const filtered = useMemo(() => {
    const term = query.trim().toLocaleLowerCase();
    const items = assets.filter(
      (a) =>
        (!resource || a.definition_id === resource) &&
        a.name.toLocaleLowerCase().includes(term) &&
        (unassigned
          ? !a.scope_ids.length
          : !selected.length || selected.some((id) => a.scope_ids.includes(id))),
    );
    return sorted ? items.sort(byName) : items;
  }, [assets, resource, query, selected, unassigned, sorted]);

  const currentPage = Math.min(page, Math.max(1, Math.ceil(filtered.length / perPage)));
  function changeResource(id: string) {
    setResource(id);
    setPage(1);
    setQuery("");
  }
  const reset = (orphan = false) => {
    setUnassigned(orphan);
    setSelected([]);
    setPage(1);
    setMobile(false);
  };
  const toggle = (id: string) => {
    setUnassigned(false);
    setSelected((old) => (old.includes(id) ? old.filter((k) => k !== id) : [...old, id]));
    setPage(1);
  };
  const finish = (message: string) => {
    setEditor(undefined);
    setNotice(message);
    refresh();
  };
  const openScope = () => {
    setMobile(false);
    setEditor({ kind: "scope" });
  };
  return (
    <div className="ma-app media-surface">
      {mobile && (
        <button type="button" className="ma-shade" aria-label="收起侧栏" onClick={() => setMobile(false)} />
      )}
      <aside className={`media-filter-panel ma-side${mobile ? " ma-open" : ""}`}>
        <div className="ma-brand">
          <BrandMark />
          Media App
          <button
            className="ma-icon ma-mobile"
            type="button"
            aria-label="关闭侧栏"
            onClick={() => setMobile(false)}
          >
            <X />
          </button>
        </div>
        {nav}
        <nav aria-label="资产分类">
          <button
            type="button"
            aria-label="全部资产"
            aria-pressed={!selected.length && !unassigned}
            onClick={() => reset()}
          >
            <Layers3 />
            全部资产<span>{assets.length}</span>
          </button>
          <button type="button" aria-label="未分类" aria-pressed={unassigned} onClick={() => reset(true)}>
            <FolderOpen />
            未分类<span>{assets.filter((a) => !a.scope_ids.length).length}</span>
          </button>
          <button
            type="button"
            disabled={loading || !!failed}
            onClick={() => {
              setMobile(false);
              setEditor({ kind: "discovery" });
            }}
          >
            <Network />
            范围与发现
          </button>
        </nav>
        <div className="ma-section-title">
          范围
          {writable && (
            <button
              className="ma-icon"
              type="button"
              aria-label="创建范围"
              title="创建范围"
              onClick={openScope}
            >
              <Plus />
            </button>
          )}
        </div>
        <div className="ma-side-scopes">
          {scopes.map((scope) => (
            <label key={scope.scope_id} className="ma-choice">
              <input
                type="checkbox"
                checked={selected.includes(scope.scope_id)}
                onChange={() => toggle(scope.scope_id)}
                aria-label={scope.name}
              />
              <span title={scope.name}>{scope.name}</span>
              <small>{counts.get(scope.scope_id) ?? 0}</small>
            </label>
          ))}
          {!loading &&
            !failed &&
            !scopes.length &&
            (writable ? (
              <button type="button" className="ma-flat" onClick={openScope}>
                <Folder />
                添加第一个范围
              </button>
            ) : (
              <span className="ma-hint">暂无范围</span>
            ))}
        </div>
        <div className="ma-user">
          <span className="ma-avatar">{Array.from(session.owner)[0]?.toUpperCase()}</span>
          <div>
            <strong title={session.owner}>{session.owner}</strong>
            <small>{writable ? "可编辑" : "只读"}</small>
          </div>
          <button type="button" className="ma-signout" onClick={logout}>
            <LogOut aria-hidden="true" />
            退出登录
          </button>
        </div>
      </aside>

      <main className="ma-main">
        <header className="ma-top">
          <button
            type="button"
            className="ma-icon ma-mobile"
            onClick={() => setMobile(true)}
            aria-label="打开侧栏"
          >
            <Menu />
          </button>
          <h1>资产库</h1>
          {!loading && !failed && <span className="ma-count">{filtered.length}</span>}
          {writable && (
            <button
              type="button"
              className="ma-primary"
              onClick={() => setEditor({ kind: "asset" })}
              disabled={loading || !!failed}
            >
              <Plus />
              新建资产
            </button>
          )}
          {!mobile && (
            <button type="button" className="ma-mobile ma-signout" onClick={logout}>
              退出登录
            </button>
          )}
        </header>
        {definitions.length > 0 && (
          <AssetCategories definitions={definitions} resource={resource} changeResource={changeResource} />
        )}
        {categoryError && <p className="ma-alert">无法加载分类。{categoryError}</p>}
        <div className="ma-toolbar">
          <div className="ma-search">
            <Search />
            <input
              type="search"
              aria-label="搜索资产"
              placeholder="搜索资产名称"
              value={query}
              maxLength={150}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
            />
          </div>
          <button
            type="button"
            className="ma-icon"
            aria-label="刷新资产"
            title="刷新资产"
            onClick={refresh}
            disabled={loading}
          >
            <RefreshCw />
          </button>
          <button
            type="button"
            className="ma-icon"
            aria-pressed={sorted}
            aria-label="按名称排序"
            title="按名称排序"
            onClick={() => setSorted(!sorted)}
          >
            <ArrowDownAZ />
          </button>
          <div className="ma-switch">
            <button
              type="button"
              className="ma-icon"
              aria-label="网格视图"
              title="网格视图"
              aria-pressed={!list}
              onClick={() => setList(false)}
            >
              <Grid2x2 />
            </button>
            <button
              type="button"
              className="ma-icon"
              aria-label="列表视图"
              title="列表视图"
              aria-pressed={list}
              onClick={() => setList(true)}
            >
              <List />
            </button>
          </div>
        </div>
        {(selected.length > 0 || unassigned) && (
          <div className="ma-filters">
            {selected.length > 1 && <span>任一范围</span>}
            {unassigned && (
              <button type="button" onClick={() => reset()}>
                未分类
                <X />
              </button>
            )}
            {selected.map((id) => (
              <button key={id} type="button" onClick={() => toggle(id)}>
                {scopeNames.get(id)}
                <X />
              </button>
            ))}
            {selected.length > 1 && (
              <button type="button" className="ma-clear" onClick={() => reset()}>
                清除筛选
              </button>
            )}
          </div>
        )}
        {failed ? (
          <section className="ma-empty" role="alert">
            <h2>无法加载资产库</h2>
            <p>{failed}</p>
            <button type="button" className="ma-secondary" onClick={refresh}>
              重新加载
            </button>
          </section>
        ) : loading ? (
          <div className="ma-grid ma-loading" aria-label="正在加载资产" aria-busy="true">
            {["a", "b", "c", "d"].map((k) => (
              <div key={k} />
            ))}
          </div>
        ) : filtered.length === 0 ? (
          <section className="ma-empty">
            <div className="ma-stack" aria-hidden="true">
              <AssetArt id="blue" />
              <AssetArt id="pink" />
              <AssetArt id="story" />
            </div>
            {assets.length === 0 ? (
              <>
                <h2>还没有资产</h2>
                <p>{writable ? "新建一份资产，记录商品或人物资料。" : "当前账户暂无可查看的资产。"}</p>
                {writable && (
                  <button type="button" className="ma-secondary" onClick={() => setEditor({ kind: "asset" })}>
                    <Plus />
                    新建第一份资产
                  </button>
                )}
              </>
            ) : (
              <>
                <h2>没有匹配的资产</h2>
                <p>试试其他名称，或调整范围。</p>
                <button
                  type="button"
                  className="ma-secondary"
                  onClick={() => {
                    reset();
                    changeResource("");
                  }}
                >
                  清除筛选
                </button>
              </>
            )}
          </section>
        ) : (
          <AssetList
            api={api}
            items={filtered.slice((currentPage - 1) * perPage, currentPage * perPage)}
            list={list}
            definitions={definitions}
            scopeNames={scopeNames}
            onSelect={(asset) => setEditor({ kind: "asset", asset })}
          />
        )}
        {!loading && !failed && filtered.length > perPage && (
          <ListPagination page={currentPage} pageSize={perPage} total={filtered.length} onPage={setPage} />
        )}
      </main>
      {notice && (
        <output className="ma-toast">
          <Check />
          {notice}
        </output>
      )}
      {editor?.kind === "discovery" && (
        <Discovery
          api={api}
          assets={assets}
          writable={writable}
          initial={selected}
          close={() => setEditor(undefined)}
          choose={(asset) => setEditor({ kind: "asset", asset })}
        />
      )}
      {editor?.kind === "scope" && <ScopeEditor api={api} close={() => setEditor(undefined)} done={finish} />}
      {editor?.kind === "asset" && (
        <AssetEditor
          api={api}
          asset={editor.asset}
          writable={writable}
          scopes={scopes}
          initialScopes={selected}
          initialDefinition={resource}
          close={() => setEditor(undefined)}
          done={finish}
          refresh={refresh}
        />
      )}
    </div>
  );
}
