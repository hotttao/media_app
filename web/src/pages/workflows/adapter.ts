import { type PanelAction, PanelError, type PanelOptions, type Target } from "@media-infra/panel-sdk";
import { type Catalog, RequestError } from "../../api";
import { type Draft, draft, reference, validId } from "./model";

export const service = "media-workflow";
function validKeys(input: Target, ...fields: string[]) {
  if (
    !input ||
    typeof input !== "object" ||
    Array.isArray(input) ||
    Object.keys(input).some((key) => !fields.includes(key))
  )
    throw new PanelError("bad_request");
}
function id(value: unknown): string {
  if (!validId(value)) throw new PanelError("bad_request");
  return value;
}
function page({ after, limit }: Target) {
  const query = new URLSearchParams();
  if (after !== undefined) {
    if (typeof after !== "string") throw new PanelError("bad_request");
    if (after) query.set("after", after);
  }
  if (limit !== undefined) {
    if (typeof limit !== "number" || !Number.isSafeInteger(limit) || limit < 1 || limit > 100)
      throw new PanelError("bad_request");
    query.set("limit", String(limit));
  }
  return query.size ? `?${query}` : "";
}

async function request(api: Catalog, path: string, signal: AbortSignal, method = "GET", body?: Target) {
  const write = method !== "GET";
  try {
    const data = await api.app<Target>(
      path,
      method,
      body,
      AbortSignal.any([signal, AbortSignal.timeout(30_000)]),
    );
    if (!data || typeof data !== "object" || Array.isArray(data)) throw new RequestError("bad_response");
    return data;
  } catch (error) {
    if (signal.aborted) throw new PanelError("aborted", "aborted");
    const failure = error instanceof RequestError ? error : undefined;
    const code = failure?.message ?? "workflow_unavailable";
    const transient =
      !failure?.status || failure.status >= 500 || failure.status === 408 || code === "bad_response";
    throw Object.assign(new PanelError(code, transient ? (write ? "unknown" : "retryable") : "rejected"), {
      status: failure?.status,
      details: failure?.details,
    });
  }
}
export async function readDraft(api: Catalog, workflowId: string, signal: AbortSignal): Promise<Draft> {
  const data = await request(api, `/workflows/${id(workflowId)}`, signal);
  if (!draft(data, workflowId)) throw new PanelError("bad_response", "retryable");
  return data;
}
export function workflowOptions(api: Catalog, readOnly: boolean): PanelOptions {
  const list =
    (url: string): PanelAction =>
    (input, signal) => {
      validKeys(input, "after", "limit");
      return request(api, url + page(input), signal);
    };
  const get =
    (url: string, key: string, suffix = ""): PanelAction =>
    (input, signal) => {
      validKeys(input, key);
      return request(api, `${url}/${id(input[key])}${suffix}`, signal);
    };
  const write =
    (create: boolean): PanelAction =>
    async (input, signal) => {
      validKeys(
        input,
        "request_key",
        "name",
        "nodes",
        ...(create ? [] : ["workflow_id", "expected_revision"]),
      );
      const { workflow_id, expected_revision, ...body } = input;
      if (
        !create &&
        (typeof expected_revision !== "number" ||
          !Number.isSafeInteger(expected_revision) ||
          expected_revision < 1)
      )
        throw new PanelError("bad_request");
      if (
        typeof body.request_key !== "string" ||
        !body.request_key.trim() ||
        typeof body.name !== "string" ||
        !Array.isArray(body.nodes)
      )
        throw new PanelError("bad_request");
      const result = create
        ? await request(api, "/workflows", signal, "POST", body)
        : await request(api, `/workflows/${id(workflow_id)}`, signal, "PUT", { ...body, expected_revision });
      if (!reference(result) || (create ? result.revision !== 1 : result.workflow_id !== workflow_id))
        throw new PanelError("bad_response", "unknown");
      return result;
    };
  const actions: Record<string, PanelAction> = {
    "draft.list": list("/workflows"),
    "draft.get": (input, signal) => {
      validKeys(input, "workflow_id");
      return readDraft(api, id(input.workflow_id), signal);
    },
    "definition.list": list("/workflow-definitions"),
    "definition.get": get("/workflow-definitions", "definition_id"),
    "capability.list": list("/workflow-capabilities"),
    "release.list": (input, signal) => {
      validKeys(input, "workflow_id", "after", "limit");
      const url =
        input.workflow_id === undefined
          ? "/workflow-releases"
          : `/workflows/${id(input.workflow_id)}/releases`;
      return request(api, url + page(input), signal);
    },
    "release.get": get("/workflow-releases", "version_id"),
    "job.list": list("/workflow-jobs"),
    "job.get": get("/workflow-jobs", "job_id"),
    "resource.list": list("/workflow-resources"),
    "resource.get": get("/workflow-resources", "resource_id"),
    "resource.trace": get("/workflow-resources", "resource_id", "/trace"),
  };
  if (!readOnly) {
    actions["draft.create"] = write(true);
    actions["draft.save"] = write(false);
  }
  return {
    actions,
    basePath: "/api/app/service-panels",
    async describe(value, signal) {
      if (value !== service) throw new PanelError("invalid_service");
      const descriptor = await request(api, `/service-panels/${service}`, signal);
      if (descriptor.panel !== service || descriptor.plugin !== "media-workflow-web")
        throw new PanelError("invalid_descriptor");
      return descriptor;
    },
  };
}
