// Exercise the built UI with deterministic relay responses, without opening any model sessions.
// npm run build && node tests/agent.browser.mjs
import assert from "node:assert/strict";
import { chromium } from "playwright";
import { preview } from "vite";
const browser = await chromium.launch();
const server = await preview({ preview: { host: "127.0.0.1", port: 0 } });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 840 } });
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const me = { owner: "制片组", read_only: true, agent: "producer", mode: "trial" };
  const example = "帮我给青柠气泡水制作一条两镜短片，先看分镜";
  const now = new Date().toISOString();
  const history = [{ id: "m1", role: "user", content: example, blocks: [], created_at: now }];
  const calls = [];
  const posts = [];
  const reply = "分镜已准备好";
  let running = false;
  let waiting = false;
  let pendingCalls = 0;
  const requests = [];
  const held = Promise.withResolvers();
  const stream = (content) =>
    [
      { type: "session.started", session_id: "s1" },
      { type: "item.delta", item_id: "m2", delta: { type: "text", text: content } },
      { type: "session.ended", session_id: "s1", reason: "completed" },
    ]
      .map((event) => `data: ${JSON.stringify(event)}\n\n`)
      .join("");
  await page.route("**/api/**", async (route) => {
    const req = route.request();
    const pathname = new URL(req.url()).pathname;
    const respond = (json) => route.fulfill({ json });
    if (pathname === "/api/session" || pathname === "/api/app/me") return respond(me);
    if (pathname === "/api/catalog")
      return respond({
        data: { items: posts.length ? [{ name: "青柠短片", project_id: "p1", status: "draft" }] : [] },
      });
    calls.push(pathname);
    if (pathname.endsWith("/chats"))
      return respond({ items: posts.length ? [{ id: "s1", preview: example, last_active_at: now }] : [] });
    if (pathname.endsWith("/chat")) {
      posts.push(req.postDataJSON());
      return route.fulfill({ contentType: "text/event-stream", body: stream(reply) });
    }
    if (pathname.endsWith("/sessions/s1"))
      return respond({
        chat_status: running ? "agent" : "user",
        pending_message: null,
        pending_agent_calls: pendingCalls,
        last_active_at: now,
      });
    if (pathname.endsWith("/messages")) return respond(history);
    if (pathname.endsWith("/pending-question"))
      return waiting
        ? respond({
            requestId: "q1",
            questions: [
              {
                question: "画幅",
                header: "",
                multiSelect: false,
                options: [{ label: "竖屏", description: "9:16" }],
              },
            ],
          })
        : route.fulfill({ status: 204 });
    if (pathname.endsWith("/pending") || pathname.endsWith("/respond") || pathname.endsWith("/interrupt")) {
      requests.push([req.method(), pathname, req.postDataJSON()]);
      return respond({ success: true, interrupted: true });
    }
    if (pathname.endsWith("/cp-reconnect")) {
      assert.equal(new URL(req.url()).searchParams.get("session_id"), "s1");
      if (waiting) {
        await held.promise;
        return route.abort();
      }
      return route.fulfill({ contentType: "text/event-stream", body: stream("续接成功") });
    }
    errors.push(pathname);
    await route.abort();
  });
  await page.goto(server.resolvedUrls.local[0]);
  await page.getByText(/当前账号只读/).waitFor();
  me.read_only = false;
  me.mode = "disabled";
  await page.reload();
  await page.getByText(/尚未配置制片/).waitFor();
  assert.deepEqual(calls, []);
  me.mode = "trial";
  await page.reload();
  await page.getByText("本机演示 · 未调用模型").waitFor();
  if (process.env.SNAP) await page.screenshot({ path: "dist/desktop.png" });
  await page.setViewportSize({ width: 390, height: 844 });
  if (process.env.SNAP) await page.screenshot({ path: "dist/mobile.png" });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);
  await page.getByRole("button", { name: example }).click();
  await page.locator("textarea").press("Enter");
  await page.getByText(reply).waitFor();
  await page.locator("a[href='#production/p1']").waitFor();
  if (process.env.SNAP) await page.screenshot({ path: "dist/thread.png" });
  await page.getByRole("button", { name: "新对话" }).click();
  await page.getByLabel("历史对话").selectOption("s1");
  await page.locator(".producer-thread").getByText(example).waitFor();
  running = true;
  await page.reload();
  await page.getByText("续接成功").waitFor();
  waiting = true;
  await page.reload();
  await page.getByText("竖屏").click();
  await page.getByRole("button", { name: "确认", exact: true }).click();
  await page.locator("textarea").fill("再增加一镜");
  await page.getByRole("button", { name: "加入待发" }).click();
  await page.getByRole("button", { name: "清除" }).click();
  await page.getByRole("button", { name: "停止" }).click();
  await page.getByRole("button", { name: "发送", exact: true }).waitFor();
  held.resolve();
  assert.deepEqual(requests, [
    [
      "POST",
      "/api/app/nap/_proxy/agent/me/sessions/s1/respond",
      { requestId: "q1", answers: { 画幅: "竖屏" } },
    ],
    ["PUT", "/api/app/nap/workspaces/me/sessions/s1/pending", { content: "再增加一镜", images: [] }],
    ["DELETE", "/api/app/nap/workspaces/me/sessions/s1/pending", null],
    ["POST", "/api/app/nap/workspaces/me/sessions/s1/interrupt", {}],
  ]);
  waiting = running = false;
  pendingCalls = 1;
  await page.reload();
  await page.getByText(/在等 1 个子 Agent/).waitFor();
  history.push({ id: "m3", role: "assistant", content: "导演已返回", blocks: [], created_at: now });
  pendingCalls = 0;
  await page.getByText("导演已返回").waitFor();
  assert.equal(posts.length, 1);
  assert.equal(posts[0].message, example);
  assert.deepEqual(errors, []);
  console.log(
    "制片 Agent 页面已验证只读与未配置状态、示例、发送、项目刷新、历史、续接、问答、排队、停止和子角色同步。",
  );
} finally {
  await server.close();
  await browser.close();
}
