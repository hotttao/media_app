/* npm run build && node tests/workflows.browser.mjs
   Use real browser SRI, the packaged SDK and the actual transcript store.
   The test routes never contact a model, platform or service. */
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { chromium } from "playwright";
import { preview } from "vite";

const browser = await chromium.launch();
const server = await preview({ preview: { host: "127.0.0.1", port: 0 } });
const home = server.resolvedUrls.local[0];
const id = "bbd2e9e8-e617-4370-ba30-619070475c32";
const script = `(()=>{
  const {React,registerPanel}=window.tos;
  window.loads=(window.loads||0)+1;
  function Editor({instanceId,host,target}){
    const [label,set]=React.useState("");
    window.bridge=host;
    React.useEffect(()=>{
      if(target.kind==="home")return set("工作流首页");
      host.invoke("draft.get",{workflow_id:target.workflow_id}).then(
        data=>set(data.name),error=>set(error.code));
    },[host,target]);
    return React.createElement("div",{"data-instance":instanceId},
      React.createElement("h2",null,label),
      React.createElement("button",{onClick:()=>host.onDirtyChange(true)},"编辑"),
      React.createElement("button",{onClick:()=>host.onNavigate({kind:"home"})},"列表"));
  }
  registerPanel({label:()=>"面板",id:"media-workflow",hostApi:"nap.panel/v1",component:Editor});
})()`;
const sha256 = createHash("sha256").update(script).digest("hex");
const manifest = "/api/app/service-panels/media-workflow";
const descriptor = {
  service: "media-workflow",
  panel: "media-workflow",
  plugin: "media-workflow-web",
  hostApi: "nap.panel/v1",
  version: "1.0",
  sha256,
  bundlePath: `${manifest}/bundle.js?sha256=${sha256}`,
  actions: [
    "draft.list",
    "draft.create",
    "draft.save",
    "draft.get",
    "release.list",
    "job.list",
    "resource.trace",
    "fake.run",
  ],
};
const account = { owner: "demo", mode: "platform", agent: "producer", read_only: false };
const record = { workflow_id: id, revision: 1, name: "经授权的分镜", nodes: [{ key: "first" }] };
const result = JSON.stringify({
  results: [{ data: { ...record, name: "模型输出", ref: { kind: "workflow.draft", id, revision: 1 } } }],
});
const blocks = [
  { type: "tool_result", call_id: "c1", output: result },
  { type: "tool_call", name: "media-workflow__create_workflow_draft", arguments: "{}", call_id: "c1" },
];
const now = new Date().toISOString();
const messages = [{ id: "m1", role: "assistant", content: "完成", blocks, created_at: now }];
const errors = [];
let authorized = true;
let tamper = false;
let signedIn = true;
const requests = [];
const page = await browser.newPage({ viewport: { width: 1280, height: 850 } });
try {
  page.setDefaultTimeout(6500);
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/api/**", async (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    const respond = (json) => route.fulfill({ json });
    requests.push([req.method(), path, req.postDataJSON()]);
    if (path === "/api/session") {
      if (req.method() === "DELETE") {
        signedIn = false;
        return route.fulfill({ status: 204 });
      }
      return signedIn ? respond(account) : route.fulfill({ status: 401, json: { code: "unauthorized" } });
    }
    if (path === "/api/app/me") return respond(account);
    if (path === "/api/catalog") return respond({ data: { items: [] } });
    if (path.endsWith("/chats"))
      return respond({ items: [{ id: "s1", preview: "会话一", last_active_at: now }] });
    if (path.endsWith("/chat")) {
      const events = [
        { type: "session.started", session_id: "s2" },
        {
          type: "item.started",
          item: {
            kind: "tool_call",
            item_id: "t1",
            status: "in_progress",
            content: [
              {
                type: "tool_call",
                call_id: "call",
                name: "execute",
                arguments: JSON.stringify({ server: "media-workflow", tool: "create_workflow_draft" }),
              },
            ],
          },
        },
        {
          type: "item.completed",
          item: {
            kind: "tool_result",
            item_id: "t2",
            status: "completed",
            content: [
              {
                type: "tool_result",
                call_id: "call",
                output: JSON.stringify({
                  result: { content: [{ type: "text", text: result }] },
                  error: null,
                }),
              },
            ],
          },
        },
        { type: "session.ended", session_id: "s2", reason: "completed" },
      ];
      return route.fulfill({
        contentType: "text/event-stream",
        body: events.map((event) => `data: ${JSON.stringify(event)}\n\n`).join(""),
      });
    }
    if (path.endsWith("/messages")) return respond(req.url().endsWith("session_id=s1") ? messages : []);
    if (path.endsWith("/pending-question")) return route.fulfill({ status: 204 });
    if (path.endsWith("/sessions/s1") || path.endsWith("/sessions/s2"))
      return respond({
        chat_status: "user",
        pending_message: null,
        pending_agent_calls: 0,
        last_active_at: now,
      });
    if (path === manifest) return respond(descriptor);
    if (path === `${manifest}/bundle.js`)
      return route.fulfill({
        contentType: "application/javascript",
        body: tamper ? "window.unapproved=true;" : script,
      });
    if (path === `/api/app/workflows/${id}`) {
      if (!authorized) return route.fulfill({ status: 404, json: { code: "not_found" } });
      if (req.method() === "PUT") record.revision++;
      return respond(record);
    }
    if (path === "/api/app/workflows" && req.method() === "POST") return respond({ ...record, revision: 1 });
    errors.push(path);
    await route.abort();
  });
  await page.goto(home);
  const button = (name) => page.getByRole("button", { name, exact: true });
  await page.getByLabel("历史对话").selectOption("s1");
  await page.locator(".wf-results").getByText(record.name).waitFor();
  await page.locator("textarea").fill("未发送的想法");
  await button("打开草稿").click();
  const editor = page.locator(".wf-editor");
  await editor.getByText(record.name).waitFor();
  const instance = await editor.locator("[data-instance]").getAttribute("data-instance");
  assert.ok(instance);
  assert.equal(await page.locator(".producer").isVisible(), true);
  assert.equal(new URL(page.url()).hash, `#workflows/drafts/${id}`);
  await button("编辑").click();
  page.once("dialog", (dialog) => dialog.dismiss());
  await button("列表").click();
  await editor.getByText(record.name).waitFor();
  await page.evaluate(() => {
    window.oldBridge = window.bridge;
    window.bridge.onDirtyChange(false);
  });
  await button("列表").click();
  await editor.getByText("工作流首页").waitFor();
  assert.equal(await editor.locator("[data-instance]").getAttribute("data-instance"), instance);
  const results = await page.evaluate(async (id) => {
    const code = (p) =>
      p.then(
        () => "ok",
        (error) => error.code,
      );
    const body = { name: "test", nodes: [], request_key: "stable" };
    const save = { ...body, workflow_id: id, expected_revision: 1 };
    window.oldBridge.onClose();
    return [
      await code(window.oldBridge.invoke("draft.get", { workflow_id: id })),
      await code(window.bridge.invoke("fake.run", {})),
      await code(window.bridge.invoke("draft.create", save)),
      await code(window.bridge.invoke("draft.save", { ...save, owner: "other" })),
      await code(window.bridge.invoke("draft.create", body)),
      await code(window.bridge.invoke("draft.save", save)),
    ];
  }, id);
  assert.deepEqual(results, ["aborted", "forbidden", "bad_request", "bad_request", "ok", "ok"]);
  assert.deepEqual(
    requests.filter(([method]) => method === "PUT").map((row) => row[2]),
    [{ name: "test", nodes: [], request_key: "stable", expected_revision: 1 }],
  );
  await button("返回对话").click();
  assert.equal(await page.locator("textarea").inputValue(), "未发送的想法");
  await page.setViewportSize({ width: 390, height: 844 });
  await button("打开草稿").click();
  await editor.getByText(record.name).waitFor();
  assert.equal(await page.locator(".producer").isVisible(), false);
  assert.equal(await page.evaluate(() => window.loads), 1);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);
  await button("交给制片").click();
  await page.waitForFunction((id) => document.querySelector("textarea")?.value.includes(id), id);
  assert.match(await page.locator("textarea").inputValue(), /^未发送的想法/);
  await page.reload();
  await page.locator(".wf-results").getByText(record.name).waitFor();
  assert.equal(
    requests.some(([, path]) => path.endsWith("/chat") || path.endsWith("/interrupt")),
    false,
  );
  await button("新对话").click();
  await page.locator(".wf-results").waitFor({ state: "detached" });
  await page.locator("textarea").fill("请建一份工作流草稿");
  await button("发送").click();
  await page.locator(".wf-results").getByText(record.name).waitFor();
  assert.equal(await editor.count(), 0);
  assert.equal(requests.filter(([, path]) => path.endsWith("/chat")).length, 1);
  tamper = true;
  const deep = `${home}#workflows/drafts/${id}`;
  await page.goto(deep);
  await editor.getByText("工作流面板暂不可用").waitFor();
  await editor.getByText(record.name).waitFor();
  assert.equal(await page.evaluate(() => window.unapproved), undefined);
  authorized = false;
  const beforeDeep = requests.length;
  await page.reload();
  await editor.getByText("已删除或无权访问").waitFor();
  assert.equal(await editor.getByText(record.name).count(), 0);
  assert.equal(
    requests.slice(beforeDeep).some(([, path]) => path.startsWith("/api/app/nap/")),
    false,
  );
  authorized = true;
  tamper = false;
  account.read_only = true;
  await page.reload();
  await editor.getByText(record.name).waitFor();
  assert.equal(
    await page.evaluate(
      () => window.bridge.actions.includes("draft.save") || window.bridge.actions.includes("draft.create"),
    ),
    false,
  );
  await page.setViewportSize({ width: 1600, height: 900 });
  await button("退出登录").click();
  await page.waitForFunction(() => !window.tos && document.querySelector(".ma-login"));
  assert.deepEqual(errors, []);
  console.log(
    "工作流已验证卡片恢复、分栏和窄屏、未保存提示、动作授权、会话交接、脚本完整性、只读降级和退出清理。",
  );
} finally {
  await browser.close();
  await server.close();
}
