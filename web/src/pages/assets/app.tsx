// ui_workflow/src/pages/materials/app.tsx used resource tabs in front of the
// library. Here each visible declaration is an independent category. Scope
// filters remain orthogonal and apply even after switching categories.
import { type Definition, category } from "../../profile";

export function AssetCategories({
  definitions,
  resource,
  changeResource,
}: {
  definitions: Definition[];
  resource: string;
  changeResource: (next: string) => void;
}) {
  const resources = [
    { id: "", label: "全部类型" },
    ...definitions.map((row) => ({ id: row.definition_id, label: category(row.key), key: row.key })),
  ];
  return (
    <nav className="media-subnav" aria-label="资料类型">
      {resources.map((r) => (
        <button
          type="button"
          key={r.id}
          aria-pressed={r.id === resource}
          onClick={() => changeResource(r.id)}
        >
          {r.label}
          {resources.some((other) => other.id !== r.id && other.label === r.label) && "key" in r
            ? ` · ${r.key}`
            : ""}
        </button>
      ))}
    </nav>
  );
}
