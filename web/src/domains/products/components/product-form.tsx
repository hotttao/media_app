// From ui_workflow/src/domains/products/components/product-form.tsx.
// Keep product information and generation inputs, including the two distinct
// list formats. Storage paths and extensions have no upload API here.
import { PackageOpen, Sparkles } from "lucide-react";
import { type Control, FieldGroup, type ProfileProps } from "../../../foundation/components/profile-fields";

export function ProductForm(props: ProfileProps) {
  const info: Control[] = [];
  const generation: Control[] = [];
  const labels = [
    ["name", "商品名称", 0],
    ["description", "商品描述", 3],
    ["target_audience", "目标受众", 3],
    ["product_details", "商品详情", 6],
  ] as const;
  for (const [name, label, rows] of labels) {
    const field = props.fields.find((f) => f.name === name && f.type === "string" && !f.repeated);
    if (field) info.push({ field, label, rows });
  }
  for (const field of props.fields) {
    if (field.type !== "string" || !field.repeated) continue;
    if (field.name === "display_actions") generation.push({ field, label: "展示动作" });
    if (field.name === "tags") generation.push({ field, label: "标签", tags: true });
  }
  const rest = props.fields.filter((field) => ![...info, ...generation].some((c) => c.field === field));
  return (
    <>
      <FieldGroup {...props} title="商品信息" icon={PackageOpen} controls={info} />
      <FieldGroup {...props} title="生成偏好" icon={Sparkles} controls={generation} />
      <FieldGroup
        {...props}
        title="其他声明字段"
        icon={PackageOpen}
        controls={rest.map((field) => ({ field, label: field.name }))}
      />
    </>
  );
}
