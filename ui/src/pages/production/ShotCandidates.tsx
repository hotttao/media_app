import { useState } from "react";
import type { Scope, Summary } from "../../AssetEditor";
import type { Catalog } from "../../api";
import { message } from "./model";

export type Release = {
  name: string;
  version_id: string;
  workflow_id: string;
  revision: number;
  definition_id?: string;
  status: string;
};

export type Group = Scope & { enabled: boolean };

type Candidate = {
  subject_kind: string;
  subject_id: string;
  version?: string;
  name: string;
  reasons: string[];
  verification: string;
};

type Results = { items: Candidate[]; next_after?: string; truncated: boolean; unverified: boolean };

export function matchesAsset(version: Release, asset: Summary | undefined) {
  return (
    !!asset?.definition_id &&
    !!asset.cover_id &&
    version.status === "published" &&
    version.definition_id === asset.definition_id
  );
}

export function ShotCandidates({
  api,
  asset,
  groups,
  releases,
  mode,
  choose,
}: {
  api: Catalog;
  asset: Summary;
  groups: Group[];
  releases: Release[];
  mode: string;
  choose: (value: string) => void;
}) {
  const [purpose, setPurpose] = useState("特写");
  const [selected, setSelected] = useState<string[]>();
  const [result, setResult] = useState<Results>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const enabled = groups.filter((g) => g.enabled);
  const ids = selected ?? enabled.filter((g) => asset.scope_ids?.includes(g.scope_id)).map((g) => g.scope_id);
  function reset() {
    setResult(undefined);
    setError("");
  }
  async function discover(after?: string) {
    setBusy(true);
    setError("");
    try {
      const page = await api.call<Results>("discover_candidates", {
        asset_id: asset.asset_id,
        purpose: purpose.trim(),
        scope_ids: ids,
        limit: 50,
        after,
      });
      const items = page.items.filter((c) => c.subject_kind === "workflow");
      setResult(
        after && result
          ? {
              ...page,
              items: [...result.items, ...items],
              truncated: result.truncated || page.truncated,
              unverified: result.unverified || page.unverified,
            }
          : { ...page, items },
      );
    } catch (err) {
      setResult(undefined);
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }
  const unknown = releases.some((r) => r.status === "published" && !r.definition_id);
  return (
    <div className="pr-candidates">
      <div className="pr-between">
        <strong>匹配工作流</strong>
        <small>按当前资产、范围和用途查找。选择后仅写入分镜草稿。</small>
      </div>
      <div className="pr-row">
        {enabled.map(({ scope_id: id, name }) => (
          <label key={id} className="pr-option">
            <input
              type="checkbox"
              checked={ids.includes(id)}
              disabled={busy}
              onChange={(e) => {
                reset();
                setSelected(e.target.checked ? [...ids, id] : ids.filter((v) => v !== id));
              }}
            />
            {name}
          </label>
        ))}
        {!enabled.length && <small>暂无启用的范围，可在「画面处理」中手动选择同类型的有效版本。</small>}
      </div>
      {enabled.length > 0 && (
        <div className="pr-row">
          <label>
            工作流用途
            <input
              maxLength={150}
              disabled={busy}
              value={purpose}
              onChange={(e) => {
                reset();
                setPurpose(e.target.value);
              }}
            />
          </label>
          <button
            type="button"
            className="ma-secondary"
            disabled={busy || !ids.length || ids.length > 16 || !purpose.trim()}
            onClick={() => void discover()}
          >
            {busy ? "检索中…" : "查找匹配版本"}
          </button>
          {(!ids.length || ids.length > 16) && <small>请选择 1 至 16 个范围。</small>}
        </div>
      )}
      {error && <small aria-live="polite">候选查询失败，仍可在上方手动选择。{error}</small>}
      {(unknown || result?.truncated || result?.unverified) && (
        <small aria-live="polite">
          {result?.truncated ? "范围展开已截断。" : ""}
          {unknown || result?.unverified ? "部分版本或声明待核验。" : ""}当前结果可能不完整。
        </small>
      )}
      {result?.items.map((c) => {
        const release = releases.find((r) => r.workflow_id === c.subject_id && r.version_id === c.version);
        const state =
          c.verification === "retired" || release?.status === "retired"
            ? "已撤下"
            : c.verification !== "published" || !release?.definition_id
              ? "待核验"
              : !matchesAsset(release, asset)
                ? "声明不匹配"
                : "";
        const value = `v:${c.version}`;
        return (
          <div key={c.version ?? c.subject_id} className="pr-between pr-match">
            <div>
              <strong>
                {release?.name ?? c.name}
                {release ? ` · 修订 ${release.revision}` : ""}
              </strong>
              <small>{c.reasons.join(" · ")}</small>
            </div>
            {state ? (
              <small>{state}</small>
            ) : (
              <button
                className="ma-secondary"
                type="button"
                disabled={busy || mode === value}
                onClick={() => choose(value)}
              >
                {mode === value ? "已选用" : "选用此版本"}
              </button>
            )}
          </div>
        );
      })}
      {result && !result.items.length && <small>已查范围内暂未命中工作流版本。</small>}
      {result?.next_after && (
        <button
          type="button"
          className="ma-secondary"
          disabled={busy}
          onClick={() => void discover(result.next_after)}
        >
          继续查找
        </button>
      )}
      {mode.startsWith("v:") && <small>该版本可能涉及外部设备或费用。只有批准后才会提交任务。</small>}
    </div>
  );
}
