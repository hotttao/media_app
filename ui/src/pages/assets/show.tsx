import { Braces } from "lucide-react";
import { AssetArt } from "../../AssetArt";
import { ProductForm } from "../../domains/products/components/product-form";
import { VirtualIpForm } from "../../domains/virtual-ips/components/virtual-ip-form";
import { DetailField, DetailFieldGrid } from "../../foundation/components/detail-layout";
import { FieldGroup } from "../../foundation/components/profile-fields";
import { type Description, category, changeField, editableFields, parseProfile } from "../../profile";

export function ProfileSheet({
  schema,
  text,
  onChange,
  editing,
  showDefinition,
}: {
  schema: Description;
  text: string;
  onChange: (next: string) => void;
  editing: boolean;
  showDefinition: boolean;
}) {
  const value = parseProfile(text);
  if (!value) return <p className="ma-hint">请先检查下方的 JSON 对象和数字精度，再使用表单。</p>;
  const fields = editableFields(schema.fields, value);
  const kind = category(schema.key);
  const Form = kind === "商品" ? ProductForm : kind === "虚拟人物" ? VirtualIpForm : undefined;
  const props = {
    fields,
    editing,
    value,
    onChange: (field: (typeof fields)[number], next: unknown) => {
      onChange(JSON.stringify(changeField(value, field, next), null, 2));
    },
  };
  return (
    <>
      {showDefinition && (
        <p className="ma-hint">
          {schema.key} · {schema.root_message}
        </p>
      )}
      {Form ? (
        <Form {...props} />
      ) : (
        <FieldGroup
          {...props}
          title="声明字段"
          icon={Braces}
          controls={fields.map((field) => ({ field, label: field.name }))}
        />
      )}
      {schema.truncated && <p className="ma-hint">声明字段列表已截断。</p>}
      {!fields.length && <p className="ma-hint">此资料没有可直接编辑的声明字段。</p>}
    </>
  );
}

// The gallery verifies the image separately from this local business identity.
export function AssetOverview({
  item,
  schema,
  manual,
}: {
  item: { asset_id: string; name: string; definition_id: string; revision: number };
  schema?: Description;
  manual?: boolean;
}) {
  return (
    <div className="media-detail-grid">
      <AssetArt id={item.asset_id} />
      <div>
        <p className="ma-hint">
          {schema ? category(schema.key) : "资产"} · 修订 {item.revision}
        </p>
        <h2>{item.name}</h2>
      </div>
      <DetailFieldGrid>
        <DetailField label="资产 ID">{item.asset_id}</DetailField>
        {(schema || manual) && <DetailField label="声明 ID">{item.definition_id}</DetailField>}
      </DetailFieldGrid>
    </div>
  );
}
