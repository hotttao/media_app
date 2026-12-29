import type { Target } from "@media-infra/panel-sdk";
import type { ChatMessage, ToolCall } from "@neutree-ai/ui-sdk";

export type Draft = { workflow_id: string; revision: number; name: string; nodes: unknown[] };
export type Reference = Pick<Draft, "workflow_id" | "revision">;
export type Destination =
  | { kind: "home" }
  | { kind: "draft"; workflow_id: string; focusNodeKey?: string }
  | { kind: "release"; version_id: string }
  | { kind: "job"; job_id: string }
  | { kind: "resource"; resource_id: string };
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
export function validId(item: unknown): item is string {
  return typeof item === "string" && uuid.test(item) && item !== "00000000-0000-0000-0000-000000000000";
}
export function destination(hash: string): Destination | undefined {
  if (hash === "#workflows") return { kind: "home" };
  const parts = hash.split("/");
  if (parts.length !== 3 || parts[0] !== "#workflows" || !validId(parts[2])) return;
  switch (parts[1]) {
    case "drafts":
      return { kind: "draft", workflow_id: parts[2] };
    case "releases":
      return { kind: "release", version_id: parts[2] };
    case "jobs":
      return { kind: "job", job_id: parts[2] };
    case "resources":
      return { kind: "resource", resource_id: parts[2] };
  }
}
export function workflowHash(target: Target): string | undefined {
  switch (target?.kind) {
    case "home":
      return "#workflows";
    case "draft":
      return validId(target.workflow_id) ? `#workflows/drafts/${target.workflow_id}` : undefined;
    case "release":
      return validId(target.version_id) ? `#workflows/releases/${target.version_id}` : undefined;
    case "job":
      return validId(target.job_id) ? `#workflows/jobs/${target.job_id}` : undefined;
    case "resource":
      return validId(target.resource_id) ? `#workflows/resources/${target.resource_id}` : undefined;
  }
}
function object(value: unknown): value is Target {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
export function reference(value: unknown): value is Reference & Target {
  return (
    object(value) &&
    validId(value.workflow_id) &&
    typeof value.revision === "number" &&
    Number.isSafeInteger(value.revision) &&
    value.revision > 0
  );
}
export function draft(value: unknown, id: string): value is Draft {
  return (
    object(value) &&
    reference(value) &&
    value.workflow_id === id &&
    typeof value.name === "string" &&
    Array.isArray(value.nodes)
  );
}
function decode(value: unknown): unknown {
  if (typeof value !== "string") return value;
  try {
    return JSON.parse(value);
  } catch {
    return undefined;
  }
}
// Only accept complete MCP results. Never mine links or UUIDs out of chat text.
function envelope(result: unknown): unknown {
  const outer = decode(result);
  // Codex's execute dispatcher wraps CallToolResult one level deeper.
  if (object(outer) && outer.error != null) return;
  const value = object(outer) && Object.hasOwn(outer, "result") ? outer.result : outer;
  if (object(value) && Object.hasOwn(value, "structuredContent")) return value.structuredContent;
  const content = object(value) ? value.content : value;
  if (Array.isArray(content) && content.length === 1 && content[0]?.type === "text")
    return decode(content[0].text);
  return value;
}
export function workflowOperation(name: string, input: Target) {
  const command =
    name === "execute" && input?.server === "media-workflow"
      ? input.tool
      : /^(?:mcp__media-workflow__|media-workflow__|Tool: media-workflow\/)((?:get|create)_workflow_draft)$/.exec(
          name,
        )?.[1];
  return command === "create_workflow_draft" || command === "get_workflow_draft" ? command : undefined;
}
function references(tool: ToolCall) {
  if (!tool.id || tool.parentToolUseId || !tool.result) return [];
  const name = workflowOperation(tool.name, tool.input);
  if (!name) return [];
  const value = envelope(tool.result);
  if (!object(value) || value.code || !Array.isArray(value.results) || value.results.length > 16) return [];
  // A batch may have isError=true and still contain committed items.
  const refs: Reference[] = [];
  for (const item of value.results) {
    if (
      !object(item) ||
      ("code" in item && item.code !== "") ||
      item.error ||
      !object(item.data) ||
      !reference(item.data)
    )
      continue;
    const { workflow_id, revision, ref } = item.data;
    if (ref === undefined && name === "get_workflow_draft") {
      if (!draft(item.data, workflow_id)) continue;
    } else if (
      !object(ref) ||
      ref.kind !== "workflow.draft" ||
      ref.id !== workflow_id ||
      ref.revision !== revision
    )
      continue;
    refs.push({ workflow_id, revision });
  }
  return refs;
}
export function conversationResults(messages: ChatMessage[]) {
  const unique = new Map<string, Reference>();
  const calls = new Map<string, ToolCall | null>();
  for (const message of messages) {
    if (message.role !== "assistant") continue;
    for (const block of message.blocks) {
      if (block.type !== "tool") continue;
      const tool = block.tool;
      // Ambiguous call IDs may pair one result with the wrong service.
      calls.set(tool.id, calls.has(tool.id) ? null : tool);
    }
  }
  for (const tool of calls.values()) {
    if (!tool) continue;
    for (const ref of references(tool)) {
      if ((unique.get(ref.workflow_id)?.revision ?? 0) < ref.revision) unique.set(ref.workflow_id, ref);
    }
  }
  return Array.from(unique.values());
}
