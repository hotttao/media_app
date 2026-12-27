import { ChevronRight, Files, ShoppingBag, UserRound } from "lucide-react";
import { scopeColor } from "../../AssetArt";
import type { Summary } from "../../AssetEditor";
import { AssetCover } from "../../AssetResources";
import type { Catalog } from "../../api";
import { type Definition, category } from "../../profile";

export function AssetList({
  api,
  items,
  onSelect,
  list,
  definitions,
  scopeNames,
}: {
  api: Catalog;
  items: Summary[];
  onSelect: (item: Summary) => void;
  list: boolean;
  definitions: Definition[];
  scopeNames: Map<string, string>;
}) {
  const labels = new Map(definitions.map((d) => [d.definition_id, category(d.key)]));
  return (
    <div className={list ? "ma-list" : "ma-grid media-library-grid"}>
      {items.map((item) => {
        const label = labels.get(item.definition_id);
        const Icon = label === "商品" ? ShoppingBag : label === "虚拟人物" ? UserRound : Files;
        return (
          <article key={item.asset_id}>
            <button type="button" aria-label={item.name} className="ma-card" onClick={() => onSelect(item)}>
              <AssetCover api={api} assetId={item.asset_id} resourceId={label ? (item.cover_id ?? "") : ""} />
              <span className="media-kind">
                <Icon />
                {label ?? "资产"}
              </span>
              <span className="ma-card-copy">
                <strong title={item.name}>{item.name}</strong>
                <span className="ma-tags">
                  {!item.scope_ids.length && <span>未分类</span>}
                  {item.scope_ids.slice(0, 2).map((id) => (
                    <span key={id} title={scopeNames.get(id)}>
                      <i style={{ backgroundColor: scopeColor(id) }} />
                      {scopeNames.get(id) ?? "其他范围"}
                    </span>
                  ))}
                  {item.scope_ids.length > 2 && <span>+{item.scope_ids.length - 2}</span>}
                </span>
              </span>
              <ChevronRight />
            </button>
          </article>
        );
      })}
    </div>
  );
}
