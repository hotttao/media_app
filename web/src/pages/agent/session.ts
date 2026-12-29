import {
  type AgentSessionApi,
  type AgentSessionEffects,
  type DraftStore,
  type PendingMessage,
  configureSessionEndpoints,
  createAgentChat,
  createAgentSessionStore,
  createCPReconnectStream,
} from "@neutree-ai/ui-sdk";
import type { Catalog } from "../../api";
import { workflowOperation } from "../workflows/model";

export type Chat = { id: string; name: string; preview: string; last_active_at: string };
type Detail = {
  chat_status: string;
  pending_message?: PendingMessage | null;
  pending_agent_calls?: number;
  last_active_at?: string;
};

// The relay resolves "me" from the signed-in product account. No platform token or workspace ID in the UI.
const base = "/api/app/nap";
configureSessionEndpoints({ apiUrl: base, proxyUrl: `${base}/_proxy`, credentials: "same-origin" });
const ws = "/nap/workspaces/me";
const session = (id: string) => `${ws}/sessions/${encodeURIComponent(id)}`;
const proxy = (id: string) => `/nap/_proxy/agent/me/sessions/${encodeURIComponent(id)}`;

export function producerStore(
  api: Catalog,
  effects: AgentSessionEffects,
  drafts: DraftStore,
  reportCalls: (id: string, count: number) => void,
  hint: () => void,
) {
  const relay: AgentSessionApi = {
    getWorkspaceMessages: (_, id) => api.app(`${ws}/messages?session_id=${encodeURIComponent(id)}`),
    async getSession(_, id) {
      const detail = await api.app<Detail>(session(id));
      reportCalls(id, detail.pending_agent_calls ?? 0);
      return { ...detail, pending_message: detail.pending_message ?? null };
    },
    setPendingMessage: (_, id, message) => api.app(`${session(id)}/pending`, "PUT", message),
    clearPendingMessage: (_, id) => api.app(`${session(id)}/pending`, "DELETE"),
    getPendingQuestion: (_, id) => api.app(`${proxy(id)}/pending-question`),
    respondToQuestion: (_, id, requestId, answers) =>
      api.app(`${proxy(id)}/respond`, "POST", { requestId, answers }),
    interruptSession: (_, id) => api.app(`${session(id)}/interrupt`, "POST", {}),
    async deleteSession() {
      throw Error("暂不支持删除对话");
    },
  };
  return createAgentSessionStore("me", {
    api: relay,
    sse: { createAgentChat, createCPReconnectStream },
    effects,
    drafts,
    // A dispatcher hint has no reliable session ID. Re-read only the loaded store.
    toolResults: {
      dispatch({ toolName, toolInput }) {
        if (workflowOperation(toolName, toolInput)) hint();
      },
      destroy() {},
    },
  });
}
