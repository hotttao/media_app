import { ArrowRight, Network, Plus, X } from "lucide-react";
import { useEffect, useState } from "react";
import { Panel, type Scope, type Summary, problem } from "./AssetEditor";
import type { Catalog } from "./api";

type Category = { category_id: string; parent_id?: string; taxonomy: string; name: string; revision: number };
type Mapping = { category_id: string; coverage: string };
type Borrow = { scope_id: string; purpose: string };
type Group = Scope & { enabled: boolean; revision: number; categories: Mapping[]; borrows: Borrow[] };
type Rule = {
  within_scope?: string;
  target_kind: string;
  target_id: string;
  purpose: string;
  effect: string;
};
type Rules = { subject_kind: string; subject_id: string; version?: string; revision: number; rules: Rule[] };
type Release = { workflow_id: string; version_id: string; revision: number; status: string; name: string };
type Candidate = {
  subject_kind: string;
  subject_id: string;
  version?: string;
  name: string;
  reasons: string[];
  verification: string;
};
type Results = { items: Candidate[]; next_after: string; truncated: boolean; unverified: boolean };
type Directory = {
  groups: Group[];
  categories: Category[];
  applications: Rules[];
  assets: Summary[];
  releases: Release[];
  warning?: string;
};
type Mutate = (tool: string, input: object) => Promise<void>;
type EditorProps = { data: Directory; save: Mutate; writable: boolean };
type Option = [string, string];

function Options({ items }: { items: Option[] }) {
  return (
    <>
      {items.map(([id, label]) => (
        <option key={id} value={id}>
          {label}
        </option>
      ))}
    </>
  );
}
function path(c: Category, all: Category[]) {
  const parts = [c.name];
  let parent = c.parent_id;
  while (parent && parts.length <= all.length) {
    const p = all.find((x) => x.category_id === parent);
    if (!p) break;
    parts.unshift(p.name);
    parent = p.parent_id;
  }
  return [c.taxonomy, ...parts].join(" / ");
}
function targets(data: Directory, kind: string): Option[] {
  if (kind === "category") return data.categories.map((c) => [c.category_id, path(c, data.categories)]);
  if (kind === "asset") return data.assets.map((a) => [a.asset_id, `${a.name} · ${a.asset_id.slice(0, 8)}`]);
  return data.groups.map((g) => [g.scope_id, g.name + (g.enabled ? "" : " · 已停用")]);
}
function names(data: Directory, kind: string, id: string) {
  return targets(data, kind).find(([key]) => key === id)?.[1] ?? "不可用";
}
function Remove({ remove }: { remove: () => void }) {
  return (
    <button type="button" className="ma-icon" aria-label="移除规则" onClick={remove}>
      <X />
    </button>
  );
}
function Save({ label = "保存规则", disabled = false }: { label?: string; disabled?: boolean }) {
  return (
    <button type="submit" className="ma-primary" disabled={disabled}>
      {label}
    </button>
  );
}
function Tree({ data, save, writable }: EditorProps) {
  const [taxonomy, setTaxonomy] = useState(data.categories[0]?.taxonomy ?? "");
  const [id, setId] = useState("");
  const [parent, move] = useState("");
  const [name, rename] = useState("");
  const siblings = data.categories.filter((c) => c.taxonomy === taxonomy.trim());
  function edit(c?: Category) {
    setId(c?.category_id ?? "");
    rename(c?.name ?? "");
    move(c?.parent_id ?? "");
    if (c) setTaxonomy(c.taxonomy);
  }
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save("save_category", {
          category_id: id || undefined,
          name: name.trim(),
          parent_id: parent || undefined,
          taxonomy: taxonomy.trim(),
          expected_revision: siblings[0]?.revision ?? 0,
        });
      }}
    >
      <section>
        <h3>分类目录</h3>
        {data.categories.length === 0 && (
          <p className="ma-hint">先建立一个体系和顶层分类，例如「电商」下的「饮料」。</p>
        )}
        {data.categories.map((c) => (
          <div key={c.category_id} className="ma-rule">
            <span>{path(c, data.categories)}</span>
            {writable && (
              <button type="button" className="ma-flat" onClick={() => edit(c)}>
                编辑
              </button>
            )}
          </div>
        ))}
        {writable && (
          <div className="ma-block">
            <div className="ma-row">
              <strong>{id ? "修改分类" : "新建分类"}</strong>
              {id && (
                <button className="ma-flat" type="button" onClick={() => edit()}>
                  切换到新建
                </button>
              )}
            </div>
            <label className="ma-field">
              分类体系
              <input
                list="ma-taxonomies"
                required
                value={taxonomy}
                disabled={!!id}
                maxLength={150}
                placeholder="例如 电商"
                onChange={(e) => {
                  setTaxonomy(e.target.value);
                  move("");
                }}
              />
            </label>
            <datalist id="ma-taxonomies">
              {[...new Set(data.categories.map((c) => c.taxonomy))].map((t) => (
                <option value={t} key={t}>
                  {t}
                </option>
              ))}
            </datalist>
            <label className="ma-field">
              上级分类
              <select value={parent} onChange={(e) => move(e.target.value)}>
                <option value="">顶层分类</option>
                {siblings
                  .filter((c) => c.category_id !== id)
                  .map((c) => (
                    <option key={c.category_id} value={c.category_id}>
                      {path(c, data.categories)}
                    </option>
                  ))}
              </select>
            </label>
            <label className="ma-field">
              分类名称
              <input
                required
                maxLength={150}
                value={name}
                placeholder="例如 碳酸饮料"
                onChange={(e) => rename(e.target.value)}
              />
            </label>
            <Save label="保存分类" disabled={!name.trim() || !taxonomy.trim()} />
          </div>
        )}
      </section>
    </form>
  );
}

function Purpose({ value, change }: { value: string; change: (s: string) => void }) {
  return (
    <label className="ma-field">
      用途
      <input value={value} maxLength={150} placeholder="例如 特写" onChange={(e) => change(e.target.value)} />
    </label>
  );
}

function GroupEditor({ data, save, writable, scope }: EditorProps & { scope: Group }) {
  const [enabled, enable] = useState(scope.enabled);
  const [categories, mapTo] = useState(scope.categories);
  const [borrows, borrow] = useState(scope.borrows);
  const [category, selectCategory] = useState("");
  const [coverage, setCoverage] = useState("self");
  const [target, setTarget] = useState("");
  const [purpose, setPurpose] = useState("特写");
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save("save_scope_rules", {
          scope_id: scope.scope_id,
          expected_revision: scope.revision,
          enabled,
          categories,
          borrows,
        });
      }}
    >
      <section>
        <label className="ma-choice">
          <input
            type="checkbox"
            checked={enabled}
            disabled={!writable}
            onChange={(e) => enable(e.target.checked)}
          />
          启用候选检索
        </label>
        <h3>分类映射</h3>
        {categories.map((c) => (
          <div key={c.category_id} className="ma-rule">
            <span>
              {names(data, "category", c.category_id)} · {c.coverage === "self" ? "仅本级" : "含下级"}
            </span>
            {writable && <Remove remove={() => mapTo(categories.filter((x) => x !== c))} />}
          </div>
        ))}
        {writable && (
          <div className="ma-block">
            <div className="ma-row">
              <label className="ma-field">
                映射分类
                <select value={category} onChange={(e) => selectCategory(e.target.value)}>
                  <option value="">选择分类</option>
                  <Options
                    items={targets(data, "category").filter(
                      ([id]) => !categories.some((c) => c.category_id === id),
                    )}
                  />
                </select>
              </label>
              <label className="ma-field">
                覆盖层级
                <select value={coverage} onChange={(e) => setCoverage(e.target.value)}>
                  <option value="self">仅本级</option>
                  <option value="subtree">含下级</option>
                </select>
              </label>
              <button
                type="button"
                className="ma-secondary"
                disabled={!category}
                onClick={() => {
                  mapTo([...categories, { category_id: category, coverage }]);
                  selectCategory("");
                }}
              >
                <Plus />
                添加映射
              </button>
            </div>
          </div>
        )}
        <h3>单向借用</h3>
        <p className="ma-hint">本范围可以按指定用途借用其他范围。借用不会修改资产归属。</p>
        {borrows.map((b) => (
          <div className="ma-rule" key={b.scope_id + b.purpose}>
            <span>
              {scope.name} → {names(data, "scope", b.scope_id)} · {b.purpose}
            </span>
            {writable && <Remove remove={() => borrow(borrows.filter((x) => x !== b))} />}
          </div>
        ))}
        {writable && (
          <div className="ma-block">
            <div className="ma-row">
              <label className="ma-field">
                借用范围
                <select value={target} onChange={(e) => setTarget(e.target.value)}>
                  <option value="">选择其他范围</option>
                  <Options items={targets(data, "scope").filter(([id]) => id !== scope.scope_id)} />
                </select>
              </label>
              <Purpose value={purpose} change={setPurpose} />
              <button
                type="button"
                className="ma-secondary"
                disabled={
                  !purpose.trim() ||
                  !target ||
                  borrows.some((b) => b.purpose === purpose.trim() && b.scope_id === target)
                }
                onClick={() => {
                  borrow([...borrows, { scope_id: target, purpose: purpose.trim() }]);
                  setTarget("");
                }}
              >
                <Plus />
                添加借用
              </button>
            </div>
          </div>
        )}
      </section>
      {writable && (
        <footer>
          <Save label="保存范围规则" />
        </footer>
      )}
    </form>
  );
}
const effects: Record<string, string> = {
  include: "适用",
  exclude: "排除",
  exclusive: "实例专属",
  general: "上级通用",
};
function Applicability({
  data,
  save,
  writable,
  subject,
  version,
}: EditorProps & { subject: string; version?: string }) {
  const kind = version ? "workflow" : "asset";
  const current = data.applications.find(
    (x) => x.subject_kind === kind && x.subject_id === subject && x.version === version,
  );
  const [rules, setRules] = useState(current?.rules ?? []);
  const [within, scope] = useState("");
  const [target, setTarget] = useState("");
  const [type, setType] = useState("scope");
  const [purpose, setPurpose] = useState("特写");
  const [effect, setEffect] = useState("include");
  const rule: Rule = {
    target_kind: type,
    target_id: target,
    purpose: purpose.trim(),
    effect,
    within_scope: within || undefined,
  };
  const duplicate = rules.some(
    (r) =>
      r.target_kind === type &&
      r.target_id === target &&
      r.effect === effect &&
      r.purpose === purpose.trim() &&
      r.within_scope === rule.within_scope,
  );
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save("save_applicability", {
          subject_kind: kind,
          subject_id: subject,
          version,
          expected_revision: current?.revision ?? 0,
          rules,
        });
      }}
    >
      <section>
        <p className="ma-hint">排除优先。实例专属只命中指定资产。上级通用可补充下级分类的候选。</p>
        {rules.map((r, i) => (
          <div key={[r.target_id, r.effect, r.purpose, r.within_scope].join("/")} className="ma-rule">
            <span>
              {effects[r.effect]} · {names(data, r.target_kind, r.target_id)}
              <br />
              {r.purpose} · {r.within_scope ? names(data, "scope", r.within_scope) : "全部获准范围"}
            </span>
            {writable && <Remove remove={() => setRules(rules.filter((_, n) => i !== n))} />}
          </div>
        ))}
        {!rules.length && <p className="ma-hint">当前没有适用规则。</p>}
        {writable && (
          <div className="ma-block">
            <div className="ma-row">
              <label className="ma-field">
                适用目标
                <select
                  value={type}
                  onChange={(e) => {
                    setType(e.target.value);
                    setTarget("");
                    setEffect("include");
                  }}
                >
                  <option value="scope">范围</option>
                  <option value="category">分类</option>
                  <option value="asset">资产实例</option>
                </select>
              </label>
              <label className="ma-field">
                指定对象
                <select value={target} onChange={(e) => setTarget(e.target.value)}>
                  <option value="">请选择</option>
                  <Options items={targets(data, type)} />
                </select>
              </label>
            </div>
            <div className="ma-row">
              <Purpose value={purpose} change={setPurpose} />
              <label className="ma-field">
                匹配规则
                <select value={effect} onChange={(e) => setEffect(e.target.value)}>
                  {Object.entries(effects)
                    .filter(([key]) =>
                      key === "general" ? type === "category" : key === "exclusive" ? type === "asset" : true,
                    )
                    .map(([k, v]) => (
                      <option value={k} key={k}>
                        {v}
                      </option>
                    ))}
                </select>
              </label>
            </div>
            <label className="ma-field">
              生效范围
              <select value={within} onChange={(e) => scope(e.target.value)}>
                <option value="">全部获准范围</option>
                <Options items={targets(data, "scope")} />
              </select>
            </label>
            <button
              type="button"
              className="ma-secondary"
              disabled={duplicate || !purpose.trim() || !target}
              onClick={() => {
                setRules([...rules, rule]);
                setTarget("");
              }}
            >
              <Plus />
              添加规则
            </button>
          </div>
        )}
      </section>
      {writable && (
        <footer>
          <Save label="保存适用规则" />
        </footer>
      )}
    </form>
  );
}

function RulesTab(props: EditorProps & { tab: string }) {
  const { data, tab } = props;
  const [id, setID] = useState("");
  const [kind, setKind] = useState("asset");
  const scope = data.groups.find((g) => g.scope_id === id) ?? data.groups[0];
  const version = data.releases.find((x) => x.version_id === id);
  return (
    <>
      <div className="ma-select-source">
        {tab === "范围规则" ? (
          <label className="ma-field">
            来源范围
            <select value={scope?.scope_id ?? ""} onChange={(e) => setID(e.target.value)}>
              <Options items={targets(data, "scope")} />
            </select>
          </label>
        ) : (
          <>
            <div className="ma-row">
              <label className="ma-field">
                候选类型
                <select
                  value={kind}
                  onChange={(e) => {
                    setKind(e.target.value);
                    setID("");
                  }}
                >
                  <option value="asset">资产</option>
                  <option value="workflow">工作流版本</option>
                </select>
              </label>
              <label className="ma-field">
                候选对象
                <select value={id} onChange={(e) => setID(e.target.value)}>
                  <option value="">选择对象</option>
                  {kind === "asset" ? (
                    <Options items={targets(data, "asset")} />
                  ) : (
                    data.releases.map((r) => (
                      <option key={r.version_id} value={r.version_id}>
                        {r.name} · 修订 {r.revision} · {r.version_id.slice(0, 8)}{" "}
                        {r.status === "published" ? "" : "（已撤下）"}
                      </option>
                    ))
                  )}
                </select>
              </label>
            </div>
            {kind === "workflow" && (
              <p className="ma-hint">
                {data.warning ?? (version?.version_id || "流程按发布版本关联，换版后需要单独设置。")}
              </p>
            )}
          </>
        )}
      </div>
      {tab === "范围规则" ? (
        scope ? (
          <GroupEditor {...props} scope={scope} key={scope.scope_id} />
        ) : (
          <section>请在资产库侧栏先创建范围。</section>
        )
      ) : (
        id && (
          <Applicability
            {...props}
            key={id}
            subject={version?.workflow_id ?? id}
            version={version?.version_id}
          />
        )
      )}
    </>
  );
}

function SearchTab({
  data,
  api,
  initial,
  choose,
}: { data: Directory; api: Catalog; initial: string[]; choose: (item: Summary) => void }) {
  const [ids, select] = useState(
    initial.filter((id) => data.groups.some((g) => g.scope_id === id && g.enabled)),
  );
  const [purpose, setPurpose] = useState("特写");
  const [id, asset] = useState("");
  const [result, setResult] = useState<Results>();
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  async function query(after?: string) {
    wait(true);
    fail("");
    try {
      const page = await api.call<Results>("discover_candidates", {
        scope_ids: ids,
        purpose: purpose.trim(),
        asset_id: id || undefined,
        limit: 10,
        after,
      });
      setResult({ ...page, items: after && result ? [...result.items, ...page.items] : page.items });
    } catch (e) {
      fail(problem(e));
    } finally {
      wait(false);
    }
  }
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void query();
      }}
    >
      <section>
        <fieldset
          disabled={busy}
          onChange={() => {
            setResult(undefined);
            fail("");
          }}
        >
          <legend>检索范围</legend>
          <div className="ma-row">
            {data.groups
              .filter((g) => g.enabled)
              .map((g) => (
                <label className="ma-choice" key={g.scope_id}>
                  <input
                    type="checkbox"
                    checked={ids.includes(g.scope_id)}
                    onChange={(e) =>
                      select(e.target.checked ? [...ids, g.scope_id] : ids.filter((id) => id !== g.scope_id))
                    }
                  />
                  {g.name}
                </label>
              ))}
          </div>
          {!data.groups.some((g) => g.enabled) && <p className="ma-hint">请先创建或启用范围。</p>}
          <div className="ma-row">
            <Purpose value={purpose} change={setPurpose} />
            <label className="ma-field">
              资产实例
              <select value={id} onChange={(e) => asset(e.target.value)}>
                <option value="">不限实例</option>
                <Options items={targets(data, "asset")} />
              </select>
            </label>
          </div>
          <Save
            label={busy ? "检索中…" : "检索候选"}
            disabled={!ids.length || ids.length > 16 || !purpose.trim()}
          />
        </fieldset>
        {error && (
          <p role="alert" className="ma-alert">
            {error}
          </p>
        )}
        {result && (
          <>
            {(result.truncated || result.unverified) && (
              <p role="alert" className="ma-alert">
                仅返回部分结果。仍有范围未展开或版本未核验，无法判断其他候选是否存在。
              </p>
            )}
            {!result.items.length && <p className="ma-hint">本页没有可见候选。</p>}
            {result.items.map((c) => {
              const item = data.assets.find((a) => a.asset_id === c.subject_id);
              return (
                <div className="ma-block" key={[c.subject_kind, c.subject_id, c.version].join("/")}>
                  <div className="ma-row">
                    <strong>{c.name}</strong>
                    {c.subject_kind === "asset" && item ? (
                      <button type="button" className="ma-flat" onClick={() => choose(item)}>
                        打开资产
                        <ArrowRight />
                      </button>
                    ) : (
                      <span>
                        {c.verification === "published"
                          ? "已发布，执行前核验"
                          : c.verification === "retired"
                            ? "已撤下"
                            : "待核验"}
                      </span>
                    )}
                  </div>
                  {c.version && <p className="ma-hint">流程版本　{c.version}</p>}
                  {c.reasons.map((text) => (
                    <p key={text} className="ma-hint" title={text}>
                      {text.replace(/ \([a-f0-9-]{36}\)$/, "")}
                    </p>
                  ))}
                </div>
              );
            })}
            {result.next_after && (
              <button
                className="ma-secondary"
                type="button"
                disabled={busy}
                onClick={() => query(result.next_after)}
              >
                更多候选
              </button>
            )}
          </>
        )}
      </section>
    </form>
  );
}
export function Discovery({
  api,
  assets,
  writable,
  initial,
  close,
  choose,
}: {
  api: Catalog;
  assets: Summary[];
  writable: boolean;
  initial: string[];
  close: () => void;
  choose: (item: Summary) => void;
}) {
  const [tab, open] = useState("候选检索");
  const [data, load] = useState<Directory>();
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  const [notice, tell] = useState("");
  const [revision, reload] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: reload after a write or manual refresh
  useEffect(() => {
    let active = true;
    load(undefined);
    fail("");
    Promise.all([
      api.list<Group>("list_scope_rules"),
      api.list<Category>("list_categories"),
      api.list<Rules>("list_applicability"),
    ])
      .then(([groups, categories, applications]) => {
        if (!active) return;
        groups.sort((a, b) => a.name.localeCompare(b.name));
        categories.sort((a, b) => path(a, categories).localeCompare(path(b, categories)));
        load({ groups, categories, applications, assets, releases: [] });
        api
          .list<Release>("list_asset_releases")
          .then((releases) => {
            if (active) load((d) => d && { ...d, releases });
          })
          .catch((e) => {
            if (active) load((d) => d && { ...d, warning: problem(e) });
          });
      })
      .catch((e) => {
        if (active) fail(problem(e));
      });
    return () => {
      active = false;
    };
  }, [api, assets, revision]);
  const save: Mutate = async (tool, input) => {
    if (busy || !writable) return;
    wait(true);
    fail("");
    tell("");
    try {
      await api.call(tool, input, true);
      tell("已保存");
      reload((n) => n + 1);
    } catch (e) {
      fail(problem(e));
    } finally {
      wait(false);
    }
  };
  const props = data && { data, save, writable };
  return (
    <Panel title="范围与发现" busy={busy} dismiss={close}>
      <div className="ma-tabs">
        {["候选检索", "分类目录", "范围规则", "适用规则"].map((t) => (
          <button
            type="button"
            aria-pressed={tab === t}
            key={t}
            disabled={busy}
            onClick={() => {
              open(t);
              tell("");
              fail("");
            }}
          >
            {t}
          </button>
        ))}
      </div>
      {error && (
        <div className="ma-alert" role="alert">
          {error}
          <button type="button" className="ma-flat" onClick={() => reload((n) => n + 1)}>
            重新加载
          </button>
        </div>
      )}
      {notice && <output className="ma-saved">{notice}</output>}
      {props ? (
        <div className="ma-discovery" aria-busy={busy}>
          {tab === "候选检索" ? (
            <SearchTab data={props.data} initial={initial} api={api} choose={choose} />
          ) : tab === "分类目录" ? (
            <Tree {...props} />
          ) : (
            <RulesTab key={tab} {...props} tab={tab} />
          )}
        </div>
      ) : (
        !error && (
          <section>
            <Network /> 正在加载范围…
          </section>
        )
      )}
    </Panel>
  );
}
