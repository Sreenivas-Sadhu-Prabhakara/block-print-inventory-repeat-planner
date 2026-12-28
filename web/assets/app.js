/* Block-Print Inventory & Repeat Planner — the local interface.
 *
 * Every rule and every number lives in the Go package behind /api. This file
 * sends what was typed, as typed, and draws the answers; it parses no number
 * and works nothing out for itself, so there is no second copy of the repeat
 * arithmetic to drift from the tested one.
 *
 * Everything is built with createElement and textContent: a block code or a
 * note is whatever the owner typed and goes into the page as text only. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function opt(value, label) { var o = el("option", null, label); o.value = value; return o; }
  function key(s) { return String(s || "").toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " and no answer it could read"); });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* A row of a table that stacks on a phone: each cell carries its column name. */
  function row(table, cells, className) {
    var heads = table.querySelectorAll("thead th");
    var tr = el("tr", className);
    cells.forEach(function (cell, i) {
      var td = el("td");
      td.setAttribute("data-label", heads[i] ? heads[i].textContent : "");
      if (heads[i] && heads[i].classList.contains("num")) td.className = "num";
      if (cell instanceof Node) td.appendChild(cell); else td.textContent = cell === undefined ? "" : String(cell);
      tr.appendChild(td);
    });
    table.querySelector("tbody").appendChild(tr);
    return tr;
  }

  function chip(level, text) { return el("span", "chip " + level, text); }
  function smallBtn(text, onClick) {
    var b = el("button", "small", text);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }

  var state = null;

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + button.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "metres") loadTotals();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  function refresh() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      drawCounts(); drawBlocks(); drawWhere(); drawDesigns(); fillSelects(); drawRuns(); drawSettings();
    }).catch(function (err) { flash("The tool could not be reached: " + (err.message || err), "bad"); });
  }

  /* ---------- status of one block ---------- */
  function statusChip(s) {
    if (s.state === "missing") return chip("red", "missing since " + s.since.replace("T", " "));
    if (s.state === "unknown") return chip("red", "no movement on record");
    if (s.state === "out") return chip(s.overdue ? "red" : "amber", "out with " + s.who + " · " + s.days + " d");
    return chip("green", s.location);
  }

  function drawCounts() {
    var box = byId("counts"); clear(box);
    var n = { in: 0, out: 0, overdue: 0, missing: 0, unknown: 0 };
    state.blocks.forEach(function (s) { n[s.state]++; if (s.overdue) n.overdue++; });
    [["green", n.in, "in place"], ["amber", n.out, "out"], ["red", n.overdue, "out too long"], ["red", n.missing + n.unknown, "missing or unrecorded"]].forEach(function (c) {
      var d = el("div", "c " + c[0]);
      d.appendChild(el("div", "n", c[1])); d.appendChild(el("div", "l", c[2]));
      box.appendChild(d);
    });
  }

  /* ---------- catalogue ---------- */
  var editingBlock = null;

  function drawBlocks() {
    var table = byId("block-table"); clear(table.querySelector("tbody"));
    var f = key(byId("block-filter").value);
    var shown = 0;
    state.blocks.forEach(function (s) {
      var b = s.block;
      if (f && key(b.code).indexOf(f) < 0 && key(b.name).indexOf(f) < 0) return;
      shown++;
      var last = s.lastSeen ? s.lastSeen.replace("T", " ") + (s.state !== "in" && s.lastLoc ? " at " + s.lastLoc : "") : "never";
      row(table, [el("strong", null, b.code), b.name, b.kind, mm(b.width) + " × " + mm(b.height), statusChip(s), last,
        smallBtn("Edit", function () { editBlock(b); })], s.state === "missing" || s.state === "unknown" || s.overdue ? "alarm" : "");
    });
    byId("block-empty").hidden = state.blocks.length > 0;
    if (state.blocks.length && !shown) row(table, ["No block matches “" + byId("block-filter").value + "”.", "", "", "", "", "", ""]);
    var dl = byId("loc-list"); clear(dl);
    state.locations.forEach(function (g) { dl.appendChild(opt(g.location, g.location)); });
  }
  byId("block-filter").addEventListener("input", drawBlocks);

  function mm(l) { var s = (l / 100).toFixed(2); return s.replace(/\.?0+$/, ""); }

  function editBlock(b) {
    editingBlock = b.code;
    byId("block-form-title").textContent = "Correct block " + b.code;
    byId("b-code").value = b.code; byId("b-code").disabled = true;
    byId("b-kind").value = b.kind; byId("b-name").value = b.name;
    byId("b-w").value = mm(b.width); byId("b-h").value = mm(b.height); byId("b-note").value = b.note;
    byId("b-new-only").hidden = true;
    byId("b-save").textContent = "Save correction"; byId("b-cancel").hidden = false;
    byId("block-form").scrollIntoView({ block: "start" });
  }
  function resetBlockForm() {
    editingBlock = null;
    byId("block-form").reset();
    byId("b-code").disabled = false; byId("b-new-only").hidden = false;
    byId("block-form-title").textContent = "Add a block or screen";
    byId("b-save").textContent = "Add to catalogue"; byId("b-cancel").hidden = true;
  }
  byId("b-cancel").addEventListener("click", resetBlockForm);
  byId("block-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { edit: !!editingBlock, code: editingBlock || byId("b-code").value, kind: byId("b-kind").value, name: byId("b-name").value,
      width: byId("b-w").value, height: byId("b-h").value, note: byId("b-note").value };
    if (!editingBlock) { body.location = byId("b-loc").value; body.at = byId("b-at").value; }
    var code = body.code, wasEdit = body.edit;
    api("POST", "api/block", body).then(function (res) {
      resetBlockForm();
      return refresh().then(function () { flash((wasEdit ? "Saved " : "Catalogued ") + code + ". " + (res.message || ""), "ok"); });
    }).catch(fail);
  });

  /* ---------- movements ---------- */
  function drawWhere() {
    var att = byId("attention"); clear(att);
    var bad = state.blocks.filter(function (s) { return s.state === "missing" || s.state === "unknown" || s.overdue; });
    var out = state.blocks.filter(function (s) { return s.state === "out" && !s.overdue; });
    if (!state.blocks.length) att.appendChild(el("p", "empty", "Nothing catalogued yet, so nothing can be accounted for."));
    else if (!bad.length && !out.length) att.appendChild(el("p", "allclear", "Every one of the " + state.blocks.length + " catalogued blocks and screens was last recorded in a place. That is what the log says — only a count on the racks shows what is really there."));
    if (bad.length) {
      var box = el("div", "alertbox bad");
      box.appendChild(el("h3", null, bad.length + " need finding"));
      var ul = el("ul");
      bad.forEach(function (s) {
        var t = s.block.code + ": ";
        if (s.state === "missing") t += "missing since " + s.since.replace("T", " ") + (s.lastLoc ? "; last seen at " + s.lastLoc + " on " + s.lastAt.replace("T", " ") : "");
        else if (s.state === "unknown") t += "no movement on record — its place is unknown";
        else t += "out with " + s.who + " for " + s.days + " days (your limit is " + state.settings.outDays + ")";
        ul.appendChild(el("li", null, t));
      });
      box.appendChild(ul); att.appendChild(box);
    }
    if (out.length) {
      var box2 = el("div", "alertbox warn");
      box2.appendChild(el("h3", null, out.length + " out at the moment"));
      var ul2 = el("ul");
      out.forEach(function (s) { ul2.appendChild(el("li", null, s.block.code + ": with " + s.who + " since " + s.since.replace("T", " "))); });
      box2.appendChild(ul2); att.appendChild(box2);
    }

    var sel = byId("m-block"), was = sel.value; clear(sel);
    sel.appendChild(opt("", "— choose —"));
    state.blocks.forEach(function (s) { sel.appendChild(opt(s.block.code, s.block.code + (s.block.name ? " · " + s.block.name : ""))); });
    sel.value = was;

    var locs = byId("locations"); clear(locs);
    if (!state.locations.length) locs.appendChild(el("p", "empty", "No block is recorded in any place."));
    state.locations.forEach(function (g) {
      var d = el("div", "loc");
      d.appendChild(el("h4", null, g.location + " · " + g.blocks.length));
      d.appendChild(el("p", null, g.blocks.join(", ")));
      locs.appendChild(d);
    });

    var table = byId("move-table"); clear(table.querySelector("tbody"));
    state.moves.forEach(function (m) {
      var what = m.kind;
      if (m.kind === "out") what = "out with " + m.who;
      else if (m.kind === "placed" || m.kind === "seen" || m.kind === "found") what = m.kind + " at " + m.location;
      else if (m.kind === "void") what = "voids no. " + m.voids;
      var action = (m.kind === "void" || m.voided) ? el("span", "hint", m.voided ? "voided" : "") : smallBtn("Void", function () { voidMove(m); });
      row(table, [m.seq, m.block, what, m.at.replace("T", " "), m.recorded.replace("T", " ").slice(0, 16), m.note || "", action], m.voided ? "struck" : "");
    });
    byId("move-empty").hidden = state.moves.length > 0;
  }

  function voidMove(m) {
    var reason = window.prompt("Void entry " + m.seq + " (" + m.block + ", " + m.kind + ")? Say why — the entry stays in the log, marked void.");
    if (reason === null) return;
    api("POST", "api/move", { block: m.block, kind: "void", voids: m.seq, note: reason }).then(function () {
      return refresh().then(function () { flash("Entry " + m.seq + " voided.", "ok"); });
    }).catch(fail);
  }

  function moveFields() {
    var k = byId("m-kind").value;
    byId("m-loc-field").hidden = !(k === "placed" || k === "seen" || k === "found");
    byId("m-who-field").hidden = k !== "out";
  }
  byId("m-kind").addEventListener("change", moveFields);
  byId("move-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var k = byId("m-kind").value, body = { block: byId("m-block").value, kind: k, at: byId("m-at").value, note: byId("m-note").value };
    if (!body.block) { flash("Choose the block or screen first.", "bad"); return; }
    if (!byId("m-loc-field").hidden) body.location = byId("m-loc").value;
    if (k === "out") body.who = byId("m-who").value;
    api("POST", "api/move", body).then(function (res) {
      byId("move-form").reset(); moveFields();
      return refresh().then(function () { flash("Recorded for " + body.block + ". " + (res.message || ""), "ok"); });
    }).catch(fail);
  });

  /* ---------- designs ---------- */
  var draft = { editing: null, passes: [], cws: [] };

  function drawDesigns() {
    var list = byId("design-list"); clear(list);
    byId("design-empty").hidden = state.designs.length > 0;
    state.designs.forEach(function (d) {
      var card = el("div", "design");
      var head = el("div", "dhead");
      head.appendChild(el("h3", null, d.id + (d.name ? " · " + d.name : "")));
      head.appendChild(el("span", "basis", mm(d.repeatW) + " × " + mm(d.repeatH) + " mm · " + d.layout));
      card.appendChild(head);
      var tw = el("div", "tablewrap"); tw.tabIndex = 0;
      var t = el("table", "breakdown stack seq");
      var thead = el("thead"), hr = el("tr");
      hr.appendChild(el("th", null, "Colourway"));
      d.passes.forEach(function (p, i) { hr.appendChild(el("th", null, (i + 1) + ". " + p.block + (p.role ? " (" + p.role + ")" : ""))); });
      thead.appendChild(hr); t.appendChild(thead);
      t.appendChild(el("tbody"));
      d.colourways.forEach(function (c) {
        row(t, [c.name].concat(c.colours.map(function (col) { return col || "not printed"; })));
      });
      tw.appendChild(t); card.appendChild(tw);
      var br = el("div", "btnrow");
      br.appendChild(smallBtn("Edit", function () { editDesign(d); }));
      br.appendChild(smallBtn("Plan this design", function () { byId("p-design").value = d.id; planFields(); show("plan"); }));
      card.appendChild(br);
      list.appendChild(card);
    });
  }

  function editDesign(d) {
    draft = { editing: d.id, passes: d.passes.map(function (p) { return { block: p.block, role: p.role }; }),
      cws: d.colourways.map(function (c) { return { name: c.name, colours: c.colours.slice() }; }) };
    byId("d-id").value = d.id; byId("d-id").disabled = true; byId("d-name").value = d.name;
    byId("d-w").value = mm(d.repeatW); byId("d-h").value = mm(d.repeatH); byId("d-layout").value = d.layout;
    byId("design-form-title").textContent = "Edit design " + d.id;
    byId("d-cancel").hidden = false;
    drawDraft();
    byId("design-form").scrollIntoView({ block: "start" });
  }
  function resetDesign() {
    draft = { editing: null, passes: [{ block: "", role: "" }], cws: [{ name: "", colours: [""] }] };
    byId("design-form").reset(); byId("d-id").disabled = false;
    byId("design-form-title").textContent = "Add a design"; byId("d-cancel").hidden = true;
    drawDraft();
  }
  byId("d-cancel").addEventListener("click", resetDesign);

  function drawDraft() {
    var pbox = byId("d-passes"); clear(pbox);
    draft.passes.forEach(function (p, i) {
      var r = el("div", "passrow");
      r.appendChild(el("span", "pn", (i + 1) + "."));
      var sel = el("select"); sel.setAttribute("aria-label", "Block for pass " + (i + 1));
      sel.appendChild(opt("", "— block —"));
      state.blocks.forEach(function (s) { sel.appendChild(opt(s.block.code, s.block.code + " · " + mm(s.block.width) + "×" + mm(s.block.height))); });
      sel.value = p.block;
      sel.addEventListener("change", function () { p.block = sel.value; });
      var role = el("input"); role.type = "text"; role.value = p.role; role.placeholder = "role, e.g. outline";
      role.setAttribute("aria-label", "Role of pass " + (i + 1));
      role.addEventListener("input", function () { p.role = role.value; });
      r.appendChild(sel); r.appendChild(role);
      if (i > 0) r.appendChild(smallBtn("Up", function () { swap(i - 1, i); }));
      if (draft.passes.length > 1) r.appendChild(smallBtn("Remove", function () {
        draft.passes.splice(i, 1); draft.cws.forEach(function (c) { c.colours.splice(i, 1); }); drawDraft();
      }));
      pbox.appendChild(r);
    });
    var cbox = byId("d-cws"); clear(cbox);
    draft.cws.forEach(function (c, ci) {
      var box = el("div", "cwbox");
      var name = el("input"); name.type = "text"; name.value = c.name; name.placeholder = "colourway name, e.g. Indigo ground";
      name.setAttribute("aria-label", "Colourway " + (ci + 1) + " name");
      name.addEventListener("input", function () { c.name = name.value; });
      var top = el("div", "passrow"); top.appendChild(name);
      if (draft.cws.length > 1) top.appendChild(smallBtn("Remove", function () { draft.cws.splice(ci, 1); drawDraft(); }));
      box.appendChild(top);
      var grid = el("div", "cwgrid");
      c.colours.forEach(function (col, i) {
        var f = el("div", "field");
        var id = "cw" + ci + "p" + i;
        var lab = el("label", null, "Pass " + (i + 1) + " colour"); lab.htmlFor = id;
        var inp = el("input"); inp.type = "text"; inp.id = id; inp.value = col; inp.placeholder = "e.g. black";
        inp.addEventListener("input", function () { c.colours[i] = inp.value; });
        f.appendChild(lab); f.appendChild(inp); grid.appendChild(f);
      });
      box.appendChild(grid); cbox.appendChild(box);
    });
  }
  function swap(a, b) {
    var t = draft.passes[a]; draft.passes[a] = draft.passes[b]; draft.passes[b] = t;
    draft.cws.forEach(function (c) { var x = c.colours[a]; c.colours[a] = c.colours[b]; c.colours[b] = x; });
    drawDraft();
  }
  byId("d-add-pass").addEventListener("click", function () {
    draft.passes.push({ block: "", role: "" }); draft.cws.forEach(function (c) { c.colours.push(""); }); drawDraft();
  });
  byId("d-add-cw").addEventListener("click", function () {
    draft.cws.push({ name: "", colours: draft.passes.map(function () { return ""; }) }); drawDraft();
  });
  byId("design-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var id = draft.editing || byId("d-id").value;
    api("POST", "api/design", { edit: !!draft.editing, id: id, name: byId("d-name").value, repeatW: byId("d-w").value, repeatH: byId("d-h").value,
      layout: byId("d-layout").value, passes: draft.passes, colourways: draft.cws }).then(function () {
      resetDesign();
      return refresh().then(function () { flash("Saved design " + id + ".", "ok"); });
    }).catch(fail);
  });

  /* ---------- selects that depend on the register ---------- */
  function fillSelects() {
    [["p-design", "A repeat of my own (no design)"], ["r-design", "— choose a design —"]].forEach(function (pair) {
      var sel = byId(pair[0]), was = sel.value; clear(sel);
      sel.appendChild(opt("", pair[1]));
      state.designs.forEach(function (d) { sel.appendChild(opt(d.id, d.id + (d.name ? " · " + d.name : ""))); });
      sel.value = was;
    });
    planFields(); fillColourways(false);
  }

  /* ---------- planner ---------- */
  function planFields() {
    var own = !byId("p-design").value;
    byId("p-custom").hidden = !own;
    byId("plan-out").textContent = ""; byId("p-print").hidden = true;
  }
  byId("p-design").addEventListener("change", planFields);
  byId("plan-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { width: byId("p-width").value, widthUnit: byId("p-unit").value, margin: byId("p-margin").value,
      length: byId("p-length").value, design: byId("p-design").value, align: byId("p-align").value };
    if (!body.design) { body.repeatW = byId("p-rw").value; body.repeatH = byId("p-rh").value; body.layout = byId("p-layout").value; }
    api("POST", "api/plan", body).then(function (res) { flash(""); drawPlan(res); }).catch(function (err) {
      byId("plan-out").textContent = ""; byId("p-print").hidden = true; fail(err);
    });
  });
  byId("p-print").addEventListener("click", function () { window.print(); });

  function stat(box, value, label, cls) {
    var d = el("div", "c " + (cls || ""));
    d.appendChild(el("div", "n", value)); d.appendChild(el("div", "l", label)); box.appendChild(d);
  }

  function drawPlan(res) {
    var out = byId("plan-out"); clear(out);
    var p = res.plan, inp = p.input;
    var head = el("div", "result-primary");
    head.appendChild(el("div", "k", "Strikes of each block for " + (inp.length / 100000).toFixed(2) + " m of cloth" + (res.design ? " · design " + res.design.id : "")));
    head.appendChild(el("div", "v", p.totalStrikes.toLocaleString("en-IN")));
    head.appendChild(el("div", "sub", p.fullStrikes.toLocaleString("en-IN") + " full strikes and " + p.partStrikes.toLocaleString("en-IN") + " part-strikes (part of the block falls off the cloth or past the end)."));
    out.appendChild(head);
    var c = el("div", "counts");
    stat(c, mm(p.printable) + " mm", "printable width");
    stat(c, mm(inp.repeatW) + " × " + mm(inp.repeatH), "repeat, mm · " + inp.layout);
    stat(c, p.fullAcross + (p.partAcross ? " + " + p.partAcross + " part" : ""), "strikes across a row", p.partAcross ? "amber" : "green");
    stat(c, p.fullRows + (p.trailRow ? " + part" : ""), "repeats down the length", p.trailRow ? "amber" : "green");
    out.appendChild(c);
    var ul = el("ul", "plannotes");
    p.notes.forEach(function (n) { ul.appendChild(el("li", null, n)); });
    out.appendChild(ul);

    out.appendChild(el("h3", "sub", "Where each column starts, from the inner edge of the left margin"));
    out.appendChild(columnsTable(p.columns, inp.layout === "half-brick" ? "Even rows (1st, 3rd, …)" : "Every row"));
    if (inp.layout === "half-brick") out.appendChild(columnsTable(p.oddColumns, "Odd rows (2nd, 4th, …), shifted half a repeat"));
    if (inp.layout !== "half-brick") out.appendChild(el("p", "hint", "Down the cloth, mark a line every " + mm(inp.repeatH) + " mm from the start" + (inp.layout === "half-drop" ? "; dropped columns start " + mm(inp.repeatH / 2) + " mm lower." : ".")));

    out.appendChild(el("h3", "sub", "The first " + mm(p.previewH) + " mm of cloth"));
    out.appendChild(drawing(p));
    out.appendChild(el("p", "hint", "Solid outlines are full strikes; hatched ones are part-strikes. The drawing is to scale but is not a printing template."));

    if (res.design) drawSequence(out, res.design, res.readiness, p);
    byId("p-print").hidden = false;
  }

  function columnsTable(cols, caption) {
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack colplan");
    t.appendChild(el("caption", null, caption));
    var th = el("thead"), tr = el("tr");
    ["Column", "Starts at, mm", "Width printed, mm", "Drop, mm", ""].forEach(function (h, i) { var x = el("th", i > 0 && i < 4 ? "num" : null, h); tr.appendChild(x); });
    th.appendChild(tr); t.appendChild(th); t.appendChild(el("tbody"));
    cols.forEach(function (col, i) {
      row(t, [i + 1, mm(col.x), mm(col.visible), mm(col.drop), col.part ? chip("amber", "part-strike") : chip("green", "full")]);
    });
    wrap.appendChild(t);
    return wrap;
  }

  var SVGNS = "http://www.w3.org/2000/svg";
  function drawing(p) {
    var svg = document.createElementNS(SVGNS, "svg");
    var w = p.printable, h = p.previewH;
    svg.setAttribute("viewBox", "0 0 " + w + " " + h);
    svg.setAttribute("class", "cloth");
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", "Strike layout for the first " + mm(h) + " mm: " + p.preview.length + " strikes, " + p.preview.filter(function (r) { return r.part; }).length + " of them part-strikes.");
    var defs = document.createElementNS(SVGNS, "defs");
    var pat = document.createElementNS(SVGNS, "pattern");
    pat.setAttribute("id", "hatch"); pat.setAttribute("patternUnits", "userSpaceOnUse");
    var step = Math.max(200, Math.round(w / 60));
    pat.setAttribute("width", step); pat.setAttribute("height", step); pat.setAttribute("patternTransform", "rotate(45)");
    var line = document.createElementNS(SVGNS, "rect");
    line.setAttribute("width", Math.round(step / 3)); line.setAttribute("height", step); line.setAttribute("class", "hatchline");
    pat.appendChild(line); defs.appendChild(pat); svg.appendChild(defs);
    var bg = document.createElementNS(SVGNS, "rect");
    bg.setAttribute("width", w); bg.setAttribute("height", h); bg.setAttribute("class", "bg");
    svg.appendChild(bg);
    var sw = Math.max(40, Math.round(w / 300));
    p.preview.forEach(function (r) {
      var x = document.createElementNS(SVGNS, "rect");
      x.setAttribute("x", r.x); x.setAttribute("y", r.y); x.setAttribute("width", r.w); x.setAttribute("height", r.h);
      x.setAttribute("stroke-width", sw);
      x.setAttribute("class", r.part ? "strike part" : "strike");
      svg.appendChild(x);
    });
    var box = el("div", "clothwrap"); box.appendChild(svg);
    return box;
  }

  function drawSequence(out, d, rd, p) {
    out.appendChild(el("h3", "sub", "Colour sequence and block check"));
    var verdict = el("div", "alertbox " + (rd.ready ? "ok" : "bad"));
    verdict.appendChild(el("h3", null, rd.ready ? "Every block in the sequence was last recorded in place and matches the repeat" : "Not ready: see the lines marked below"));
    verdict.appendChild(el("p", null, "Checked against the catalogue and movement log only: that each block is catalogued, its last movement puts it in a place, and its measured size is within your tolerance of " + state.settings.tolerance + " mm. It cannot see a cracked block, worn carving or a screen with a pinhole."));
    var ul = el("ul", "findings");
    rd.findings.forEach(function (f) {
      var li = el("li", f.severity);
      li.appendChild(el("span", "sev", f.severity === "bad" ? "Stop" : f.severity === "warn" ? "Check" : "OK"));
      li.appendChild(document.createTextNode(" Pass " + f.pass + ": " + f.text));
      ul.appendChild(li);
    });
    verdict.appendChild(ul); out.appendChild(verdict);

    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack");
    t.appendChild(el("caption", null, "Strikes per pass for this plan, by colourway"));
    var th = el("thead"), tr = el("tr");
    ["Pass", "Block", "Role"].concat(d.colourways.map(function (c) { return c.name; })).forEach(function (h) { tr.appendChild(el("th", null, h)); });
    th.appendChild(tr); t.appendChild(th); t.appendChild(el("tbody"));
    d.passes.forEach(function (ps, i) {
      row(t, [i + 1, ps.block, ps.role].concat(d.colourways.map(function (c) {
        return c.colours[i] ? c.colours[i] + " · " + p.totalStrikes.toLocaleString("en-IN") : "not printed";
      })));
    });
    wrap.appendChild(t); out.appendChild(wrap);
  }

  /* ---------- production ---------- */
  var correcting = null;

  function fillColourways(fromChange) {
    var sel = byId("r-cw"), was = fromChange ? "" : sel.value; clear(sel);
    sel.appendChild(opt("", "— choose a colourway —"));
    var d = state && state.designs.filter(function (x) { return x.id === byId("r-design").value; })[0];
    if (d) d.colourways.forEach(function (c) { sel.appendChild(opt(c.name, c.name)); });
    sel.value = was;
  }
  // A colourway belongs to its design: changing the design clears it.
  byId("r-design").addEventListener("change", function () { fillColourways(true); });

  function drawRuns() {
    var t = byId("run-table"); clear(t.querySelector("tbody"));
    state.runs.forEach(function (r) {
      var counted = !r.supersededBy && r.cm > 0;
      var noteText = (r.supersedes ? "corrects no. " + r.supersedes + ". " : "") + (r.supersededBy ? "corrected by no. " + r.supersededBy + ". " : "") + (r.note || "");
      var action = r.supersededBy ? el("span", "hint", "replaced") : smallBtn("Correct", function () { startCorrection(r); });
      row(t, [r.seq, r.design, r.colourway, (r.cm / 100).toFixed(2), r.printedOn, noteText, action], counted ? "" : "struck");
    });
    byId("run-empty").hidden = state.runs.length > 0;
  }

  function startCorrection(r) {
    correcting = r.seq;
    byId("r-design").value = r.design; fillColourways(true); byId("r-cw").value = r.colourway;
    byId("r-m").value = (r.cm / 100).toFixed(2); byId("r-date").value = r.printedOn; byId("r-note").value = "";
    byId("r-correcting").textContent = "Correcting entry " + r.seq + " (" + (r.cm / 100).toFixed(2) + " m of " + r.design + " " + r.colourway + "). The new entry replaces it in full; give 0 metres to withdraw it. A reason is required.";
    byId("r-correcting").hidden = false; byId("r-cancel").hidden = false; byId("r-save").textContent = "Save correction";
    byId("run-form").scrollIntoView({ block: "start" });
  }
  function resetRun() {
    correcting = null; byId("run-form").reset(); fillColourways(true);
    byId("r-correcting").hidden = true; byId("r-cancel").hidden = true; byId("r-save").textContent = "Log it";
  }
  byId("r-cancel").addEventListener("click", resetRun);
  byId("run-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { design: byId("r-design").value, colourway: byId("r-cw").value, metres: byId("r-m").value,
      printedOn: byId("r-date").value, note: byId("r-note").value, supersedes: correcting || 0 };
    if (!body.design || !body.colourway) { flash("Choose the design and the colourway.", "bad"); return; }
    api("POST", "api/run", body).then(function () {
      var what = body.supersedes ? "Correction saved." : "Logged " + body.metres + " m of " + body.design + " " + body.colourway + ".";
      resetRun();
      return refresh().then(function () { loadTotals(); flash(what, "ok"); });
    }).catch(fail);
  });

  function loadTotals() {
    var q = [];
    if (byId("t-from").value) q.push("from=" + encodeURIComponent(byId("t-from").value));
    if (byId("t-to").value) q.push("to=" + encodeURIComponent(byId("t-to").value));
    api("GET", "api/totals" + (q.length ? "?" + q.join("&") : "")).then(function (res) {
      var box = byId("totals"); clear(box);
      if (!res.totals.length) { box.appendChild(el("p", "empty", "No metres logged" + (q.length ? " in this date range." : " yet."))); return; }
      var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
      var t = el("table", "breakdown stack");
      var th = el("thead"), tr = el("tr");
      [["Design"], ["Colourway"], ["Entries", "num"], ["Metres", "num"]].forEach(function (h) { tr.appendChild(el("th", h[1], h[0])); });
      th.appendChild(tr); t.appendChild(th); t.appendChild(el("tbody"));
      res.totals.forEach(function (x) { row(t, [x.design, x.colourway, x.entries, x.metres]); });
      row(t, ["All designs", "", "", res.all], "total");
      wrap.appendChild(t); box.appendChild(wrap);
    }).catch(fail);
  }
  byId("t-from").addEventListener("change", loadTotals);
  byId("t-to").addEventListener("change", loadTotals);

  /* ---------- settings ---------- */
  function drawSettings() {
    byId("s-days").value = state.settings.outDays; byId("s-tol").value = state.settings.tolerance;
  }
  byId("settings-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/settings", { outDays: parseInt(byId("s-days").value, 10) || 0, tolerance: byId("s-tol").value }).then(function () {
      return refresh().then(function () { flash("Settings saved.", "ok"); });
    }).catch(fail);
  });

  moveFields();
  refresh().then(function () { if (state) resetDesign(); });
})();
