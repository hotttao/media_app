import { AlertCircle, Check, Code2, Pencil, X } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useRef, useState } from "react";
import { AssetResources } from "./AssetResources";
import type { Catalog } from "./api";
import { AssetOverview, ProfileSheet } from "./pages/assets/show";
import { type Definition, type Description, unsafe } from "./profile";

export type Scope = { scope_id: string; name: string };
export type Summary = {
  asset_id: string;
  definition_id: string;
  name: string;
  scope_ids: string[];
  cover_id?: string;
};
type Asset = Omit<Summary, "scope_ids"> & { profile: Record<string, unknown>; revision: number };

type Common = { api: Catalog; close: () => void; done: (message: string) => void };
type Options = Common & {
  asset?: Summary;
  initialDefinition?: string;
  writable: boolean;
  initialScopes: string[];
  scopes: Scope[];
  refresh: () => void;
};

const messages: Record<string, string> = {
  invalid_image: "请使用有效的 PNG、JPEG 或 GIF 图片，大小不超过 1 MiB，像素数不超过 1200 万。",
  resource_mismatch: "图片的工作流声明与目标资产不一致。",
  generated_resource_required: "需要选择工作流任务生成的图片。",
  release_unavailable: "此工作流版本已撤下，请选择有效的发布版本。",
  category_cycle: "不能将分类移到自身或其下级。",
  stale_cursor: "范围或资产已更新，请重新检索。",
  workflow_unavailable: "工作流服务暂时不可用，请稍后重试。",
  workflow_unauthorized: "工作流凭据无效，请联系管理员。",
  workflow_unconfigured: "当前账户未配置工作流访问凭据。",
  not_found: "资产、范围或声明不存在，或你已无权访问。",
  invalid_input: "请检查输入格式、名称长度和资料大小。",
  forbidden: "当前账户无权执行此操作。",
  request_conflict: "该请求与之前提交的内容不一致，请重新加载。",
  revision_conflict: "其他人已修改这份资料。请先复制你的改动，再载入最新版本。",
};
export function problem(e: unknown) {
  return (e instanceof Error && messages[e.message]) || "请求未完成，请检查连接后重试。";
}

export function Panel({
  title,
  busy,
  dismiss,
  small,
  children,
}: { title: string; busy: boolean; dismiss: () => void; small?: boolean; children: ReactNode }) {
  const el = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = el.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog
      className={small ? "ma-modal ma-small" : "ma-modal"}
      aria-label={title}
      ref={el}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) dismiss();
      }}
    >
      <header>
        <h2>{title}</h2>
        <button className="ma-icon" type="button" aria-label="关闭" disabled={busy} onClick={dismiss}>
          <X />
        </button>
      </header>
      {children}
    </dialog>
  );
}

export function ScopeEditor({ api, close, done }: Common) {
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !name.trim()) return;
    setBusy(true);
    setError("");
    try {
      await api.call("create_scope", { name: name.trim() }, true);
      done("范围已保存");
    } catch (e) {
      setError(problem(e));
      setBusy(false);
    }
  }
  return (
    <Panel title="创建范围" small busy={busy} dismiss={close}>
      <form onSubmit={submit}>
        <section>
          <label className="ma-field">
            范围名称
            <input
              required
              maxLength={150}
              placeholder="例如：夏日活动"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <p className="ma-hint">同一资产可以加入多个范围。重名时将使用已有范围。</p>
          {error && (
            <div role="alert" className="ma-alert">
              {error}
            </div>
          )}
        </section>
        <footer>
          <button type="button" className="ma-secondary" disabled={busy} onClick={close}>
            取消
          </button>
          <button className="ma-primary" type="submit" disabled={busy || !name.trim()}>
            {busy ? "正在创建…" : "确认创建"}
          </button>
        </footer>
      </form>
    </Panel>
  );
}

const precisionWarning = "资料包含超出浏览器精度范围的数字，已阻止覆盖。请用支持精确数字的客户端处理。";

export function AssetEditor({
  asset,
  api,
  scopes,
  initialScopes,
  initialDefinition,
  writable,
  close,
  done,
  refresh,
}: Options) {
  const [current, setCurrent] = useState<Asset>();
  const [name, setName] = useState(asset?.name ?? "");
  const [request, setDefinition] = useState({
    definition_id: asset?.definition_id ?? initialDefinition ?? "",
  });
  const definition = request.definition_id;
  const [text, setText] = useState("{}");
  const [savedScopes, setSavedScopes] = useState(asset?.scope_ids ?? []);
  const [chosen, setChosen] = useState(asset?.scope_ids ?? initialScopes);
  const [definitions, setDefinitions] = useState<Definition[]>([]);
  const [manual, setManual] = useState(false);
  const [schema, setSchema] = useState<Description>();
  const [schemaError, setSchemaError] = useState("");

  const [editing, setEditing] = useState(!asset);
  const [busy, setBusy] = useState(false);
  const [loaded, setLoaded] = useState(-1);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const [retry, setRetry] = useState(0);
  const loading = loaded !== retry;
  const [partial, setPartial] = useState(false);
  const alertRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (error) alertRef.current?.scrollIntoView({ block: "nearest" });
  }, [error]);
  const locked = current && (unsafe(current.profile) || unsafe(current.revision));

  useEffect(() => {
    let active = true;
    async function load() {
      setLoadError("");
      setError("");
      setConflict(false);
      try {
        if (asset) {
          const record = await api.call<Asset>("get_asset", { asset_id: asset.asset_id });
          if (!active) return;
          setCurrent(record);
          setName(record.name);
          setText(unsafe(record.profile) ? "" : JSON.stringify(record.profile, null, 2));
        } else {
          const rows = await api.list<Definition>("list_asset_definitions");
          if (active) {
            setDefinitions(rows);
            setDefinition((last) =>
              rows.some((row) => row.definition_id === last.definition_id) ? last : { definition_id: "" },
            );
          }
        }
      } catch (e) {
        if (!active) return;
        if (!asset && e instanceof Error && e.message === "workflow_unconfigured") setManual(true);
        else setLoadError(problem(e));
      } finally {
        if (active) setLoaded(retry);
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [api, asset, retry]);

  useEffect(() => {
    if (!definition || manual || loading || loadError) return;
    let active = true;
    setSchemaError("");
    setSchema(undefined);
    api
      .call<Description>("describe_asset_definition", request)
      .then((row) => {
        if (!active) return;
        if (row.definition_id !== definition || !Array.isArray(row.fields)) throw new Error("bad_response");
        setSchema(row);
      })
      .catch((e) => {
        if (!active) return;
        if (e instanceof Error && e.message === "workflow_unconfigured") setManual(true);
        else setSchemaError(problem(e));
      });
    return () => {
      active = false;
    };
  }, [api, definition, manual, loading, loadError, request]);
  const description = schema?.definition_id === definition ? schema : undefined;
  const awaitingSchema = !!definition && !manual && !description;
  const changedScopes =
    chosen.length !== savedScopes.length || chosen.some((id) => !savedScopes.includes(id));
  const changedText =
    !current || current.name !== name.trim() || JSON.stringify(current.profile, null, 2) !== text;
  const dirty =
    editing &&
    (current
      ? changedText || changedScopes
      : !!name || definition !== (initialDefinition ?? "") || text !== "{}");
  const dismiss = () => {
    if (!dirty || window.confirm("放弃未保存的修改？")) close();
  };
  function toggle(id: string) {
    setChosen((ids) => (ids.includes(id) ? ids.filter((k) => k !== id) : [...ids, id]));
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!editing || awaitingSchema || busy || locked || !writable || conflict) return;
    if (!name.trim() || !definition.trim()) {
      setError("请填写资产名称并选择声明。");
      return;
    }
    let profile: unknown;
    try {
      profile = JSON.parse(text);
    } catch {
      setError("资料不是有效的 JSON，请检查括号、引号和逗号。");
      return;
    }
    if (!profile || Array.isArray(profile) || typeof profile !== "object") {
      setError("资产资料必须是 JSON 对象。");
      return;
    }
    if (unsafe(profile)) {
      setError(precisionWarning);
      return;
    }
    if (new TextEncoder().encode(JSON.stringify(profile)).length > 65536) {
      setError("资产资料最多 64 KiB。");
      return;
    }
    setError("");
    setBusy(true);
    let saved = current;
    let assigning = false;
    try {
      if (changedText) {
        saved = await api.call<Asset>(
          "save_asset",
          {
            ...(current ? { asset_id: current.asset_id, expected_revision: current.revision } : {}),
            name: name.trim(),
            definition_id: definition.trim(),
            profile,
          },
          true,
        );
        setCurrent(saved);
        setText(JSON.stringify(saved.profile, null, 2));
        setName(saved.name);
      }
      if (!saved) return;
      // Each membership is its own transaction. Keep confirmed changes on
      // partial failure so a retry cannot recreate an already-saved asset.
      assigning = true;
      const applied = new Set(savedScopes);
      for (const id of new Set([...chosen, ...savedScopes])) {
        const attach = chosen.includes(id);
        if (applied.has(id) === attach) continue;
        await api.call(
          attach ? "attach_asset_scope" : "detach_asset_scope",
          { asset_id: saved.asset_id, scope_id: id },
          true,
        );
        if (attach) applied.add(id);
        else applied.delete(id);
        setSavedScopes([...applied]);
      }
      done("资产已保存");
    } catch (e) {
      if (assigning) {
        setPartial(true);
        refresh();
      }
      setConflict(e instanceof Error && e.message === "revision_conflict");
      setError((assigning ? "资产已存在，部分范围尚未保存。请重试。" : "") + problem(e));
    } finally {
      setBusy(false);
    }
  }
  const title = !editing ? "资产详情" : current || asset ? "编辑资产" : "新建资产";
  return (
    <Panel title={title} busy={busy} dismiss={dismiss}>
      <form onSubmit={save}>
        <section>
          {loading ? (
            <output>正在加载…</output>
          ) : loadError ? (
            <div role="alert" className="ma-alert">
              {loadError}
              <button type="button" className="ma-flat" onClick={() => setRetry((n) => n + 1)}>
                重试
              </button>
            </div>
          ) : (
            <fieldset disabled={busy}>
              {!editing && current ? (
                <>
                  <AssetOverview item={current} schema={description} manual={manual} />
                  {description && (
                    <AssetResources
                      api={api}
                      assetId={current.asset_id}
                      revision={current.revision}
                      writable={writable && !locked}
                      setBusy={setBusy}
                      problem={problem}
                      onSave={(revision) => {
                        setCurrent({ ...current, revision });
                        refresh();
                      }}
                    />
                  )}
                </>
              ) : (
                <>
                  <label className="ma-field">
                    资产名称
                    <input
                      required
                      value={name}
                      maxLength={150}
                      placeholder="输入名称"
                      onChange={(e) => setName(e.target.value)}
                    />
                  </label>
                  {current || manual ? (
                    <label className="ma-field">
                      声明 ID
                      <input
                        value={definition}
                        readOnly={!!current}
                        placeholder="输入工作流声明 UUID"
                        pattern="[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
                        onChange={(e) => setDefinition({ definition_id: e.target.value })}
                        required
                      />
                    </label>
                  ) : (
                    <label className="ma-field">
                      工作流声明
                      <select
                        required
                        value={definition}
                        disabled={!definitions.length}
                        onChange={(e) => setDefinition({ definition_id: e.target.value })}
                      >
                        <option value="">{definitions.length ? "选择已登记的声明" : "暂无可用声明"}</option>
                        {definitions.map((d) => (
                          <option value={d.definition_id} key={d.definition_id}>
                            {d.key} · {d.root_message}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {manual && !current && <p className="ma-hint">未配置工作流连接，请填写已登记的声明 ID。</p>}
                  {!current && !manual && !definitions.length && (
                    <p className="ma-hint">请先在工作流服务登记声明，然后重新打开此面板。</p>
                  )}
                  {current && (
                    <p className="ma-hint">
                      资产 ID　{current.asset_id}　·　修订 {current.revision}
                    </p>
                  )}
                </>
              )}
              {awaitingSchema &&
                (schemaError ? (
                  <div className="ma-alert" role="alert">
                    {schemaError}
                    <button
                      type="button"
                      className="ma-flat"
                      onClick={() => setDefinition({ definition_id: definition })}
                    >
                      重试读取声明
                    </button>
                  </div>
                ) : (
                  <p className="ma-hint">正在读取声明…</p>
                ))}
              {description && !locked && (
                <ProfileSheet
                  key={description.definition_id}
                  schema={description}
                  text={text}
                  editing={editing}
                  showDefinition={!!current}
                  onChange={setText}
                />
              )}
              {locked ? (
                <div role="alert" className="ma-alert">
                  {precisionWarning}
                </div>
              ) : (
                <label className="ma-field">
                  <span>
                    <Code2 />
                    资产资料（JSON）
                  </span>
                  <textarea
                    aria-label="资产资料（JSON）"
                    spellCheck={false}
                    readOnly={!editing}
                    value={text}
                    rows={9}
                    onChange={(e) => setText(e.target.value)}
                  />
                </label>
              )}
              {editing && <p className="ma-hint">完整资料包含表单字段和扩展字段，最多 64 KiB。</p>}
              <fieldset className="ma-members">
                <legend>所属范围</legend>
                {scopes
                  .filter((s) => editing || chosen.includes(s.scope_id))
                  .map((s) => (
                    <label className="ma-choice" key={s.scope_id}>
                      <input
                        type="checkbox"
                        disabled={!editing}
                        checked={chosen.includes(s.scope_id)}
                        onChange={() => toggle(s.scope_id)}
                      />
                      <span>{s.name}</span>
                    </label>
                  ))}
                {(!scopes.length || (!editing && !chosen.length)) && (
                  <p className="ma-hint">{editing ? "暂无范围，可稍后创建并关联。" : "未分类"}</p>
                )}
              </fieldset>
            </fieldset>
          )}
          {error && (
            <div ref={alertRef} className="ma-alert" role="alert">
              <AlertCircle />
              {error}
              {conflict && asset && (
                <button
                  type="button"
                  className="ma-flat"
                  onClick={() => {
                    if (window.confirm("载入最新版本将替换未保存的资料，继续吗？")) setRetry((n) => n + 1);
                  }}
                >
                  载入最新版本
                </button>
              )}
            </div>
          )}
        </section>
        <footer>
          <button type="button" className="ma-secondary" disabled={busy} onClick={dismiss}>
            {editing ? "取消" : "关闭"}
          </button>
          {writable &&
            !loading &&
            !loadError &&
            !locked &&
            (editing || !awaitingSchema) &&
            (editing ? (
              <button
                type="submit"
                className="ma-primary"
                disabled={
                  busy ||
                  awaitingSchema ||
                  conflict ||
                  !name.trim() ||
                  !definition.trim() ||
                  (!changedText && !changedScopes)
                }
              >
                <Check />
                {busy ? "正在保存…" : partial ? "重试保存" : current ? "保存修改" : "保存资产"}
              </button>
            ) : (
              <button type="button" className="ma-primary" disabled={busy} onClick={() => setEditing(true)}>
                <Pencil />
                编辑资产
              </button>
            ))}
        </footer>
      </form>
    </Panel>
  );
}
