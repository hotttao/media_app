import assert from "node:assert/strict";
import test from "node:test";
import { category, changeField, editableFields, parseProfile, readField } from "../src/profile.ts";

const name = { name: "name", type: "string", path: [1], repeated: false };
const tags = { name: "tags", type: "string", path: [2], repeated: true };
const persona = { name: "persona_profile", type: "demo.Persona", path: [3], repeated: false };
const age = { name: "persona_profile.age", type: "int32", path: [3, 1], repeated: false };

test("categories use the declaration key, never a partial match or a default product", () => {
  assert.equal(category("product"), "商品");
  assert.equal(category("virtual_ip"), "虚拟人物");
  assert.equal(category("non_product"), "non_product");
});

test("edit only the declared field and preserve all extensions", () => {
  const original = { name: "苏打水", tags: ["饮料"], metadata: { week: 12, flags: [false, null, ""] } };
  assert.deepEqual(editableFields([name, tags], original), [name, tags]);
  const next = changeField(original, name, "青柠苏打水");
  assert.equal(original.name, "苏打水");
  assert.deepEqual(next, { ...original, name: "青柠苏打水" });
  assert.deepEqual(changeField({}, name, "小林"), { name: "小林" });
});

test("a nested persona change does not mutate siblings or discard zero", () => {
  const original = { persona_profile: { city: "杭州", age: 25 } };
  assert.deepEqual(editableFields([persona, age], original), [age]);
  const next = changeField(original, age, 0);
  assert.equal(readField(next, age), 0);
  assert.deepEqual(next, { persona_profile: { city: "杭州", age: 0 } });
  assert.deepEqual(changeField(next, age, undefined), { persona_profile: { city: "杭州" } });
  assert.equal(readField(original, age), 25);
});

test("incompatible shapes, unsupported types and repeated parents stay in JSON", () => {
  const original = { tags: [{}], name: 0, persona_profile: "not an object" };
  assert.deepEqual(editableFields([name, tags, persona, age], original), []);
  assert.deepEqual(changeField(original, age, 30), original);
  assert.deepEqual(editableFields([{ ...persona, repeated: true }, age], {}), []);
  assert.deepEqual(editableFields([persona, { ...age, path: [4, 1] }], {}), []);
  assert.deepEqual(editableFields([{ ...name, type: "bytes" }], {}), []);
});

test("unsafe or unfinished JSON cannot be reserialized by a form change", () => {
  for (const text of ['{"x":', "[]", "null", '{"x":[9007199254740993]}', '{"x":1e999}']) {
    assert.equal(parseProfile(text), undefined);
  }
});

test("field names that coincide with Object properties are ordinary JSON keys", () => {
  const field = { ...name, name: "__proto__" };
  assert.equal(readField({}, field), undefined);
  const next = changeField({}, field, "custom");
  assert.equal(JSON.stringify(next), '{"__proto__":"custom"}');
  assert.equal(Object.getPrototypeOf(next), Object.prototype);
});
