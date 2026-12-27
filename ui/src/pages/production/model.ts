import { useEffect, useState } from "react";
import { problem } from "../../AssetEditor";
import type { Catalog } from "../../api";
export type Kind = "production" | "admission" | "research";
export type Summary = {
  project_id: string;
  revision: number;
  name: string;
  status: string;
  kind: Kind;
  updated_at: string;
};
export type Shot = {
  name: string;
  asset_id: string;
  source: string;
  asset_revision: number;
  caption: string;
  seconds: number;
  job_id?: string;
  workflow_id?: string;
  version_id?: string;
  capability: string;
  output?: string;
  attempt: number;
};
export type Sample = { video_id: string; url: string; likes: number; signals: Record<string, string> };
export type Project = Summary & {
  error?: string;
  brief?: string;
  shots?: Shot[];
  roles?: { name: string; note: string }[];
  video_id?: string;
  assembly_job_id?: string;
  profile_url?: string;
  device?: string;
  checkpoint?: string;
  samples?: Sample[];
  findings?: { field: string; value: string; evidence: string[] }[];
  accepted?: string[];
  asset_id?: string;
  definition_id?: string;
  digest?: string;
  registration?: {
    key: string;
    root_message: string;
    fields?: { name: string; number: number; type: string; repeated: boolean }[];
  };
};
export const status: Record<string, string> = {
  registering: "登记中",
  registered: "已登记",
  approved: "已批准",
  processing: "制作中",
  failed: "需要处理",
  cancelled: "已取消",
  cancelling: "取消中",
  cancel_failed: "取消失败",
  delivered: "已交付",
  draft: "待确认",
  review: "待验收",
  collecting: "采集中",
  paused: "已暂停",
  collected: "待冻结",
  accepted: "已入库",
  rejected: "已拒绝",
};
export const reasons: Record<string, string> = {
  missing_photo: "请先在资产库为每项资产上传主图。",
  release_unavailable: "发布版本已撤下或与镜头类型不同，请重新选择。",
  input_changed: "资产已更新，请按最新主图重新创建方案。",
  invalid_input: "检查字段、网址、名称长度和镜头设置。",
  revision_conflict: "修订已变化，请刷新查看最新内容。",
  field_not_declared: "所选声明缺少对应的字符串字段，请先登记包含这些字段的类型。",
  definition_conflict: "同名声明的结构不同，请核实当前定义。",
  encode_failed: "视频编码失败，请检查 FFmpeg 和输入图片。",
  checkpoint_loop: "翻页位置重复，已暂停。请核实后恢复。",
  job_failed: "镜头执行失败，可在工作流中按任务 ID 查看原因。",
  project_too_large: "项目超出容量，请拆分批次。",
  workflow_unconfigured: "请先在 Media App 配置工作流连接。",
  workflow_unauthorized: "当前业务主体未获工作流授权。",
  workflow_unavailable: "工作流请求未得到确认，请检查服务后重试。",
};
export function message(e: unknown) {
  return (e instanceof Error && reasons[e.message]) || problem(e);
}
export type Actions = {
  api: Catalog;
  send: (tool: string, input: object) => Promise<void>;
  locked: boolean;
  readOnly: boolean;
};
export type Details = Actions & { item: Project };
export function useList<T>(api: Catalog, tool: string) {
  const [rows, set] = useState<T[]>([]);
  const [error, fail] = useState("");
  useEffect(() => {
    let active = true;
    api
      .list<T>(tool)
      .then((data) => {
        if (active) set(data);
      })
      .catch((e) => {
        if (active) fail(message(e));
      });
    return () => {
      active = false;
    };
  }, [api, tool]);
  return { rows, error };
}
