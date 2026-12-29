/* Exercise the packaged host as an independent consumer. No backend or workspace is needed. */
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { chromium } from "playwright";
import { build } from "vite";

const fixtures = new Map();
const manifests = {};
for (const service of ["shelf", "map"]) {
  const bundle = `(()=>{
    const {React,registerPanel,events}=window.tos;
    const service="${service}";
    registerPanel({
      id:service,label:()=>service,hostApi:"nap.panel/v1",
      component:({host,instanceId,target})=>{
        const [count,setCount]=React.useState(0);
        const [lang,setLanguage]=React.useState("en");
        React.useEffect(()=>events.on("lang.change",setLanguage),[]);
        React.useEffect(()=>{
          window.handles[target.key]=host;
          host.invoke("listen",{key:target.key}).catch(error=>{window.cancelled[target.key]=error.kind});
        },[host]);
        if(target.broken)throw Error("fixture");
        return React.createElement("button",{id:target.key,"data-id":instanceId,
          onClick:()=>setCount(value=>value+1)},service+" "+count+" "+lang);
      }
    });
  })()`;
  const sha256 = createHash("sha256").update(bundle).digest("hex");
  const bundlePath = `/panels/${service}/bundle.js?sha256=${sha256}`;
  fixtures.set(bundlePath, bundle);
  manifests[service] = {
    service,
    plugin: `${service}-plugin`,
    version: "1.0",
    panel: service,
    hostApi: "nap.panel/v1",
    bundlePath,
    sha256,
    actions: ["listen", "deny"],
  };
}
const fixture = `
import { ServicePanel, setPanelLanguage } from "@media-infra/panel-sdk";
import { createElement } from "react";
import { createRoot } from "react-dom/client";
const root=createRoot(document.getElementById("root"));
const manifests=${JSON.stringify(manifests)};
window.handles={};
window.cancelled={};
window.panelClosed=0;
window.lang=setPanelLanguage;
const options={
  basePath:"/panels",describe:async service=>manifests[service],
  actions:{listen:(input,signal)=>new Promise((_,reject)=>signal.addEventListener("abort",()=>reject(Error("abort")),{once:true}))}
};
const panels=[
  {service:"shelf",target:{key:"first"}},
  {service:"shelf",target:{key:"second"}},
  {service:"map",target:{key:"third"}}
];
window.render=(removed,broken)=>root.render(panels.slice(removed).map(({service,target})=>createElement(ServicePanel,{
  service,options,key:target.key,target:target.key===broken?{...target,broken:true}:target,
  onNavigate(){},onClose(){window.panelClosed++},onDirtyChange(){},onSaved(){},
  fallback:error=>"failed:"+error.code
})));
window.render(0);
`;
const { output } = await build({
  configFile: false,
  logLevel: "error",
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  plugins: [
    {
      name: "fixture",
      resolveId(id) {
        if (id === "panel-fixture") return id;
      },
      load(id) {
        if (id === "panel-fixture") return fixture;
      },
    },
  ],
  build: { write: false, rollupOptions: { input: "panel-fixture" } },
});
const consumer = output.find((asset) => asset.type === "chunk" && asset.isEntry);
const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(6500);
  const loads = [];
  await page.route("**/*", (route) => {
    const { pathname, search } = new URL(route.request().url());
    if (pathname === "/")
      return route.fulfill({
        contentType: "text/html",
        body: '<div id="root"></div><script type="module" src="/consumer.js"></script>',
      });
    if (pathname === "/consumer.js")
      return route.fulfill({ contentType: "application/javascript", body: consumer.code });
    const path = pathname + search;
    if (!fixtures.has(path)) return route.abort();
    loads.push(path);
    return route.fulfill({ contentType: "application/javascript", body: fixtures.get(path) });
  });
  await page.goto("https://product.invalid");
  await page.locator("#third").waitFor();
  await page.waitForFunction(() => Object.keys(window.handles).length === 3);
  assert.equal(loads.length, 2);
  assert.equal(
    new Set(await page.locator("button").evaluateAll((elements) => elements.map((e) => e.dataset.id))).size,
    3,
  );
  await page.locator("#first").click();
  await page.evaluate(() => window.lang("fr"));
  await page.getByText("shelf 1 fr").waitFor();
  assert.equal(await page.locator("#second").textContent(), "shelf 0 fr");
  assert.equal(await page.locator("#third").textContent(), "map 0 fr");
  assert.deepEqual(await page.evaluate(() => window.handles.second.actions), ["listen"]);
  await page.evaluate(() => window.render(1));
  await page.waitForFunction(() => window.cancelled.first === "aborted");
  assert.deepEqual(await page.evaluate(() => window.cancelled), { first: "aborted" });
  assert.equal(
    await page.evaluate(() => {
      window.handles.first.onClose();
      return window.panelClosed;
    }),
    0,
  );
  await page.evaluate(() => window.render(1, "second"));
  await page.getByText("failed:runtime_error").waitFor();
  await page.locator("#third").click();
  await page.getByText("map 1 fr").waitFor();
  assert.equal(loads.length, 2);
  console.log("独立 SDK 消费已验证两种服务、并发实例、共享制品、语言订阅、请求中止、迟到事件与错误隔离。");
} finally {
  await browser.close();
}
