export type Definition = { definition_id: string; key: string; root_message: string; digest: string };
export type Field = { name: string; type: string; path: number[]; repeated: boolean };
export type Description = Definition & { fields: Field[]; truncated: boolean };
export type Profile = Record<string, unknown>;

export function category(key: string) {
  switch (key.toLowerCase()) {
    case "product":
    case "products":
    case "商品":
      return "商品";
    case "virtual_ip":
    case "virtual-ip":
    case "virtualip":
    case "persona":
    case "人物":
      return "虚拟人物";
    default:
      return key;
  }
}

export function unsafe(value: unknown): boolean {
  if (typeof value === "number")
    return !Number.isFinite(value) || (Number.isInteger(value) && !Number.isSafeInteger(value));
  return !!value && typeof value === "object" && Object.values(value).some(unsafe);
}

function object(value: unknown): value is Profile {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

export function parseProfile(text: string) {
  try {
    const value: unknown = JSON.parse(text);
    if (object(value) && !unsafe(value)) return value;
  } catch {
    // Keep raw, incomplete input intact while the JSON editor has focus.
  }
}

export function readField(value: Profile, field: Field): unknown {
  const keys = field.name.split(".");
  let item: unknown = value;
  for (const key of keys) {
    if (item === undefined) return;
    if (!object(item)) return null;
    item = Object.hasOwn(item, key) ? item[key] : undefined;
  }
  return item;
}

export function changeField(value: Profile, field: Field, next: unknown) {
  const keys = field.name.split(".");
  const result = { ...value };
  let parent = result;
  for (const key of keys.slice(0, -1)) {
    const old = Object.hasOwn(parent, key) ? parent[key] : undefined;
    if (old !== undefined && !object(old)) return value;
    const child = { ...old };
    Object.defineProperty(parent, key, {
      value: child,
      configurable: true,
      enumerable: true,
      writable: true,
    });
    parent = child;
  }
  const key = keys[keys.length - 1];
  if (next === undefined) delete parent[key];
  else
    Object.defineProperty(parent, key, { value: next, configurable: true, enumerable: true, writable: true });
  return result;
}

// Never coerce unknown or conflicting values. Message containers, repeated
// ancestors and scalar types without a lossless editor stay in the JSON view.
export function editableFields(fields: Field[], profile: Profile) {
  const byName = new Map(fields.map((f) => [f.name, f]));
  return fields.filter((f) => {
    const parts = f.name.split(".");
    if (parts.length !== f.path.length) return false;
    for (let i = 1; i < parts.length; i++) {
      const parent = byName.get(parts.slice(0, i).join("."));
      if (!parent || parent.repeated || parent.path.join(".") !== f.path.slice(0, i).join(".")) return false;
    }
    const v = readField(profile, f);
    if (f.repeated)
      return (
        f.type === "string" &&
        (v === undefined || (Array.isArray(v) && v.every((x) => typeof x === "string" && !/[\r\n]/.test(x))))
      );
    if (f.type === "string") return v === undefined || typeof v === "string";
    if (f.type === "bool") return v === undefined || typeof v === "boolean";
    if (["int32", "int64", "double", "float"].includes(f.type))
      return v === undefined || typeof v === "number";
    return false;
  });
}
