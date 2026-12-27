import { Check, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { type Actions, type Details, type Sample, useList } from "./model";

const labels: Record<string, string> = {
  personality: "表达特征",
  background: "常用背景",
  clothing: "穿着",
  opening: "开场方式",
  categories: "商品品类",
};
const names = Object.keys(labels);
export function ResearchForm({ send, locked }: Actions) {
  return (
    <form
      className="pr-block"
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        void send("start_research", {
          name: data.get("name"),
          profile_url: data.get("url"),
          device: data.get("device"),
          authorized: true,
        });
      }}
    >
      <label>
        研究名称
        <input name="name" required maxLength={120} />
      </label>
      <label>
        主页地址
        <input name="url" required type="url" placeholder="https://…" />
      </label>
      <label>
        授权采集设备
        <input name="device" required defaultValue="local" maxLength={96} />
      </label>
      <p>
        使用不带查询参数的 HTTPS 链接。授权设备通过 MCP
        提交样本清单，也可手工导入。此操作不会登录平台或下载视频。
      </p>
      <label className="pr-option">
        <input type="checkbox" required />
        我已获准采集和分析这些样本
      </label>
      <div>
        <button className="ma-primary" type="submit" disabled={locked}>
          开始研究
        </button>
      </div>
    </form>
  );
}

function Samples({ item, send, locked }: Details) {
  const [note, setNote] = useState("");
  const [batch, setBatch] = useState<Sample[]>([]);
  return (
    <form
      className="pr-block"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        const signals: Record<string, string> = {};
        for (const key of names) {
          const val = String(f.get(key) || "").trim();
          if (val) signals[key] = val;
        }
        if (!batch.length && !Object.keys(signals).length) {
          setNote("请至少填写一条观察。");
          return;
        }
        void send("append_research_page", {
          project_id: item.project_id,
          expected_revision: item.revision,
          checkpoint: item.checkpoint || "",
          device: item.device,
          next: String(f.get("next") || "").trim(),
          samples: batch.length
            ? batch
            : [{ video_id: f.get("id"), url: f.get("url"), likes: Number(f.get("likes")), signals }],
        });
      }}
    >
      <h2>添加样本</h2>
      <p>
        设备 {item.device} · 当前位置 {item.checkpoint || "起始页"}
      </p>
      <div className="pr-fields">
        <label>
          视频标识
          <input name="id" required={!batch.length} disabled={!!batch.length} />
        </label>
        <label>
          视频地址
          <input type="url" name="url" required={!batch.length} disabled={!!batch.length} />
        </label>
        <label>
          点赞数
          <input name="likes" type="number" min={0} defaultValue={0} disabled={!!batch.length} />
        </label>
      </div>
      <div className="pr-fields">
        {names.map((key) => (
          <label key={key}>
            {labels[key]}
            <input name={key} maxLength={200} disabled={!!batch.length} />
          </label>
        ))}
      </div>
      <details>
        <summary>批量导入 JSON 清单</summary>
        <p>每页 1 至 50 条，字段示例</p>
        <code>
          {JSON.stringify([
            {
              video_id: "v1",
              url: "https://example.org/video/1",
              likes: 100,
              signals: { opening: "先展示产品" },
            },
          ])}
        </code>
        <input
          type="file"
          aria-label="选择清单"
          accept=".json"
          onChange={async (e) => {
            setBatch([]);
            setNote("");
            const file = e.target.files?.[0];
            if (!file) return;
            try {
              if (file.size > 524288) throw Error();
              const rows = JSON.parse(await file.text());
              if (!Array.isArray(rows) || !rows.length || rows.length > 50) throw Error();
              setBatch(rows);
              setNote(`已选择 ${rows.length} 项。请确认翻页位置。`);
            } catch {
              setNote("清单格式错误或超过 512 KiB。");
            }
          }}
        />
      </details>
      {note && <output>{note}</output>}
      <label>
        下一页位置
        <input name="next" placeholder="留空将结束采集，继续添加时填写下一页标识" />
      </label>
      <div>
        <button className="ma-primary" disabled={locked} type="submit">
          提交本页
        </button>
      </div>
    </form>
  );
}
export function ResearchView(props: Details) {
  const { api, send, item, readOnly, locked } = props;
  const [selected, set] = useState<string[]>([]);
  const { rows, error } = useList<{ definition_id: string; key: string }>(api, "list_asset_definitions");
  const [definition, choose] = useState("");
  const decide = (action: string) =>
    send("review_research", {
      project_id: item.project_id,
      expected_revision: item.revision,
      action,
      confirm: true,
      ...(action === "accept" ? { definition_id: definition, fields: selected } : {}),
    });
  const action = (v: string, label: string) => (
    <button
      type="button"
      className={v === "freeze" || v === "resume" ? "ma-primary" : "ma-secondary"}
      disabled={locked}
      onClick={() => {
        if (!["reject", "cancel"].includes(v) || confirm(`确认${label}？`)) void decide(v);
      }}
    >
      {label}
    </button>
  );
  return (
    <div className="pr-stack">
      <section className="pr-block">
        <div className="pr-between">
          <h2>已记录 {item.samples?.length ?? 0} 条样本</h2>
          <a href={item.profile_url} target="_blank" rel="noreferrer">
            查看主页
          </a>
        </div>
        <p>按样本的点赞数加一为观察加权。每个字段提取权重最高的观察，保留对应的视频标识。</p>
        {!readOnly && (
          <div className="pr-row">
            {item.status === "collecting" && action("pause", "暂停采集")}
            {item.status === "paused" && action("resume", "恢复采集")}
            {item.status === "collected" && action("freeze", "冻结清单并分析")}
            {["collecting", "paused", "collected", "review"].includes(item.status) &&
              action("cancel", "取消研究")}
          </div>
        )}
        {item.asset_id && <a href="#assets">已保存人物资产 · 返回资产库</a>}
      </section>
      {item.status === "collecting" && !readOnly && <Samples {...props} />}
      {item.findings && (
        <div className="pr-block">
          <h2>档案提案</h2>
          {item.findings.map((v) => (
            <label key={v.field} className="pr-option">
              <input
                type="checkbox"
                disabled={readOnly || item.status !== "review"}
                checked={(item.accepted ?? selected).includes(v.field)}
                onChange={(e) =>
                  set(e.target.checked ? [...selected, v.field] : selected.filter((k) => k !== v.field))
                }
              />
              <span>
                {labels[v.field]} · {v.value}
                <small>证据 {v.evidence.join("、")}</small>
              </span>
            </label>
          ))}
          {item.status === "review" && !readOnly && (
            <>
              <label>
                人物声明
                <select value={definition} onChange={(e) => choose(e.target.value)}>
                  <option value="">选择包含所选字段的声明</option>
                  {rows.map((d) => (
                    <option key={d.definition_id} value={d.definition_id}>
                      {d.key}
                    </option>
                  ))}
                </select>
              </label>
              {error && <p>{error}</p>}
              <div className="pr-row">
                <button
                  type="button"
                  className="ma-primary"
                  disabled={locked || !selected.length || !definition}
                  onClick={() => decide("accept")}
                >
                  <Check />
                  仅采纳勾选字段
                </button>
                {action("reject", "拒绝提案")}
              </div>
            </>
          )}
        </div>
      )}
      {item.samples?.map((x) => (
        <article key={x.video_id} className="pr-block">
          <a target="_blank" rel="noreferrer" href={x.url}>
            {x.video_id} · {x.likes} 赞
          </a>
          {Object.entries(x.signals).map(([k, v]) => (
            <p key={k}>
              {labels[k]}　{v}
            </p>
          ))}
        </article>
      ))}
    </div>
  );
}
export function AdmissionForm({ send, locked }: Actions) {
  const [fields, set] = useState([1]);
  const [files, useFiles] = useState(false);
  const [desc, load] = useState("");
  const [note, warn] = useState("");
  return (
    <form
      className="pr-block"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        void send("register_asset_definition", {
          key: f.get("key"),
          root_message: f.get("root"),
          ...(files
            ? { descriptor_set: desc }
            : {
                fields: fields.map((i) => ({
                  name: f.get(`field${i}`),
                  number: i,
                  type: f.get(`type${i}`),
                  repeated: f.has(`many${i}`),
                })),
              }),
        });
      }}
    >
      <div className="pr-fields">
        <label>
          类型标识
          <input required name="key" maxLength={128} placeholder="如 packaging" />
        </label>
        <label>
          根消息
          <input required name="root" placeholder="如 packaging.Label" />
        </label>
      </div>
      <label className="pr-option">
        <input type="checkbox" checked={files} onChange={(e) => useFiles(e.target.checked)} />
        导入 Protobuf 描述符集
      </label>
      {files ? (
        <>
          <label>
            FileDescriptorSet（最多 256 KiB）
            <input
              required
              type="file"
              onChange={(e) => {
                load("");
                warn("");
                const f = e.target.files?.[0];
                if (!f) return;
                if (f.size > 262144) {
                  warn("请选择 256 KiB 内的文件");
                  return;
                }
                const r = new FileReader();
                r.onload = () => load(String(r.result).split(",")[1]);
                r.readAsDataURL(f);
              }}
            />
          </label>
          {note && <p>{note}</p>}
        </>
      ) : (
        <>
          {fields.map((i) => (
            <div className="pr-fields" key={i}>
              <label>
                字段 #{i}
                <input required name={`field${i}`} pattern="[A-Za-z_][A-Za-z_0-9]*" />
              </label>
              <label>
                类型
                <select name={`type${i}`}>
                  {["string", "int32", "int64", "bool", "double", "bytes"].map((v) => (
                    <option key={v}>{v}</option>
                  ))}
                </select>
              </label>
              <div className="pr-row">
                <label className="pr-option">
                  <input type="checkbox" name={`many${i}`} />
                  重复
                </label>
                <button
                  type="button"
                  aria-label="删除此项"
                  className="ma-icon"
                  disabled={fields.length === 1}
                  onClick={() => set(fields.filter((v) => v !== i))}
                >
                  <Trash2 />
                </button>
              </div>
            </div>
          ))}
          <div>
            <button
              className="ma-secondary"
              type="button"
              disabled={fields.length >= 512}
              onClick={() => set([...fields, Math.max(...fields) + 1])}
            >
              <Plus />
              添加字段
            </button>
          </div>
        </>
      )}
      <p>提交后会在工作流服务登记。相同声明复用原 ID，同名不同结构会提示冲突。</p>
      <div>
        <button className="ma-primary" type="submit" disabled={locked || (files && !desc)}>
          确认登记
        </button>
      </div>
    </form>
  );
}
export function AdmissionView({ item, send, readOnly, locked }: Details) {
  return (
    <div className="pr-block">
      <h2>{item.registration?.root_message}</h2>
      {item.registration?.fields?.map((f) => (
        <p key={f.number}>
          #{f.number}　{f.name}　{f.type}
          {f.repeated ? "[]" : ""}
        </p>
      ))}
      {item.definition_id && (
        <>
          <small>声明 ID</small>
          <code>{item.definition_id}</code>
          <small>声明摘要</small>
          <code>{item.digest}</code>
          <a href="#assets">返回资产库使用此类型</a>
        </>
      )}
      {item.status === "failed" && !readOnly && (
        <div>
          <button
            type="button"
            className="ma-secondary"
            disabled={locked}
            onClick={() =>
              send("retry_asset_registration", { project_id: item.project_id, revision: item.revision })
            }
          >
            按原请求重试
          </button>
        </div>
      )}
    </div>
  );
}
