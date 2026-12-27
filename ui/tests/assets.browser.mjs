// Run against a freshly migrated disposable pair of services, with the same
// credentials and Playwright path as the platform's catalog browser tests.
// The app's workflow connection must be writable.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { createRequire } from "node:module";
import path from "node:path";
const { APP_URL, APP_WRITE, APP_READ, WORKFLOW_URL, WORKFLOW_UI, WORKFLOW_WRITE } = process.env;
const { chromium } = createRequire(path.resolve(WORKFLOW_UI, "package.json"))("playwright");
for (const url of [APP_URL, WORKFLOW_URL]) assert.equal(new URL(url).hostname, "127.0.0.1");
function client(url, token) {
  return async (name, input, write = false) => {
    const response = await fetch(`${url}/api/catalog`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify({ name, input, request_key: write ? randomUUID() : undefined }),
    });
    const row = await response.json();
    assert.ok(row.data, `${name} ${JSON.stringify(row)}`);
    return row.data;
  };
}
const workflow = client(WORKFLOW_URL, WORKFLOW_WRITE);
const app = client(APP_URL, APP_WRITE);
// syntax="proto3"; package assets; message Product {string title=1;}
const { definition_id } = await workflow(
  "register_definition",
  {
    key: "product",
    root_message: "assets.Product",
    descriptor_set: "CjkKDXByb2R1Y3QucHJvdG8SBmFzc2V0cyIYCgdQcm9kdWN0Eg0KBXRpdGxlGAEgASgJYgZwcm90bzM=",
  },
  true,
);
const draft = await workflow(
  "save_workflow_draft",
  {
    name: "饮料特写",
    nodes: [{ key: "crop", definition_id, inputs: [], capability: "builtin.crop", binding: "local" }],
  },
  true,
);
const { version_id } = await workflow(
  "publish_workflow",
  { workflow_id: draft.workflow_id, expected_revision: draft.revision },
  true,
);
const { asset_id } = await app("save_asset", { name: "无糖汽水", definition_id, profile: {} }, true);
const { scope_id } = await app("create_scope", { name: "饮品" }, true);
await app("attach_asset_scope", { scope_id, asset_id }, true);
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 840 } });
  page.setDefaultTimeout(6000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("dialog", (dialog) => dialog.accept());
  const button = (name) => page.getByRole("button", { name, exact: true });
  const click = async (name) => button(name).click();
  const label = (text) => page.getByLabel(text, { exact: true });
  const ready = async () => page.locator(".ma-discovery").waitFor();
  const save = async (name) => {
    const response = page.waitForResponse(
      (r) => r.url().endsWith("/api/catalog") && r.request().postDataJSON()?.name?.startsWith("save_"),
    );
    await click(name);
    const row = await (await response).json();
    assert.ok(row.data, JSON.stringify(row));
    await page.locator(".ma-saved").waitFor();
    await ready();
  };
  const login = async (token) => {
    await label("访问令牌").fill(token);
    await click("登录");
    await button("无糖汽水").waitFor();
  };
  await page.goto(APP_URL);
  await login(APP_WRITE);
  await click("范围与发现");
  await ready();
  await click("分类目录");
  await label("分类体系").fill("电商");
  await label("分类名称").fill("饮料");
  await save("保存分类");
  await page.getByRole("combobox", { name: "上级分类", exact: true }).selectOption({ label: "电商 / 饮料" });
  await label("分类名称").fill("碳酸饮料");
  await save("保存分类");
  await click("范围规则");
  await page
    .getByRole("combobox", { name: "映射分类", exact: true })
    .selectOption({ label: "电商 / 饮料 / 碳酸饮料" });
  await click("添加映射");
  await save("保存范围规则");
  await click("适用规则");
  await page.getByRole("combobox", { name: "候选类型", exact: true }).selectOption("workflow");
  await page.getByRole("combobox", { name: "候选对象", exact: true }).selectOption(version_id);
  await page.getByRole("combobox", { name: "适用目标", exact: true }).selectOption("category");
  await page.getByRole("combobox", { name: "指定对象", exact: true }).selectOption({ label: "电商 / 饮料" });
  await page.getByRole("combobox", { name: "匹配规则", exact: true }).selectOption("general");
  await click("添加规则");
  await save("保存适用规则");
  await click("候选检索");
  await page.getByRole("dialog").getByLabel("饮品", { exact: true }).check();
  await click("检索候选");
  await page.getByText("通用 · 饮料", { exact: true }).waitFor();
  await click("打开资产");
  // Simulate a dropped acknowledgement after a real successful commit.
  const keys = [];
  let hideDefinition = false;
  await page.route("**/api/catalog", async (route) => {
    const body = route.request().postDataJSON();
    if (body.name === "describe_asset_definition" && hideDefinition) {
      await route.fulfill({ json: { code: "workflow_unauthorized" } });
      return;
    }
    if (body.name === "upload_asset_image") {
      keys.push(body.request_key);
      if (keys.length === 1) {
        const actual = await route.fetch();
        assert.ok((await actual.json()).data);
        await route.fulfill({ json: { code: "workflow_unavailable" } });
        return;
      }
    }
    await route.continue();
  });
  async function upload(color) {
    const data = await page.evaluate((fill) => {
      const canvas = document.createElement("canvas");
      canvas.width = 64;
      canvas.height = 32;
      const ctx = canvas.getContext("2d");
      ctx.fillStyle = fill;
      ctx.fillRect(0, 0, 64, 32);
      if (fill === "blue") {
        // A high-entropy PNG exceeds 2 MiB once duplicated in the MCP response.
        canvas.width = 500;
        canvas.height = 500;
        const pixels = ctx.createImageData(canvas.width, canvas.height);
        for (let n = 0; n < pixels.data.length; n += 65536)
          crypto.getRandomValues(pixels.data.subarray(n, n + 65536));
        ctx.putImageData(pixels, 0, 0);
      }
      return canvas.toDataURL().split(",")[1];
    }, color);
    if (color === "blue") {
      const bytes = Buffer.from(data, "base64").length;
      assert.ok(bytes > 800000 && bytes <= 1048576, `unexpected PNG size ${bytes}`);
    }
    await click("上传图片");
    await page
      .locator("input[type=file]")
      .setInputFiles({ name: "drink.png", mimeType: "image/png", buffer: Buffer.from(data, "base64") });
    await click(color === "red" ? "确认入库" : "替换并保留旧图");
    if (color === "red") {
      await page.getByRole("alert").waitFor();
      await click("确认入库");
    }
    await page.getByAltText("主图预览").waitFor();
    assert.equal(
      await page.getByAltText("主图预览").evaluate((img) => img.naturalWidth),
      color === "blue" ? 500 : 64,
    );
  }
  await upload("red");
  assert.ok(keys[0] && keys[0] === keys[1]);
  const original = (await app("list_asset_resources", { asset_id })).items[0].resource_id;
  async function generate() {
    let job = await workflow("submit_job", { version_id, inputs: { image: original } }, true);
    for (let n = 0; n < 100 && job.status !== "succeeded"; n++) {
      await new Promise((resolve) => setTimeout(resolve, 100));
      job = await workflow("get_job", { job_id: job.job_id });
    }
    assert.equal(job.status, "succeeded");
    return job.outputs.image;
  }
  const image = await generate();
  await generate();
  await click("关联生成结果");
  await page.getByRole("combobox", { name: "同声明生成结果", exact: true }).selectOption(image);
  await click("确认入库");
  await page.getByAltText("特写预览").waitFor();
  await click("追溯来源");
  await page.getByText(`输入 image　${original}`, { exact: true }).waitFor();
  await upload("blue");
  await label("显示历史").check();
  await page.getByRole("combobox", { name: "查看图片", exact: true }).selectOption("2");
  await click("查看下游");
  await page.locator(".ma-path").nth(1).waitFor();
  assert.equal(await page.locator(".ma-path").count(), 2);
  assert.equal((await app("list_asset_resources", { asset_id, history: true })).items.length, 3);
  await page.keyboard.press("Escape");
  hideDefinition = true;
  await click("无糖汽水");
  await button("重试读取声明").waitFor();
  for (const name of ["上传图片", "编辑资产", "关联生成结果"]) {
    assert.equal(await button(name).count(), 0);
  }
  assert.equal(await page.getByRole("dialog").getByText(definition_id, { exact: true }).count(), 0);
  await page.keyboard.press("Escape");
  hideDefinition = false;
  await click("退出登录");
  await login(APP_READ);
  await click("无糖汽水");
  await page.getByAltText("主图预览").waitFor();
  assert.equal(await button("上传图片").count(), 0);
  await page.keyboard.press("Escape");
  await click("范围与发现");
  await ready();
  await click("分类目录");
  assert.equal(await button("保存分类").count(), 0);
  assert.deepEqual(errors, []);
  console.log(
    "Asset browser passed: taxonomy, mapping, release applicability, upload, generated admission, replacement, two-way trace and read-only access.",
  );
} finally {
  await browser.close();
}
