import type { LucideIcon } from "lucide-react";
import { useState } from "react";
import { type Field, type Profile, readField } from "../../profile";
import { DetailField, DetailFieldGrid, DetailSection } from "./detail-layout";

export type ProfileProps = {
  fields: Field[];
  value: Profile;
  editing: boolean;
  onChange: (field: Field, next: unknown) => void;
};
export type Control = {
  field: Field;
  label: string;
  rows?: number;
  tags?: boolean;
  gender?: boolean;
};

// Retain trailing separators while typing. Only the edited key changes, and the
// raw JSON view sees the parsed array immediately, even before blur or submit.
function ListField({
  id,
  value,
  tags,
  onChange,
}: { id: string; value: string[]; tags?: boolean; onChange: (next: string[]) => void }) {
  const [draft, setDraft] = useState<string>();
  const comma = tags && !value.some((item) => /[,，]/.test(item));
  const props = {
    id,
    value: draft ?? value.join(comma ? ", " : "\n"),
    onBlur: () => setDraft(undefined),
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const text = e.target.value;
      setDraft(text);
      onChange(
        text
          .split(comma ? /[,，]/ : /\n/)
          .map((x) => x.trim())
          .filter(Boolean),
      );
    },
  };
  return comma ? (
    <input {...props} placeholder="多个标签用逗号分隔" />
  ) : (
    <textarea {...props} rows={3} placeholder="每行一项" />
  );
}

function Input({
  control,
  value,
  onChange,
}: { control: Control; value: unknown; onChange: (next: unknown) => void }) {
  const { field, rows, gender, tags } = control;
  const id = `profile-${field.name}`;
  if (field.repeated)
    return <ListField id={id} tags={tags} value={(value as string[]) ?? []} onChange={onChange} />;
  const text = value === undefined ? "" : String(value);
  if (field.type === "bool")
    return (
      <select
        id={id}
        value={text}
        onChange={(e) => onChange(e.target.value === "" ? undefined : e.target.value === "true")}
      >
        <option value="">未选择</option>
        <option value="true">是</option>
        <option value="false">否</option>
      </select>
    );
  if (field.type !== "string") {
    const integer = field.type.startsWith("int");
    const int32 = field.type === "int32";
    return (
      <input
        id={id}
        type="number"
        step={integer ? 1 : "any"}
        min={int32 ? -2147483648 : Number.MIN_SAFE_INTEGER}
        max={int32 ? 2147483647 : Number.MAX_SAFE_INTEGER}
        value={text}
        onChange={(e) => onChange(e.target.value === "" ? undefined : Number(e.target.value))}
      />
    );
  }
  if (gender && ["", "FEMALE", "MALE", "OTHER"].includes(text))
    return (
      <select id={id} value={text} onChange={(e) => onChange(e.target.value || undefined)}>
        <option value="">请选择</option>
        <option value="FEMALE">女</option>
        <option value="MALE">男</option>
        <option value="OTHER">其他</option>
      </select>
    );
  return rows || text.includes("\n") ? (
    <textarea id={id} rows={rows ?? 3} value={text} onChange={(e) => onChange(e.target.value)} />
  ) : (
    <input id={id} value={text} onChange={(e) => onChange(e.target.value)} />
  );
}

export function FieldGroup({
  title,
  icon,
  controls,
  value,
  editing,
  onChange,
}: ProfileProps & { title: string; icon: LucideIcon; controls: Control[] }) {
  if (!controls.length) return null;
  return (
    <DetailSection title={title} icon={icon}>
      {editing ? (
        <div className="media-form-fields">
          {controls.map((control) => {
            const { field, label } = control;
            return (
              <label
                htmlFor={`profile-${field.name}`}
                key={field.name}
                className="ma-field"
                title={field.name}
              >
                {label}
                <Input
                  control={control}
                  value={readField(value, field)}
                  onChange={(next) => onChange(field, next)}
                />
              </label>
            );
          })}
        </div>
      ) : (
        <DetailFieldGrid>
          {controls.map(({ field, label }) => {
            const v = readField(value, field);
            return (
              <DetailField key={field.name} label={label}>
                {Array.isArray(v)
                  ? v.join(" · ")
                  : typeof v === "boolean"
                    ? v
                      ? "是"
                      : "否"
                    : String(v ?? "")}
              </DetailField>
            );
          })}
        </DetailFieldGrid>
      )}
    </DetailSection>
  );
}
