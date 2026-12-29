import assert from "node:assert/strict";
import { test } from "node:test";
import { conversationResults, destination, workflowHash } from "../src/pages/workflows/model.ts";

const id = "bbd2e9e8-e617-4370-ba30-619070475c32";
const data = { workflow_id: id, revision: 1, ref: { kind: "workflow.draft", id, revision: 1 } };
const result = { results: [{ data }, { code: "not_found" }] };
const name = "media-workflow__create_workflow_draft";
const block = (options) => ({ type: "tool", tool: { name, id: "c1", result, isError: true, ...options } });
const decode = (...blocks) => conversationResults([{ role: "assistant", blocks }]);
const expected = [{ workflow_id: id, revision: 1 }];
test("route round-trips and rejects untrusted targets", () => {
  for (const segment of ["drafts", "releases", "jobs", "resources"]) {
    const url = `#workflows/${segment}/${id}`;
    assert.equal(workflowHash(destination(url)), url);
    for (const bad of [url.toUpperCase(), `${url}/execute`, `${url}?owner=abc`, url.replace(id, "../x")])
      assert.equal(destination(bad), undefined);
  }
  assert.equal(workflowHash({ kind: "draft", workflow_id: "../x" }), undefined);
  assert.equal(workflowHash({ kind: "run", job_id: id }), undefined);
});
test("only the known server's tools, matching calls, and valid reply items generate cards", () => {
  for (const options of [
    {},
    {
      name: "execute",
      input: { server: "media-workflow", tool: "create_workflow_draft" },
      result: JSON.stringify({
        result: { content: [{ type: "text", text: JSON.stringify(result) }] },
        error: null,
      }),
    },
    { name: `mcp__${name}`, result: JSON.stringify(result) },
    { name: "Tool: media-workflow/create_workflow_draft", result: { structuredContent: result } },
    {
      name: "execute",
      input: { server: "media-workflow", tool: "create_workflow_draft" },
      result: { content: [{ type: "text", text: JSON.stringify(result) }] },
    },
    {
      name: "media-workflow__get_workflow_draft",
      result: { results: [{ data: { workflow_id: id, name: "测试", revision: 1, nodes: [] } }] },
    },
  ])
    assert.deepEqual(decode(block(options)), expected);
  assert.deepEqual(decode(block(), block({ id: "other" })), expected);
  assert.deepEqual(decode(block(), block({ name: "unrelated" })), []);
  assert.deepEqual(conversationResults([{ role: "user", blocks: [block()] }]), []);
  for (const options of [
    { name: "create_workflow_draft" },
    { name: "unknown__create_workflow_draft" },
    { name: "execute", input: { server: "unknown", tool: "create_workflow_draft" } },
    { parentToolUseId: "other" },
    { id: "" },
    { result: undefined },
    { result: "truncated{ " },
    { result: { result: { structuredContent: result }, error: "failed" } },
    { result: `${JSON.stringify(result)} saved` },
    { result: { results: [{ data, code: "denied" }] } },
  ])
    assert.deepEqual(decode(block(options)), []);
  for (const bad of [
    { revision: 0 },
    { revision: 2 },
    { workflow_id: "123" },
    { ref: null },
    { ref: { ...data.ref, id: "unknown" } },
    { ref: { ...data.ref, kind: "workflow.job" } },
  ]) {
    assert.deepEqual(decode(block({ result: { results: [{ data: { ...data, ...bad } }] } })), []);
  }
});
