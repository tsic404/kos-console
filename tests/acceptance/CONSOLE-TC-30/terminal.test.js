// CONSOLE-TC-30's browser half: the narrow-window confirmation journey. Choosing
// a namespace, Pod and container must not create a session until the user
// confirms; a confirmed connection the executor refuses keeps its target and
// failure reason on the page, accepts no input and never reconnects on its own;
// an account with no permitted target is told so instead of getting a prompt;
// and a Guest gets no entry (CONSOLE-AC-17, CONSOLE-C-8 to CONSOLE-C-12,
// CONSOLE-C-17, CONSOLE-C-18).

import assert from "node:assert/strict";
import test from "node:test";

import { createShell } from "../../../assets/app.js";
import { EMPTY_TARGETS } from "../../../assets/terminal.js";

// jsonResponse is one control-plane answer as fetch hands it back.
function jsonResponse(body, { status = 200 } = {}) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

// listeningStub is the document and window a browser would hand the page; it
// records the listeners so a test dispatches the events the user produces.
function listeningStub() {
  const rootListeners = {};
  const windowListeners = {};
  const root = {
    innerHTML: "",
    dataset: {},
    addEventListener(type, handler) {
      (rootListeners[type] ||= []).push(handler);
    },
    removeEventListener(type, handler) {
      rootListeners[type] = (rootListeners[type] || []).filter((entry) => entry !== handler);
    },
  };
  const document = { getElementById: (id) => (id === "terminal" ? root : null) };
  const window = {
    location: { hash: "" },
    addEventListener(type, handler) {
      (windowListeners[type] ||= []).push(handler);
    },
    removeEventListener(type, handler) {
      windowListeners[type] = (windowListeners[type] || []).filter((entry) => entry !== handler);
    },
  };
  const fire = (target, type, event) => {
    for (const handler of (target === window ? windowListeners : rootListeners)[type] || []) handler(event);
  };
  return { root, document, window, fire };
}

function rowStub(attrs) {
  return { dataset: attrs };
}
function changeEvent(field, row, value) {
  return { target: { dataset: { field }, value, closest: () => row } };
}
function clickEvent(action, attrs = {}) {
  return { target: { dataset: { action, ...attrs } }, preventDefault() {} };
}

// controlPlane is a scripted terminal surface: the page projection, the session
// routes and the create refusal a case scripts.
function controlPlane({ page, registry = [{ id: "terminal" }], createFailure = null } = {}) {
  const calls = [];
  const sessions = {};
  const token = "terminal-token";
  let next = 1;
  const fetchFn = async (path, init = {}) => {
    const method = init.method || "GET";
    const body = init.body ? JSON.parse(init.body) : null;
    calls.push({ path, method, body });
    if (path === "/api/v1/pages") return jsonResponse({ items: registry });
    if (path === "/api/v1/pages/terminal") return jsonResponse(page);
    if (method === "POST" && path === "/api/v1/terminal/sessions") {
      if (createFailure) return jsonResponse({ error: createFailure }, { status: 503 });
      const sid = `s-${next++}`;
      sessions[sid] = {
        sessionId: sid,
        targetType: body.targetType,
        targetId: body.targetId,
        targetUid: body.targetUid,
        namespace: body.namespace,
        container: body.container,
        executionIdentity: body.targetType === "node" ? "root@node" : `container:${body.namespace}/${body.targetId}/${body.container}`,
        state: "connecting",
        expiresAt: "2026-11-25T10:05:00Z",
        idleTimeoutMinutes: 10,
        limits: { account: 4, target: 4 },
        usage: { account: 1, target: 1 },
        token,
      };
      return jsonResponse(sessions[sid], { status: 201 });
    }
    const [route] = path.split("?");
    const match = route.match(/^\/api\/v1\/terminal\/sessions\/([^/]+)(\/[a-z]+)?$/);
    if (!match) return jsonResponse({ error: { code: "not_found", message: "无此路径" } }, { status: 404 });
    const id = match[1];
    const suffix = match[2] || "";
    if (method === "POST" && suffix === "/attach") {
      sessions[id].state = "connected";
      return jsonResponse(sessions[id]);
    }
    if (method === "GET" && suffix === "") return jsonResponse(sessions[id]);
    if (method === "POST" && suffix === "/renew") return jsonResponse({ ...sessions[id], token });
    if (method === "POST" && suffix === "/input") return jsonResponse({ sequence: 1, result: "accepted" });
    if (method === "DELETE" && suffix === "") {
      sessions[id].state = "closed";
      return jsonResponse(sessions[id]);
    }
    if (method === "GET" && suffix === "/audit") return jsonResponse({ items: [] });
    return jsonResponse({ error: { code: "not_found", message: "无此路径" } }, { status: 404 });
  };
  return { fetchFn, calls, sessions };
}

// podPage is the terminal projection for an account holding one multi-container
// Pod in namespace home. Neither container is preselected.
function podPage() {
  return {
    id: "terminal",
    title: "终端",
    stale: false,
    items: [
      { id: "target-types", value: { pod: { available: true } } },
      { id: "node-targets", value: { items: [], reason: "", empty: EMPTY_TARGETS } },
      {
        id: "pod-targets",
        value: {
          items: [{ namespace: "home", application: "shop", pod: "shop-0", targetUid: "uid-shop-0", containers: ["web", "worker"], selectedContainer: "" }],
          reason: "",
          empty: EMPTY_TARGETS,
        },
      },
      { id: "session-state", value: null },
      { id: "session-audit", value: null },
    ],
  };
}

// emptyPage is the terminal projection for an account with no permitted target.
function emptyPage() {
  return {
    id: "terminal",
    title: "终端",
    stale: false,
    items: [
      { id: "target-types", value: { pod: { available: true } } },
      { id: "node-targets", value: { items: [], reason: "节点目标只列获准建立会话的节点", empty: EMPTY_TARGETS } },
      { id: "pod-targets", value: { items: [], reason: "Pod 候选来自所属应用的投影", empty: EMPTY_TARGETS } },
      { id: "session-state", value: null },
      { id: "session-audit", value: null },
    ],
  };
}

const POD_ROW = {
  target: "pod",
  targetId: "shop-0",
  targetUid: "uid-shop-0",
  namespace: "home",
  container: "",
};

function creates(plane) {
  return plane.calls.filter((call) => call.method === "POST" && call.path === "/api/v1/terminal/sessions");
}

// choosePod drives the two controls the journey uses: the target row and the
// container picker of that row.
function choosePod(stub, containers) {
  stub.fire(stub.root, "change", changeEvent("target-type", rowStub(POD_ROW)));
  stub.fire(stub.root, "change", changeEvent("container", rowStub(POD_ROW), containers));
}

test("cancel_after_target_choice__creates_no_session", async () => {
  const plane = controlPlane({ page: podPage() });
  const stub = listeningStub();
  const shell = createShell({ document: stub.document, window: stub.window, fetchFn: plane.fetchFn });
  await shell.settle();

  choosePod(stub, "worker");

  // The confirmation keeps the chosen target, namespace, container and the
  // identity the connection would use, and offers the design's cancel entry
  // (CONSOLE-C-9, CONSOLE-C-18).
  assert.match(stub.root.innerHTML, /data-confirm-namespace="home"/);
  assert.match(stub.root.innerHTML, /data-confirm-container="worker"/);
  assert.match(stub.root.innerHTML, /data-identity="容器身份"/);
  assert.match(stub.root.innerHTML, /目标 shop-0 的执行身份：容器身份/);
  assert.match(stub.root.innerHTML, /data-action="cancel"[^>]*>取消</);

  // Cancelling is a real control: it returns the page to an unselected target
  // and sends no create, attach, input or end.
  stub.fire(stub.root, "click", clickEvent("cancel"));
  await shell.settle();

  assert.equal(creates(plane).length, 0, "cancelling the confirmation must not create a session");
  assert.match(stub.root.innerHTML, /未选择目标/);
  assert.match(stub.root.innerHTML, /data-action="connect"[^>]*disabled/);
  assert.match(stub.root.innerHTML, /data-action="cancel"[^>]*disabled/);
  assert.doesNotMatch(stub.root.innerHTML, /data-session="/);
  const attempted = plane.calls.filter((call) => call.method === "DELETE" || /\/(attach|input|renew)$/.test(call.path));
  assert.deepEqual(attempted, [], "cancelling must not attach, input, renew or end anything");
});

test("executor_refusal__shows_target_and_reason_without_input_or_reconnect", async () => {
  const plane = controlPlane({
    page: podPage(),
    createFailure: { code: "terminal_executor_unavailable", message: "执行器不可用，不能建立会话", stage: "connect" },
  });
  const stub = listeningStub();
  const shell = createShell({ document: stub.document, window: stub.window, fetchFn: plane.fetchFn });
  await shell.settle();

  choosePod(stub, "worker");
  stub.fire(stub.root, "click", clickEvent("connect"));
  await shell.settle();

  // One confirmed request, carrying the target the user chose.
  const sent = creates(plane);
  assert.equal(sent.length, 1, "one confirmation must send exactly one create");
  assert.deepEqual(sent[0].body, {
    extension: "kos-console",
    targetType: "pod",
    targetId: "shop-0",
    targetUid: "uid-shop-0",
    namespace: "home",
    container: "worker",
  });

  // The failure area keeps the target and shows the executor's own reason; it is
  // not dressed up as a connected session (CONSOLE-C-12, CONSOLE-C-18).
  const area = stub.root.innerHTML.slice(stub.root.innerHTML.indexOf('class="session-area"'));
  assert.ok(area.length > 0, "a refused creation must still show the session area with its target");
  assert.match(area, /data-state="failed"/);
  assert.match(area, /data-target="shop-0"/);
  assert.match(area, /data-container="worker"/);
  assert.match(area, /data-failure="terminal_executor_unavailable"/);
  assert.match(area, /执行器不可用，不能建立会话/);
  assert.doesNotMatch(area, /data-state="connected"/);
  assert.match(area, /<textarea[^>]*disabled/);
  assert.match(area, /<button type="submit"[^>]*disabled/);

  // The failure area offers no way to input, and no input/attach/renew/end
  // request follows a creation that never produced a session.
  const attempted = plane.calls.filter((call) => call.method === "DELETE" || /\/(attach|input|renew)$/.test(call.path));
  assert.deepEqual(attempted, [], "a failed session must accept no input and need no end");

  // A refresh never retries the creation by itself (CONSOLE-C-12, KOSD-C-91).
  await shell.refresh();
  assert.equal(creates(plane).length, 1, "the page must not reconnect on its own");
  assert.match(stub.root.innerHTML, /data-failure="terminal_executor_unavailable"/);
});

test("no_permitted_target__states_it_without_a_prompt", async () => {
  const plane = controlPlane({ page: emptyPage() });
  const stub = listeningStub();
  const shell = createShell({ document: stub.document, window: stub.window, fetchFn: plane.fetchFn });
  await shell.settle();

  const html = stub.root.innerHTML;
  assert.match(html, /data-empty="node-targets"/);
  assert.match(html, /data-empty="pod-targets"/);
  assert.match(html, new RegExp(EMPTY_TARGETS));
  assert.doesNotMatch(html, /data-input=/);
  assert.doesNotMatch(html, /data-session="/);
});

test("guest_without_the_page__has_no_entry", async () => {
  const plane = controlPlane({ page: podPage(), registry: [] });
  const stub = listeningStub();
  const shell = createShell({ document: stub.document, window: stub.window, fetchFn: plane.fetchFn });
  await shell.settle();

  const html = stub.root.innerHTML;
  assert.match(html, /data-state="hidden"/);
  assert.doesNotMatch(html, /data-panel=/);
  assert.doesNotMatch(html, /data-action="connect"/);
  assert.doesNotMatch(html, /data-input=/);
  const paths = plane.calls.map((call) => call.path);
  assert.deepEqual(paths, ["/api/v1/pages"], "a Guest must not even read the page projection");
});
