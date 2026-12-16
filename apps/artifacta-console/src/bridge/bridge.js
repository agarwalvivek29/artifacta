/*
 * Artifact frame bridge (ADR-0015). Injected at the end of every HTML artifact
 * rendered in the sandboxed, null-origin viewer frame. Plain ES5-ish script, no
 * dependencies, never bundled with the console (ADR-0030 decision 7).
 *
 * It reports text selections and highlight clicks to the parent over
 * postMessage, paints comment highlights with the CSS Custom Highlight API (no
 * DOM mutation of the artifact), and contains relative navigation so the
 * artifact can never load the viewer inside itself. The parent treats every
 * message as untrusted display metadata.
 */
(function () {
  function post(type, p) {
    try {
      parent.postMessage(
        Object.assign({ source: "artifacta", type: type }, p || {}),
        "*",
      );
    } catch (e) {}
  }
  var st = document.createElement("style");
  st.textContent =
    "::highlight(hn-anchor){background-color:rgba(217,119,62,.24);}" +
    "::highlight(hn-anchor-resolved){background-color:rgba(140,130,120,.18);}" +
    "::highlight(hn-focus){background-color:rgba(217,119,62,.5);}";
  (document.head || document.documentElement).appendChild(st);

  function offsetOf(node, off) {
    var r = document.createRange();
    r.selectNodeContents(document.body);
    try {
      r.setEnd(node, off);
    } catch (e) {
      return 0;
    }
    return r.toString().length;
  }
  function rangeFromOffsets(s, e) {
    var w = document.createTreeWalker(
        document.body,
        NodeFilter.SHOW_TEXT,
        null,
      ),
      pos = 0,
      r = document.createRange(),
      ss = false,
      se = false,
      n;
    while ((n = w.nextNode())) {
      var len = n.nodeValue.length;
      if (!ss && s <= pos + len) {
        r.setStart(n, s - pos);
        ss = true;
      }
      if (!se && e <= pos + len) {
        r.setEnd(n, e - pos);
        se = true;
        break;
      }
      pos += len;
    }
    return ss && se ? r : null;
  }
  function locate(a) {
    var r = rangeFromOffsets(a.start, a.end);
    if (r && r.toString() === a.quote) return r;
    var full = document.body.textContent,
      idx = -1;
    if (a.prefix || a.suffix) {
      var p = full.indexOf(a.prefix + a.quote + a.suffix);
      if (p >= 0) idx = p + a.prefix.length;
    }
    if (idx < 0) idx = full.indexOf(a.quote);
    if (idx < 0) return null;
    return rangeFromOffsets(idx, idx + a.quote.length);
  }
  var ranges = [];
  var lastAnchors = [];
  var activeId = null;
  var HL = window.CSS && CSS.highlights && window.Highlight;
  function paint(anchors) {
    lastAnchors = anchors;
    ranges = [];
    var base = HL ? new Highlight() : null,
      res = HL ? new Highlight() : null;
    for (var i = 0; i < anchors.length; i++) {
      var a = anchors[i];
      var r = locate(a);
      if (!r) continue;
      ranges.push({ id: a.id, range: r });
      if (HL) (a.resolved ? res : base).add(r);
    }
    if (HL) {
      CSS.highlights.set("hn-anchor", base);
      CSS.highlights.set("hn-anchor-resolved", res);
    }
    paintActive();
    queueLayout();
  }
  function paintActive() {
    if (!HL) return;
    CSS.highlights.delete("hn-focus");
    for (var i = 0; i < ranges.length; i++) {
      if (ranges[i].id === activeId) {
        var f = new Highlight();
        f.add(ranges[i].range);
        CSS.highlights.set("hn-focus", f);
        return;
      }
    }
  }
  // Margin comments: report where each painted anchor sits in the frame's
  // viewport, once per animation frame, so the parent can place its cards
  // beside the text (Notion model, plan "Comments live beside what they are about").
  var layoutQueued = false;
  function sendLayout() {
    layoutQueued = false;
    var items = [];
    for (var i = 0; i < ranges.length && items.length < 500; i++) {
      var rc = ranges[i].range.getBoundingClientRect();
      if (!rc.width && !rc.height) continue;
      items.push({ id: ranges[i].id, top: rc.top, bottom: rc.bottom });
    }
    post("hn-layout", { items: items, vh: window.innerHeight });
  }
  function queueLayout() {
    if (layoutQueued) return;
    layoutQueued = true;
    (window.requestAnimationFrame || setTimeout)(sendLayout);
  }
  window.addEventListener(
    "scroll",
    function () {
      queueLayout();
      clearHover();
    },
    true,
  );
  window.addEventListener("resize", queueLayout);
  // Script-rendered artifacts (React, Mermaid) fill in after load: re-locate
  // anchors that were not found yet when the page grows or reflows.
  var reflowT;
  if (window.ResizeObserver) {
    new ResizeObserver(function () {
      queueLayout();
      if (ranges.length < lastAnchors.length) {
        clearTimeout(reflowT);
        reflowT = setTimeout(function () {
          paint(lastAnchors);
        }, 300);
      }
    }).observe(document.documentElement);
  }
  // Gutter comments: tell the parent which block the pointer is over, so it can
  // show a comment button beside it.
  var BLOCK =
    "p,li,h1,h2,h3,h4,h5,h6,blockquote,pre,td,th,figcaption,dt,dd,summary";
  var hovered = null;
  function clearHover() {
    if (!hovered) return;
    hovered = null;
    post("hn-hover-cleared");
  }
  document.addEventListener("mouseover", function (e) {
    var b = e.target && e.target.closest ? e.target.closest(BLOCK) : null;
    if (b === hovered) return;
    if (!b || !(b.textContent || "").trim()) {
      clearHover();
      return;
    }
    hovered = b;
    var rc = b.getBoundingClientRect();
    post("hn-hover", { top: rc.top, bottom: rc.bottom, left: rc.left });
  });
  function caretAt(x, y) {
    if (document.caretRangeFromPoint) return document.caretRangeFromPoint(x, y);
    if (document.caretPositionFromPoint) {
      var p = document.caretPositionFromPoint(x, y);
      if (!p) return null;
      var r = document.createRange();
      r.setStart(p.offsetNode, p.offset);
      return r;
    }
    return null;
  }
  function report() {
    var sel = document.getSelection();
    if (!sel || sel.isCollapsed || !sel.rangeCount) {
      post("hn-selection-cleared");
      return;
    }
    var range = sel.getRangeAt(0),
      quote = sel.toString();
    if (!quote.trim()) {
      post("hn-selection-cleared");
      return;
    }
    sendRange(range, quote, false);
  }
  function sendRange(range, quote, block) {
    var start = offsetOf(range.startContainer, range.startOffset),
      end = start + quote.length,
      full = document.body.textContent;
    var rc = range.getBoundingClientRect();
    post("hn-selection", {
      block: block,
      quote: quote,
      prefix: full.slice(Math.max(0, start - 32), start),
      suffix: full.slice(end, end + 32),
      start: start,
      end: end,
      rect: {
        left: rc.left,
        top: rc.top,
        right: rc.right,
        bottom: rc.bottom,
        width: rc.width,
        height: rc.height,
      },
    });
  }
  document.addEventListener("mouseup", function () {
    setTimeout(report, 10);
  });
  var t;
  document.addEventListener("selectionchange", function () {
    clearTimeout(t);
    t = setTimeout(report, 250);
  });
  document.addEventListener("click", function (e) {
    var cr = caretAt(e.clientX, e.clientY);
    if (!cr) return;
    for (var i = 0; i < ranges.length; i++) {
      try {
        if (ranges[i].range.isPointInRange(cr.startContainer, cr.startOffset)) {
          post("hn-focus", { id: ranges[i].id });
          return;
        }
      } catch (err) {}
    }
  });
  // Contain the frame: a srcdoc document inherits the shell's base URL, so any
  // RELATIVE navigation would load the viewer inside itself. "#id" scrolls in
  // place, other relative links/forms are swallowed, absolute web links open a
  // new tab with noopener,noreferrer (ADR-0027).
  var isRel = function (v) {
    if (v == null || v === "") return true;
    return (
      v.charAt(0) !== "#" &&
      v.slice(0, 2) !== "//" &&
      !/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(v)
    );
  };
  var webAbs = function (v) {
    if (!v) return false;
    var s = v.toLowerCase();
    return (
      s.indexOf("//") === 0 ||
      s.indexOf("http://") === 0 ||
      s.indexOf("https://") === 0
    );
  };
  document.addEventListener(
    "click",
    function (e) {
      var a = e.target && e.target.closest ? e.target.closest("a[href]") : null;
      if (!a) return;
      var h = a.getAttribute("href");
      if (h && h.charAt(0) === "#") {
        e.preventDefault();
        var id = h.slice(1);
        if (!id) {
          window.scrollTo(0, 0);
          return;
        }
        try {
          location.hash = id;
        } catch (_) {
          var tg = document.getElementById(id);
          if (tg) tg.scrollIntoView();
        }
        return;
      }
      if (isRel(h)) {
        e.preventDefault();
        return;
      }
      if (webAbs(h)) {
        e.preventDefault();
        try {
          window.open(h, "_blank", "noopener,noreferrer");
        } catch (_) {}
      }
    },
    true,
  );
  document.addEventListener(
    "submit",
    function (e) {
      var f = e.target;
      if (!f || f.tagName !== "FORM") return;
      if (isRel(f.getAttribute("action"))) e.preventDefault();
    },
    true,
  );
  window.addEventListener("message", function (e) {
    var d = e.data;
    if (!d || d.source !== "artifacta") return;
    if (d.type === "hn-anchors") {
      paint(d.anchors || []);
    } else if (d.type === "hn-active") {
      activeId = d.id == null ? null : d.id;
      paintActive();
    } else if (d.type === "hn-draft") {
      // Mark the text a comment being written will point at.
      var dr =
        d.anchor && typeof d.anchor.quote === "string"
          ? locate(d.anchor)
          : null;
      if (dr && HL) {
        var dh = new Highlight();
        dh.add(dr);
        CSS.highlights.set("hn-focus", dh);
      } else paintActive();
    } else if (d.type === "hn-pick-block") {
      // Comment on the hovered block: its text becomes the quote anchor.
      if (!hovered) return;
      var br = document.createRange();
      br.selectNodeContents(hovered);
      var text = br.toString();
      var lead = text.length - text.replace(/^\s+/, "").length;
      var q = text.slice(lead).replace(/\s+$/, "").slice(0, 2000);
      if (!q) return;
      var s0 = offsetOf(br.startContainer, br.startOffset) + lead;
      var qr = rangeFromOffsets(s0, s0 + q.length) || br;
      sendRange(qr, q, true);
    } else if (d.type === "hn-scroll") {
      var m = null;
      for (var i = 0; i < ranges.length; i++) {
        if (ranges[i].id === d.id) {
          m = ranges[i];
          break;
        }
      }
      if (m) {
        var rr = m.range.getBoundingClientRect();
        window.scrollTo({
          top: window.scrollY + rr.top - 90,
          behavior: "smooth",
        });
        if (HL) {
          var f = new Highlight();
          f.add(m.range);
          CSS.highlights.set("hn-focus", f);
          setTimeout(paintActive, 1300);
        }
      }
    }
  });
  post("hn-ready");
})();
