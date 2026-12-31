// npm run build && node tests/desktop-images.browser.mjs
// Exercises only the local application with a synthetic product API.
import assert from "node:assert/strict";
import { chromium } from "playwright";
import { preview } from "vite";

const browser = await chromium.launch();
const server = await preview({ preview: { host: "127.0.0.1", port: 0 } });
const home = server.resolvedUrls.local[0];
const base = "/api/app/desktop-images";
const one = "503b5cc8-b4a5-49ea-b039-920f640bf505";
const two = "67731e4e-1f71-43c5-98ea-4a5ddb464dd1";
const id = "5c2d68cb-d936-463e-9201-2c06059f9cb5";
const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXioAAAAASUVORK5CYII=";
const photo = (resource_id) => ({
  resource_id,
  name: "虚构图片",
  mime_type: "image/png",
  width: 1,
  height: 1,
  content_base64: pixel,
});
const job = {
  mode: "manual",
  job_id: id,
  status: "waiting",
  images: [two, one],
  created_at: "2026-12-30T09:00:00Z",
};
const autoJob = { ...job, mode: "auto", job_id: two, images: [] };
const requests = [];
const options = [];
let status = "waiting";
let readOnly = false;
const errors = [];
const page = await browser.newPage({ viewport: { width: 1280, height: 850 } });
try {
  page.setDefaultTimeout(6000);
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== new URL(home).origin) return route.abort();
    const path = url.pathname;
    if (!path.startsWith("/api/")) return route.continue();
    const payload = req.postDataJSON();
    const json = (v) => route.fulfill({ json: v });
    if (path === "/api/session") return json({ owner: "test", read_only: readOnly });
    if (path === base) {
      options.push(url.search);
      const mode = url.searchParams.get("mode") ?? "manual";
      return json({
        mode,
        binding: mode === "auto" ? "pull:chatgpt-auto" : "pull:chatgpt",
        definition_id: id,
        items: [photo(one), photo(two)],
        read_only: readOnly,
      });
    }
    if (path === `${base}/jobs` && req.method() === "GET")
      return json({ items: requests.length > 5 ? [autoJob, job] : requests.length > 1 ? [job] : [] });
    if (path === `${base}/review`) {
      requests.push(payload);
      return json({
        prompt: payload.prompt,
        references: payload.images.map(photo),
        mode: payload.mode ?? "manual",
        binding: payload.mode === "auto" ? "pull:chatgpt-auto" : "pull:chatgpt",
        confirmation: `review-${requests.length}`,
      });
    }
    if (path === `${base}/jobs` && req.method() === "POST") {
      requests.push(payload);
      if (requests.length === 2)
        return route.fulfill({ status: 503, json: { code: "workflow_unavailable" } });
      return json(payload.mode === "auto" ? autoJob : job);
    }
    if (path === `${base}/jobs/${id}`)
      return json({
        ...job,
        status,
        result: status === "succeeded" ? { ...photo(id), evidence_kind: "user_selection" } : undefined,
      });
    if (path === `${base}/jobs/${two}`)
      return json({
        ...autoJob,
        status: "succeeded",
        result: { ...photo(one), evidence_kind: "worker_generated" },
      });
    errors.push(path);
    return route.fulfill({ status: 404, json: { code: "not_found" } });
  });
  await page.goto(`${home}#desktop-images`);
  const button = (name) => page.getByRole("button", { name, exact: true });
  const prompt = page.getByRole("textbox", { name: "提示词" });
  await prompt.fill("虚构的蓝色陶杯");
  for (const v of [one, two]) {
    await page.getByRole("combobox").selectOption(v);
    await button("添加").click();
  }
  await button("上移图 2").click();
  await button("预览与核对").click();
  await page.getByRole("heading", { name: "确认本次生图" }).waitFor();
  assert.equal(requests.length, 1);
  assert.deepEqual(requests[0].images, [two, one]);
  assert.equal(await page.getByRole("img").count(), 2);
  await button("确认并提交任务").click();
  await page.getByRole("alert").waitFor();
  await button("确认并提交任务").click();
  await page.getByRole("heading", { name: "等待桌面接单" }).waitFor();
  assert.deepEqual(requests[1], { confirmed: true, confirmation: "review-1" });
  assert.deepEqual(requests[1], requests[2]);
  status = "succeeded";
  await button("刷新状态").click();
  await page.getByRole("img", { name: "本人选图" }).waitFor();
  assert.equal(await page.getByText(/无法证明图片由/).count(), 1);
  assert.equal(
    await page.getByRole("link", { name: "查看资源来源" }).getAttribute("href"),
    `#workflows/resources/${id}`,
  );
  await page.setViewportSize({ width: 390, height: 840 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
  await page.getByRole("link", { name: "返回创作" }).click();
  await button("自动生成").click();
  await prompt.fill("一束海棠花");
  await button("预览与核对").click();
  await page.getByText(/通过 image-use/).waitFor();
  assert.equal(requests.length, 4);
  assert.equal(requests[3].mode, "auto");
  assert.deepEqual(requests[3].images, []);
  assert.equal(await button("手动选图").count(), 0);
  await button("返回修改").click();
  await button("手动选图").click();
  await button("自动生成").click();
  await button("预览与核对").click();
  await page.getByText(/通过 image-use/).waitFor();
  assert.notEqual(requests[3].request_key, requests[4].request_key);
  assert.deepEqual(options, ["", "", "?mode=auto", "", "?mode=auto"]);
  await button("确认发送并自动生成").click();
  await page.getByRole("img", { name: "自动生成" }).waitFor();
  assert.deepEqual(requests[5], { confirmed: true, mode: "auto", confirmation: "review-5" });
  assert.equal(await page.getByText(/无法证明图片由/).count(), 0);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
  await button("刷新").click();
  await page.getByRole("link", { name: /自动生成 · 等待桌面接单/ }).waitFor();
  await page.getByRole("link", { name: /手动选图 · 等待桌面接单/ }).waitFor();
  readOnly = true;
  await page.goto(`${home}#desktop-images`);
  await page.reload();
  await page.getByText(/当前账号为只读/).waitFor();
  assert.equal(await button("预览与核对").count(), 0);
  assert.deepEqual(errors, []);
  console.log("Desktop image review, order, idempotent retry, delivery and read-only visibility passed.");
} finally {
  await browser.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
}
