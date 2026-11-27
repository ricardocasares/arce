// arce.js: the browser kernel of Arce.
//
// The app (init, update, view, subscriptions) runs in WebAssembly. As in
// Elm, this kernel owns everything that touches the browser:
//
//   - the virtual DOM: diffing each view against the last and patching
//   - hydration: adopting the server-rendered DOM, repairing any mismatch
//   - delegating DOM events back to the app
//   - running effects: fetch, timers, history, focus, ports
//   - subscriptions, and intercepting same-origin links and the back button
//
// Messages to wasm are NUL-separated fields. Replies are JSON arrays of
// operations. See src/arce/client.lis for the protocol.
(() => {
  "use strict";

  const script = document.currentScript;
  const wasmUrl = (script && script.dataset.wasm) || "/_arce/app.wasm";
  const root = document.getElementById("arce");
  const enc = new TextEncoder();
  const dec = new TextDecoder();
  const NUL = "\u0000";

  let exports = null;
  let memory = null;

  // ---------------------------------------------------------------------
  // Bridge to wasm
  // ---------------------------------------------------------------------

  const queue = [];
  let busy = false;

  // Messages are queued and drained one at a time, so wasm is never
  // re-entered while it runs, even when a patch triggers an event.
  function deliver(msg) {
    queue.push(msg);
    if (busy || !exports) return;
    busy = true;
    try {
      while (queue.length) {
        const next = queue.shift();
        if (window.ARCE_DEBUG) console.log("arce ←", JSON.stringify(next.split(NUL)));
        const bytes = enc.encode(next);
        const ptr = exports.arce_buf(bytes.length) >>> 0;
        new Uint8Array(memory.buffer, ptr, bytes.length).set(bytes);
        exports.arce_recv(bytes.length);
      }
    } finally {
      busy = false;
    }
  }

  const text = (ptr, len) => dec.decode(new Uint8Array(memory.buffer, ptr >>> 0, len));

  function receive(ptr, len) {
    const json = text(ptr, len);
    if (window.ARCE_DEBUG) console.log("arce →", json);
    for (const op of JSON.parse(json)) {
      if (op[0] === "view") render(op[1], op[2], op[3]);
      else effect(op[1], op[2], op.slice(3));
    }
  }

  // ---------------------------------------------------------------------
  // WASI preview1, minimal. TinyGo's browser build imports none of this;
  // the standard Go fallback needs a little of it.
  // ---------------------------------------------------------------------

  const lines = ["", "", ""];
  const view = () => new DataView(memory.buffer);
  const sizes = (a, b) => {
    view().setUint32(a, 0, true);
    view().setUint32(b, 0, true);
    return 0;
  };

  const wasi = new Proxy(
    {
      fd_write(fd, iovs, count, written) {
        const v = view();
        let total = 0;
        for (let i = 0; i < count; i++) {
          const len = v.getUint32(iovs + i * 8 + 4, true);
          lines[fd] = (lines[fd] || "") + text(v.getUint32(iovs + i * 8, true), len);
          total += len;
        }
        const nl = lines[fd].lastIndexOf("\n");
        if (nl >= 0) {
          (fd === 2 ? console.error : console.log)(lines[fd].slice(0, nl));
          lines[fd] = lines[fd].slice(nl + 1);
        }
        v.setUint32(written, total, true);
        return 0;
      },
      random_get(ptr, len) {
        for (let i = 0; i < len; i += 65536) {
          crypto.getRandomValues(new Uint8Array(memory.buffer, ptr + i, Math.min(65536, len - i)));
        }
        return 0;
      },
      clock_time_get(id, _precision, out) {
        const ns = id === 0 ? BigInt(Date.now()) * 1000000n : BigInt(Math.round(performance.now() * 1e6));
        view().setBigUint64(out, ns, true);
        return 0;
      },
      args_sizes_get: sizes,
      environ_sizes_get: sizes,
      args_get: () => 0,
      environ_get: () => 0,
      sched_yield: () => 0,
      // No preopened directories: EBADF ends Go's preopen scan.
      fd_prestat_get: () => 8,
      fd_fdstat_get(fd, out) {
        if (fd > 2) return 8;
        new Uint8Array(memory.buffer, out, 24).fill(0);
        view().setUint8(out, 2); // character device
        return 0;
      },
      // Reports every subscription as ready. Only Go's runtime reaches this,
      // for short sleeps; nothing in Arce blocks.
      poll_oneoff(subs, events, count, ready) {
        const v = view();
        for (let i = 0; i < count; i++) {
          v.setBigUint64(events + i * 32, v.getBigUint64(subs + i * 48, true), true);
          v.setUint16(events + i * 32 + 8, 0, true);
          v.setUint8(events + i * 32 + 10, v.getUint8(subs + i * 48 + 8));
        }
        v.setUint32(ready, count, true);
        return 0;
      },
    },
    { get: (target, name) => target[name] || (() => 52) }, // ENOSYS
  );

  // ---------------------------------------------------------------------
  // Virtual DOM
  //
  // A node is a string (text) or [tag, [name, value, ...], children,
  // [event, listener id, ...]].
  // ---------------------------------------------------------------------

  let current = null;

  // The HTML parser merges adjacent text and drops empty text, so views are
  // normalised the same way before they are compared with the DOM.
  function normalize(nodes) {
    const out = [];
    for (const n of nodes) {
      if (typeof n !== "string") {
        n[2] = normalize(n[2]);
        out.push(n);
      } else if (n) {
        if (typeof out[out.length - 1] === "string") out[out.length - 1] += n;
        else out.push(n);
      }
    }
    return out;
  }

  const pairs = (flat) => {
    const o = {};
    for (let i = 0; i < flat.length; i += 2) o[flat[i]] = flat[i + 1];
    return o;
  };

  const PROPS = { value: "", checked: false, selected: false };

  function setAttr(el, name, value) {
    el.setAttribute(name, value);
    // Keep live form state in sync with the model, as Elm does.
    if (name === "value") {
      if (el.value !== value) el.value = value;
    } else if (name in PROPS) {
      el[name] = true;
    }
  }

  function removeAttr(el, name) {
    el.removeAttribute(name);
    if (name in PROPS) el[name] = PROPS[name];
  }

  function bind(el, node) {
    el.__on = pairs(node[3]);
    for (const type in el.__on) listen(type);
  }

  function create(node) {
    if (typeof node === "string") return document.createTextNode(node);
    const el = document.createElement(node[0]);
    for (let i = 0; i < node[1].length; i += 2) setAttr(el, node[1][i], node[1][i + 1]);
    bind(el, node);
    for (const child of node[2]) el.append(create(child));
    return el;
  }

  function patch(dom, old, node) {
    if (typeof node === "string" || typeof old === "string" || old[0] !== node[0]) {
      if (typeof node === "string" && typeof old === "string") {
        if (old !== node) dom.data = node;
      } else {
        dom.replaceWith(create(node));
      }
      return;
    }
    const before = pairs(old[1]);
    const after = pairs(node[1]);
    for (const k in after) if (before[k] !== after[k]) setAttr(dom, k, after[k]);
    for (const k in before) if (!(k in after)) removeAttr(dom, k);
    bind(dom, node);
    patchChildren(dom, old[2], node[2]);
  }

  function patchChildren(el, old, nodes) {
    const kids = el.childNodes;
    for (let i = 0; i < nodes.length; i++) {
      if (i < old.length) patch(kids[i], old[i], nodes[i]);
      else el.append(create(nodes[i]));
    }
    while (kids.length > nodes.length) el.lastChild.remove();
  }

  // Adopts server-rendered DOM: true if it matches the view exactly, in
  // which case listeners are bound and nothing is re-created.
  function hydrate(el, nodes) {
    const kids = el.childNodes;
    if (kids.length !== nodes.length) return false;
    return nodes.every((node, i) => {
      const dom = kids[i];
      if (typeof node === "string") return dom.nodeType === 3 && dom.data === node;
      if (dom.nodeType !== 1 || dom.localName !== node[0]) return false;
      const attrs = pairs(node[1]);
      if (dom.attributes.length !== Object.keys(attrs).length) return false;
      for (const k in attrs) if (dom.getAttribute(k) !== attrs[k]) return false;
      bind(dom, node);
      return hydrate(dom, node[2]);
    });
  }

  function render(title, tree, subs) {
    tree = normalize(tree);
    if (current) {
      patchChildren(root, current, tree);
    } else {
      if (!hydrate(root, tree)) {
        if (root.firstChild) console.warn("arce: server and browser views differ; re-rendering");
        root.replaceChildren(...tree.map(create));
      }
      started();
    }
    current = tree;
    if (document.title !== title) document.title = title;
    syncSubs(subs);
  }

  // ---------------------------------------------------------------------
  // Events
  // ---------------------------------------------------------------------

  const listening = new Set();

  // One capturing listener per event type, on the root. Capturing also
  // catches events that do not bubble, such as focus and blur.
  function listen(type) {
    if (listening.has(type)) return;
    listening.add(type);
    root.addEventListener(type, onEvent, true);
  }

  function onEvent(e) {
    for (let el = e.target; el && el !== root; el = el.parentNode) {
      const id = el.__on && el.__on[e.type];
      if (id !== undefined) {
        const flags = el.getAttribute("data-on-" + e.type) || "";
        if (flags.includes("p")) e.preventDefault();
        deliver(["event", id, payload(e)].join(NUL));
        if (flags.includes("s")) {
          e.stopPropagation();
          return;
        }
      }
      if (!e.bubbles) return;
    }
  }

  // kind, checked, key, value: the value goes last, since only it can hold
  // arbitrary text.
  function payload(e) {
    const t = e.target || {};
    const value = typeof t.value === "string" ? t.value : "";
    return [e.type, t.checked ? "1" : "0", e.key || "", value].join(NUL);
  }

  // ---------------------------------------------------------------------
  // Navigation
  // ---------------------------------------------------------------------

  const here = () => location.pathname + location.search + location.hash;
  const urlChanged = () => deliver("url" + NUL + here());

  function onLinkClick(e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = e.target.closest && e.target.closest("a[href]");
    if (!a || (a.target && a.target !== "_self") || a.hasAttribute("download") || a.relList.contains("external")) {
      return;
    }
    const url = new URL(a.href, location.href);
    if (url.origin !== location.origin) return;
    // Let the browser handle jumps within the current page.
    if (url.hash && url.pathname === location.pathname && url.search === location.search) return;
    e.preventDefault();
    if (url.href !== location.href) history.pushState(null, "", url.href);
    urlChanged();
  }

  // Links and the back button stay ordinary page loads, rendered by the
  // server, until the app is running.
  function started() {
    document.addEventListener("click", onLinkClick);
    addEventListener("popstate", urlChanged);
  }

  // ---------------------------------------------------------------------
  // Effects
  // ---------------------------------------------------------------------

  function effect(seq, kind, args) {
    const done = (result) => deliver("result" + NUL + seq + NUL + result);
    switch (kind) {
      case "http": {
        const [method, url, body, ...flat] = args;
        const headers = new Headers();
        for (let i = 0; i + 1 < flat.length; i += 2) headers.append(flat[i], flat[i + 1]);
        fetch(url, { method, headers, body: body || undefined })
          .then((res) => res.text().then((t) => done(res.status + "|" + t)))
          .catch((err) => done("0|" + err.message));
        break;
      }
      case "now":
        done(Date.now());
        break;
      case "random": {
        const r = crypto.getRandomValues(new Uint32Array(2));
        done((r[0] & 0x1fffff) * 4294967296 + r[1]);
        break;
      }
      case "after":
        setTimeout(() => done(""), +args[0]);
        break;
      case "push":
      case "replace":
        history[kind + "State"](null, "", args[0]);
        urlChanged();
        break;
      case "load":
        location.href = args[0];
        break;
      case "back":
        history.go(-args[0]);
        break;
      case "focus":
      case "blur": {
        const el = document.getElementById(args[0]);
        if (el) el[kind]();
        break;
      }
      case "port":
        for (const fn of outgoing[args[0]] || []) fn(args[1]);
        break;
    }
  }

  // ---------------------------------------------------------------------
  // Subscriptions and ports
  // ---------------------------------------------------------------------

  const active = new Map();
  const incoming = {};
  const outgoing = {};

  // Starts subscriptions that are new in this view and stops the ones that
  // are gone. Each entry is [key, kind, arg].
  function syncSubs(subs) {
    const wanted = new Map(subs.map((s) => [s[0], s]));
    for (const [key, stop] of active) {
      if (!wanted.has(key)) {
        stop();
        active.delete(key);
      }
    }
    for (const [key, [, kind, arg]] of wanted) {
      if (!active.has(key)) active.set(key, subscribe(key, kind, arg));
    }
  }

  function subscribe(key, kind, arg) {
    const fire = (data) => deliver("sub" + NUL + key + NUL + data);
    if (kind === "every") {
      const id = setInterval(() => fire(Date.now()), +arg);
      return () => clearInterval(id);
    }
    if (kind === "window") {
      const handler = (e) => fire(payload(e));
      addEventListener(arg, handler);
      return () => removeEventListener(arg, handler);
    }
    (incoming[arg] ||= new Set()).add(fire);
    return () => incoming[arg].delete(fire);
  }

  // The JavaScript side of ports, as in Elm. Data travels as strings;
  // anything else is sent as JSON.
  window.Arce = {
    ports: {
      // Sends data to `sub.port(name, ...)` subscriptions.
      send(name, data) {
        for (const fn of incoming[name] || []) fn(typeof data === "string" ? data : JSON.stringify(data));
      },
      // Receives data from `cmd.port(name, ...)`. Returns an unsubscribe function.
      subscribe(name, fn) {
        (outgoing[name] ||= new Set()).add(fn);
        return () => outgoing[name].delete(fn);
      },
    },
  };

  // ---------------------------------------------------------------------
  // Boot
  // ---------------------------------------------------------------------

  async function boot() {
    const imports = {
      wasi_snapshot_preview1: wasi,
      arce: { send: receive, log: (ptr, len) => console.log(text(ptr, len)) },
    };
    let instance;
    try {
      ({ instance } = await WebAssembly.instantiateStreaming(fetch(wasmUrl), imports));
    } catch {
      // Servers that send the wrong Content-Type defeat streaming.
      const bytes = await (await fetch(wasmUrl)).arrayBuffer();
      ({ instance } = await WebAssembly.instantiate(bytes, imports));
    }
    memory = instance.exports.memory;
    // The module is a reactor: initialise the runtime, then run main, which
    // registers the app and returns. The module stays live, and its exports
    // are how messages get in.
    instance.exports._initialize();
    instance.exports.arce_start();
    exports = instance.exports;

    const journal = document.getElementById("arce-journal");
    for (const [seq, result] of JSON.parse((journal && journal.textContent) || "[]")) {
      deliver("j" + NUL + seq + NUL + result);
    }
    deliver("boot" + NUL + here());
  }

  boot().catch((err) => console.error("arce: failed to start", err));
})();
