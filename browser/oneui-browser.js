// oneui-browser.js: the browser half of the oneui change-set bridge.
//
// It applies change sets (protocol 6, binary encoding) to the real DOM, reports DOM events back to the
// Go runtime and answers the layout and focus questions of the Queries interface. The Go package
// recursiveai.org/go/oneui/browser drives it; this file has no other dependency.
//
// A host owns one container element. Node ids come from the producer; id 1 is the container.
// Everything a host learns about a node (its id, its listeners) is kept in tables here, never on the
// element, so a page can run many hosts side by side.
(function (g) {
  'use strict';
  if (g.oneuiBrowser) return;

  const textDecoder = new TextDecoder('utf-8', { fatal: false });
  const MAX_CHANGES = 1000000;

  // Boolean DOM properties SetProperty sets from "true" and "false".
  const BOOLEAN_PROPS = new Set(['checked', 'selected', 'disabled', 'indeterminate', 'hidden', 'readOnly',
    'required', 'multiple', 'open', 'autofocus', 'draggable', 'spellcheck']);

  const KIND = {
    CreateElement: 0, CreateText: 1, Insert: 2, Move: 3, Remove: 4, SetAttribute: 5, RemoveAttribute: 6,
    SetText: 7, AddClass: 8, RemoveClass: 9, SetStyle: 10, RemoveStyle: 11, SetProperty: 12,
    AddListener: 13, RemoveListener: 14, AddStyleSheet: 15, CreateElementNS: 16, Focus: 17,
    ScrollIntoView: 18, ScrollTo: 19, ScrollBy: 20,
    ShowModal: 21, ShowDialog: 22, CloseDialog: 23, ShowPopover: 24, HidePopover: 25, TogglePopover: 26,
    RequestFullscreen: 27, ExitFullscreen: 28,
  };
  // Which fields each kind carries, in wire order: n node, o other, b before, s name, v value.
  const FIELDS = [
    'ns', 'nv', 'nob', 'nob', 'n', 'nsv', 'ns', 'nv', 'ns', 'ns', 'nsv', 'ns', 'nsv', 'ns', 'ns', 'sv', 'nsv', 'n',
    'nosv', 'nosv', 'nosv',
    'n', 'n', 'nv', 'n', 'n', 'nv', 'n', '',
  ];

  // The most touch points, data types and files one event reports.
  const MAX_ITEMS = 64;

  // The version of this script. The Go host refuses an older one.
  const SCRIPT_VERSION = 6;

  const BEHAVIOR = ['auto', 'instant', 'smooth'];

  // Elements focusable by default; tabindex adds the rest.
  const NATIVE = 'a[href],area[href],button,input:not([type=hidden]),select,textarea,summary,[contenteditable=""],[contenteditable="true"]';

  class Reader {
    constructor(bytes, length) { this.b = bytes; this.i = 0; this.n = length; }
    uvarint() {
      let x = 0, mul = 1;
      for (let k = 0; k < 10; k++) {
        if (this.i >= this.n) throw new Error('truncated change set');
        const c = this.b[this.i++];
        x += (c & 0x7f) * mul;
        if (c < 0x80) return x;
        mul *= 128;
      }
      throw new Error('varint overflow');
    }
    byte() {
      if (this.i >= this.n) throw new Error('truncated change set');
      return this.b[this.i++];
    }
    f64() {
      if (this.n - this.i < 8) throw new Error('truncated change set');
      const x = new DataView(this.b.buffer, this.b.byteOffset + this.i, 8).getFloat64(0, true);
      this.i += 8;
      return x;
    }
    str() {
      const len = this.uvarint();
      if (len > this.n - this.i) throw new Error('string runs past the end of the change set');
      const s = len === 0 ? '' : textDecoder.decode(this.b.subarray(this.i, this.i + len));
      this.i += len;
      return s;
    }
  }

  function rootOf(root) {
    // A shadow root takes its style sheets itself; anything else uses the document head.
    const r = root.getRootNode ? root.getRootNode() : null;
    return (typeof ShadowRoot !== 'undefined' && r instanceof ShadowRoot) ? r : null;
  }

  class Host {
    constructor(root, onEvent) {
      this.root = root;
      this.onEvent = onEvent;     // (id, json) => flags: 1 stop propagation, 2 prevent default
      this.nodes = new Map();     // id -> Node
      this.ids = new WeakMap();   // Node -> id
      this.handlers = new Map();  // id -> Map(type -> function)
      this.nodes.set(1, root);
      this.ids.set(root, 1);
      this.doc = root.ownerDocument || document;
      this.shadow = rootOf(root);
      this.focusAfter = 0;
      this.buf = new Uint8Array(4096);
      // The browser submits natively (activation behaviour, implicit submission, validation), so
      // handlers see the real submit event and nothing is submitted twice. Left alone, a form
      // without an action would then navigate to the page's own URL and discard the component, which
      // the reference document never does: so a submit that is not meant for a server is cancelled
      // here, in the capture phase, before any handler (and whatever one does to propagation).
      root.addEventListener('submit', (e) => {
        const f = e.target;
        if (f && f.nodeType === 1 && f.localName === 'form' && !f.hasAttribute('action') &&
            !e.submitter?.hasAttribute('formaction') && (f.getAttribute('method') || '').toLowerCase() !== 'dialog') {
          e.preventDefault();
        }
      }, true);
    }

    // buffer returns a byte array of at least n bytes for Go to fill, reused between calls.
    buffer(n) {
      if (this.buf.length < n) this.buf = new Uint8Array(Math.max(n, this.buf.length * 2));
      return this.buf;
    }

    node(id) {
      const n = this.nodes.get(id);
      if (n === undefined) throw new Error('unknown node ' + id);
      return n;
    }
    element(id) {
      const n = this.node(id);
      if (n.nodeType !== 1) throw new Error('node ' + id + ' is not an element');
      return n;
    }
    bind(id, n) {
      if (this.nodes.has(id)) throw new Error('node ' + id + ' already exists');
      this.nodes.set(id, n);
      this.ids.set(n, id);
    }
    // idOf finds the id of n, or of its nearest ancestor this host knows; 0 when none.
    idOf(n) {
      for (let x = n; x; x = x.parentNode) {
        const id = this.ids.get(x);
        if (id !== undefined) return id;
      }
      return 0;
    }

    // apply applies length bytes of the binary change set in the host's buffer and returns '' or the
    // text of the error that stopped it. Changes before the failing one stay applied.
    apply(length) {
      try {
        this.applyBytes(this.buf, length);
        return '';
      } catch (e) {
        return String(e && e.message ? e.message : e);
      }
    }

    applyBytes(bytes, length) {
      const r = new Reader(bytes, length);
      const version = r.uvarint();
      if (version < 1 || version > 6) throw new Error('unsupported protocol version ' + version);
      r.uvarint(); // sequence
      const count = r.uvarint();
      if (count > MAX_CHANGES) throw new Error('too many changes');
      this.focusAfter = 0;
      this.again = [];
      const scrolls = [];
      for (let k = 0; k < count; k++) {
        if (r.i >= r.n) throw new Error('truncated change set');
        const kind = r.b[r.i++];
        if (kind >= FIELDS.length) throw new Error('unknown change kind ' + kind);
        let node = 0, other = 0, before = 0, name = '', value = '';
        for (const f of FIELDS[kind]) {
          switch (f) {
            case 'n': node = r.uvarint(); break;
            case 'o': other = r.uvarint(); break;
            case 'b': before = r.uvarint(); break;
            case 's': name = r.str(); break;
            case 'v': value = r.str(); break;
          }
        }
        // A dialog's return value is preceded by no marker but followed by one: an empty value is a value too.
        const returns = kind === KIND.CloseDialog && r.byte() === 2;
        // Version 4 ends a SetProperty with the value's type and, for a number, its eight bytes.
        let vkind = 0, vnum = 0;
        if (version >= 4 && kind === KIND.SetProperty) {
          vkind = r.byte();
          if (vkind > 4) throw new Error('unknown value kind ' + vkind);
          if (vkind === 4) vnum = r.f64();
        }
        this.change(kind, node, other, before, name, value, scrolls, vkind, vnum, returns);
      }
      for (const [el, name, v] of this.again) el[name] = v;
      this.again = null;
      if (this.focusAfter) {
        const el = this.nodes.get(this.focusAfter);
        // A node that is gone, or is not a focus target, is skipped: Focus is a request.
        if (el && el.focus) el.focus();
      }
      for (const s of scrolls) s();
    }

    change(kind, node, other, before, name, value, scrolls, vkind, vnum, returns) {
      switch (kind) {
        case KIND.CreateElement:
          this.bind(node, this.doc.createElement(name));
          break;
        case KIND.CreateElementNS:
          this.bind(node, this.doc.createElementNS(value, name));
          break;
        case KIND.CreateText:
          this.bind(node, this.doc.createTextNode(value));
          break;
        case KIND.Insert:
          this.node(node).insertBefore(this.node(other), before ? this.node(before) : null);
          break;
        case KIND.Move: {
          const parent = this.node(node), child = this.node(other), ref = before ? this.node(before) : null;
          // moveBefore keeps focus, scroll positions and running state of the moved subtree; where it is
          // missing or refuses (different parents of different documents), insertBefore is the fallback.
          if (typeof parent.moveBefore === 'function') {
            try { parent.moveBefore(child, ref); break; } catch (e) { /* fall through */ }
          }
          parent.insertBefore(child, ref);
          break;
        }
        case KIND.Remove:
          this.remove(node);
          break;
        case KIND.SetAttribute:
          this.element(node).setAttribute(name, value);
          break;
        case KIND.RemoveAttribute:
          this.element(node).removeAttribute(name);
          break;
        case KIND.SetText: {
          const t = this.node(node);
          if (t.nodeType !== 3) throw new Error('node ' + node + ' is not a text node');
          t.data = value;
          break;
        }
        case KIND.AddClass:
          this.element(node).classList.add(name);
          break;
        case KIND.RemoveClass:
          this.element(node).classList.remove(name);
          break;
        case KIND.SetStyle: {
          const el = this.element(node);
          const m = /^(.*?)\s*!important\s*$/.exec(value);
          if (m) el.style.setProperty(name, m[1], 'important'); else el.style.setProperty(name, value);
          break;
        }
        case KIND.RemoveStyle:
          this.element(node).style.removeProperty(name);
          break;
        case KIND.SetProperty: {
          const el = this.element(node);
          // A typed value (protocol 4) is set as the type it names; an untyped one by the name.
          let v;
          switch (vkind) {
            case 1: v = null; break;
            case 2: v = value; break;
            case 3: v = value === 'true'; break;
            case 4: v = vnum; break;
            default: v = BOOLEAN_PROPS.has(name) ? value === 'true' : value;
          }
          el[name] = v;
          // A control sanitises a value against the state it has when the property is set: a select
          // with no options yet, a range with no min and max yet. The set may finish that state
          // later, so the request is checked again once every change has been applied.
          if (el[name] !== v && !(v !== v && el[name] !== el[name])) this.again.push([el, name, v]);
          break;
        }
        case KIND.AddListener:
          this.addListener(node, name);
          break;
        case KIND.RemoveListener:
          this.removeListener(node, name);
          break;
        case KIND.AddStyleSheet:
          this.addSheet(name, value);
          break;
        case KIND.Focus:
          this.node(node); // must exist
          this.focusAfter = node;
          break;
        case KIND.ScrollIntoView: {
          const el = this.element(node);
          const opts = { block: name || 'nearest', inline: value || 'nearest', behavior: BEHAVIOR[other] || 'auto' };
          scrolls.push(() => el.scrollIntoView(opts));
          break;
        }
        case KIND.ScrollTo:
        case KIND.ScrollBy: {
          const el = this.element(node);
          const by = kind === KIND.ScrollBy;
          const opts = { behavior: BEHAVIOR[other] || 'auto' };
          if (by) { opts.left = name === '' ? 0 : Number(name); opts.top = value === '' ? 0 : Number(value); }
          else { if (name !== '') opts.left = Number(name); if (value !== '') opts.top = Number(value); }
          scrolls.push(() => (by ? el.scrollBy(opts) : el.scrollTo(opts)));
          break;
        }
        case KIND.ShowModal:
          this.element(node).showModal();
          break;
        case KIND.ShowDialog:
          this.element(node).show();
          break;
        case KIND.CloseDialog:
          if (returns) this.element(node).close(value); else this.element(node).close();
          break;
        case KIND.ShowPopover:
          this.element(node).showPopover();
          break;
        case KIND.HidePopover:
          this.element(node).hidePopover();
          break;
        case KIND.TogglePopover:
          if (value === '') this.element(node).togglePopover(); else this.element(node).togglePopover(value === 'true');
          break;
        case KIND.RequestFullscreen:
          this.fullscreen(this.element(node));
          break;
        case KIND.ExitFullscreen:
          // Rejects when nothing is fullscreen, which is not an error here.
          if (this.doc.exitFullscreen) Promise.resolve(this.doc.exitFullscreen()).catch(() => {});
          break;
        default:
          throw new Error('unknown change kind ' + kind);
      }
    }

    remove(id) {
      if (id === 1) throw new Error('the container cannot be removed');
      const n = this.node(id);
      if (n.parentNode) n.parentNode.removeChild(n);
      // The subtree is gone for good: forget every node in it and its listeners.
      const stack = [n];
      while (stack.length) {
        const x = stack.pop();
        const xid = this.ids.get(x);
        if (xid !== undefined) {
          this.nodes.delete(xid);
          this.ids.delete(x);
          this.handlers.delete(xid);
        }
        for (let c = x.firstChild; c; c = c.nextSibling) stack.push(c);
      }
    }

    // target resolves a listener's id: a node, or one of the two ids of protocol 5 that stand for
    // the page's window and document.
    target(id) {
      if (id === 0xFFFFFFFF) return this.doc.defaultView;
      if (id === 0xFFFFFFFE) return this.doc;
      return this.node(id);
    }

    addListener(id, type) {
      const el = this.target(id);
      let byType = this.handlers.get(id);
      if (!byType) this.handlers.set(id, byType = new Map());
      if (byType.has(type)) return;
      const h = (e) => this.deliver(id, type, e);
      byType.set(type, h);
      el.addEventListener(type, h);
    }

    removeListener(id, type) {
      const byType = this.handlers.get(id);
      const h = byType && byType.get(type);
      if (!h) return;
      this.target(id).removeEventListener(type, h);
      byType.delete(type);
    }

    deliver(id, type, e) {
      const t = e.target;
      const p = { type, id, target: this.idOf(t), related: e.relatedTarget ? this.idOf(e.relatedTarget) : 0 };
      if ('clientX' in e) {
        p.x = e.clientX; p.y = e.clientY;
        p.px = e.pageX; p.py = e.pageY; p.ox = e.offsetX; p.oy = e.offsetY; p.sx = e.screenX; p.sy = e.screenY;
      }
      if (typeof e.detail === 'number') p.detail = e.detail;
      if ('button' in e) { p.button = e.button; p.buttons = e.buttons; }
      if ('pointerType' in e) {
        p.pointerId = e.pointerId; p.pointerType = e.pointerType; p.primary = e.isPrimary;
        p.width = e.width; p.height = e.height; p.pressure = e.pressure; p.tangential = e.tangentialPressure;
        p.tiltX = e.tiltX; p.tiltY = e.tiltY; p.twist = e.twist; p.altitude = e.altitudeAngle; p.azimuth = e.azimuthAngle;
      }
      if ('deltaX' in e) { p.dx = e.deltaX; p.dy = e.deltaY; p.dz = e.deltaZ; p.deltaMode = e.deltaMode; }
      if ('key' in e) { p.key = e.key; p.code = e.code; p.repeat = !!e.repeat; p.location = e.location; }
      if (e.isComposing) p.composing = true;
      if (typeof e.inputType === 'string') p.inputType = e.inputType;
      if (typeof e.data === 'string') p.data = e.data;
      p.mods = (e.shiftKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.altKey ? 4 : 0) | (e.metaKey ? 8 : 0);
      if (type === 'resize' && id === 0xFFFFFFFF) { p.iw = this.doc.defaultView.innerWidth; p.ih = this.doc.defaultView.innerHeight; }
      if (type === 'visibilitychange') p.hidden = !!this.doc.hidden;
      if (type === 'input' || type === 'change') {
        if (t && 'value' in t) p.value = String(t.value);
        if (t && 'checked' in t) p.checked = !!t.checked;
      }
      if (e.changedTouches) {
        const list = (touches) => Array.from(touches).slice(0, MAX_ITEMS).map((x) => [x.identifier, this.idOf(x.target),
          x.clientX, x.clientY, x.pageX, x.pageY, x.screenX, x.screenY, x.radiusX, x.radiusY, x.rotationAngle, x.force]);
        p.touches = list(e.touches); p.targetTouches = list(e.targetTouches); p.changedTouches = list(e.changedTouches);
      }
      // The data itself is read by the host through eventData and eventFiles, while the event is current.
      const dt = e.dataTransfer || e.clipboardData || null;
      if (dt) {
        p.transfer = { types: Array.from(dt.types).slice(0, MAX_ITEMS), allowed: dt.effectAllowed, effect: dt.dropEffect };
      }
      const outer = this.current;
      this.current = dt;
      let flags = 0;
      try {
        flags = this.onEvent(id, JSON.stringify(p)) | 0;
      } finally {
        this.current = outer;
      }
      if (flags & 1) e.stopPropagation();
      if (flags & 2) e.preventDefault();
    }

    // ---- the data of the current drag, clipboard or input event ---------------------------------

    eventData(type) { return this.current ? this.current.getData(type) : ''; }
    eventFiles() { return this.current && this.current.files ? Array.from(this.current.files).slice(0, MAX_ITEMS) : []; }
    setEventData(type, value) { if (this.current) this.current.setData(type, value); }
    clearEventData(type) { if (this.current) this.current.clearData(type); }
    setEffects(allowed, effect) {
      if (!this.current) return;
      if (allowed !== '') this.current.effectAllowed = allowed;
      if (effect !== '') this.current.dropEffect = effect;
    }

    // ---- fullscreen, dialogs and media ------------------------------------------------------------

    fullscreen(el) {
      // A refusal raises fullscreenerror at the element; the promise says the same again.
      if (el.requestFullscreen) Promise.resolve(el.requestFullscreen()).catch(() => {});
    }

    has(id) { return this.nodes.has(id); }

    // state returns [connected, isDialog, dialogOpen, modal, popover, popoverOpen, returnValue, fullscreen] or null.
    state(id) {
      const n = this.nodes.get(id);
      if (!n || n.nodeType !== 1) return null;
      const is = (s) => { try { return n.matches(s); } catch (e) { return false; } };
      const dialog = n.localName === 'dialog' && n.namespaceURI === 'http://www.w3.org/1999/xhtml';
      const scope = this.shadow || this.doc;
      return [n.isConnected, dialog, dialog && n.open, dialog && is(':modal'), typeof n.popover === 'string' ? n.popover : '',
        is(':popover-open'), dialog ? n.returnValue : '', scope.fullscreenElement === n];
    }

    media(id) {
      const n = this.nodes.get(id);
      return n && (n.localName === 'video' || n.localName === 'audio') ? n : null;
    }

    // mediaState returns the element's state as JSON, or '' for a node that is no media element.
    mediaState(id) {
      const n = this.media(id);
      if (!n) return '';
      const ranges = (r) => {
        const out = [];
        for (let i = 0; r && i < r.length && i < MAX_ITEMS; i++) out.push([r.start(i), r.end(i)]);
        return out;
      };
      return JSON.stringify({
        time: n.currentTime, duration: n.duration, volume: n.volume, rate: n.playbackRate, defaultRate: n.defaultPlaybackRate,
        paused: n.paused, ended: n.ended, muted: n.muted, loop: n.loop, pitch: n.preservesPitch !== false,
        pip: this.doc.pictureInPictureElement === n || (this.shadow && this.shadow.pictureInPictureElement === n) || false,
        noPip: !!n.disablePictureInPicture, fullscreen: (this.shadow || this.doc).fullscreenElement === n,
        network: n.networkState, error: n.error ? n.error.code : 0, src: n.currentSrc, buffered: ranges(n.buffered), seekable: ranges(n.seekable), played: ranges(n.played),
      });
    }

    // control carries out one media command and reports whether it was taken. A refused play, for
    // instance by the autoplay policy, shows in the element's events.
    control(id, op, v) {
      const n = this.media(id);
      if (!n) return false;
      const quiet = (p) => { if (p && p.catch) p.catch(() => {}); };
      const set = (name, x) => { try { n[name] = x; return true; } catch (e) { return false; } };
      switch (op) {
        case 0: quiet(n.play()); return true;
        case 1: n.pause(); return true;
        case 2: n.load(); return true;
        case 3: return set('currentTime', v);
        case 4: if (n.fastSeek) { n.fastSeek(v); return true; } return set('currentTime', v);
        case 5: return set('volume', v);
        case 6: return set('muted', v !== 0);
        case 7: return set('playbackRate', v);
        case 8: return set('defaultPlaybackRate', v);
        case 9: return set('preservesPitch', v !== 0);
        case 10: return set('loop', v !== 0);
        case 11: return set('disablePictureInPicture', v !== 0);
        case 12: this.fullscreen(n); return true;
        case 13: if (this.doc.exitFullscreen) quiet(this.doc.exitFullscreen()); return true;
        case 14:
          if (!this.doc.pictureInPictureEnabled || !n.requestPictureInPicture || n.disablePictureInPicture) return false;
          quiet(n.requestPictureInPicture()); return true;
        case 15:
          if (!this.doc.exitPictureInPicture || (this.shadow || this.doc).pictureInPictureElement !== n) return false;
          quiet(this.doc.exitPictureInPicture()); return true;
        default: return false;
      }
    }

    canPlayType(id, type) {
      const n = this.media(id);
      return n ? n.canPlayType(type) : '';
    }

    // element returns the element of id, or null.
    elementOrNull(id) {
      const n = this.nodes.get(id);
      return n && n.nodeType === 1 ? n : null;
    }

    addSheet(key, css) {
      const scope = this.shadow || this.doc.head;
      for (const s of scope.querySelectorAll('style[data-oui-sheet]')) {
        if (s.getAttribute('data-oui-sheet') === key) return;
      }
      const style = this.doc.createElement('style');
      style.setAttribute('data-oui-sheet', key);
      style.textContent = css;
      scope.appendChild(style);
    }

    // ---- queries -------------------------------------------------------------------------------

    // rect returns [x, y, width, height] or null for a node with no box.
    rect(id) {
      const n = this.nodes.get(id);
      if (!n || n.nodeType !== 1 || !n.isConnected || n.getClientRects().length === 0) return null;
      const r = n.getBoundingClientRect();
      return [r.x, r.y, r.width, r.height];
    }

    // metrics returns [scrollLeft, scrollTop, scrollWidth, scrollHeight, clientWidth, clientHeight] or null.
    metrics(id) {
      const n = this.nodes.get(id);
      if (!n || n.nodeType !== 1 || !n.isConnected) return null;
      return [n.scrollLeft, n.scrollTop, n.scrollWidth, n.scrollHeight, n.clientWidth, n.clientHeight];
    }

    viewport() { return [this.doc.defaultView.innerWidth, this.doc.defaultView.innerHeight]; }

    // focusable reports whether n is a focusable area (HTML, "focusable area"): an interactive element
    // that is not disabled or inert, or any element whose tabindex parses as an integer, and that is
    // displayed. A link with no href is not focusable by itself, whatever tabIndex reports.
    focusable(n) {
      if (!n || n.nodeType !== 1) return false;
      const ti = n.getAttribute('tabindex');
      const byTabindex = ti !== null && /^[ \t\n\f\r]*[+-]?[0-9]/.test(ti);
      if (!(n.matches(NATIVE) || byTabindex) || n.matches(':disabled') || n.closest('[inert]')) return false;
      return n.getClientRects().length > 0;
    }

    // tabbable lists the ids Tab reaches inside root, in sequential focus order (HTML, "sequential
    // focus navigation": positive tabindex ascending, then tree order; negative is skipped).
    tabbable(id) {
      const top = this.nodes.get(id);
      if (!top || top.nodeType !== 1) return [];
      const all = [];
      const visit = (el) => { all.push(el); for (const c of el.children) visit(c); };
      visit(top);
      const out = [];
      all.forEach((el, order) => {
        const ti = el.tabIndex;
        if (!(ti >= 0) || el === this.root || !this.focusable(el)) return;
        if (el.matches('input[type=radio]') && !el.checked && el.name) {
          const group = this.doc.querySelectorAll('input[type=radio]');
          for (const g of group) if (g.name === el.name && g.form === el.form && g.checked) return;
        }
        out.push({ el, ti, order });
      });
      out.sort((a, b) => {
        const pa = a.ti > 0 ? a.ti : Infinity, pb = b.ti > 0 ? b.ti : Infinity;
        return pa !== pb ? pa - pb : a.order - b.order;
      });
      return out.map((x) => this.ids.get(x.el)).filter((x) => x !== undefined);
    }

    active() {
      const scope = this.shadow || this.doc;
      const a = scope.activeElement;
      if (!a) return 0;
      const id = this.ids.get(a);
      return id === undefined || a === this.root || a === this.doc.body ? 0 : id;
    }

    contains(a, n) {
      const x = this.nodes.get(a), y = this.nodes.get(n);
      return !!(x && y && x.contains(y));
    }

    inert(id) {
      let n = this.nodes.get(id);
      if (n && n.nodeType !== 1) n = n.parentElement;
      return !!(n && n.closest('[inert]'));
    }

    // dispose removes every listener the host added; the DOM itself stays.
    dispose() {
      for (const [id, byType] of this.handlers) {
        const el = id >= 0xFFFFFFFE ? this.target(id) : this.nodes.get(id);
        if (el) for (const [type, h] of byType) el.removeEventListener(type, h);
      }
      this.handlers.clear();
      this.onEvent = () => 0;
    }
  }

  // defineElement registers a custom element whose instances call mount(el) when connected and
  // unmount(handle) when disconnected. attrs lists the observed attributes; attribute(handle, name, value)
  // reports their changes. It returns '' or the error text.
  function defineElement(tag, shadow, attrs, mount, unmount, attribute) {
    try {
      class OneUIElement extends HTMLElement {
        static get observedAttributes() { return attrs; }
        connectedCallback() {
          if (this._oui !== undefined) return;
          const root = shadow ? (this.shadowRoot || this.attachShadow({ mode: 'open' })) : this;
          this._oui = mount(this, root);
        }
        disconnectedCallback() {
          if (this._oui === undefined) return;
          unmount(this._oui);
          this._oui = undefined;
          (shadow ? this.shadowRoot : this).replaceChildren();
        }
        attributeChangedCallback(name, _old, value) {
          if (this._oui !== undefined) attribute(this._oui, name, value === null ? '' : value);
        }
      }
      customElements.define(tag, OneUIElement);
      return '';
    } catch (e) {
      return String(e && e.message ? e.message : e);
    }
  }

  g.oneuiBrowser = { Host, defineElement, version: SCRIPT_VERSION };
})(globalThis);
