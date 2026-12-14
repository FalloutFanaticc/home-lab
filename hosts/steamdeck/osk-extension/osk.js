// Touch on-screen keyboard for the kiosk. No credentials, no network,
// no native messages: it inserts text into the focused control using
// native editing commands and synthetic key events in the page context.
(() => {
  if (window.__homelabOSK) return;
  window.__homelabOSK = true;

  const LETTERS = [
    ['q','w','e','r','t','y','u','i','o','p'],
    ['a','s','d','f','g','h','j','k','l'],
    ['Shift','z','x','c','v','b','n','m','Backspace'],
    ['Num','Tab','Space','Enter','Hide'],
  ];
  const NUMBERS = [
    ['1','2','3','4','5','6','7','8','9','0'],
    ['-','=', '(', ')', '[', ']', '{', '}', '/'],
    ['Sym', ':', ';', '"', "'", ',', '.', '?', 'Backspace'],
    ['Num','Tab','Space','Enter','Hide'],
  ];
  const SYMBOLS = [
    ['!','@','#','$','%','^','&','*','(',')'],
    ['_','+','\\','|','~','<','>','`','€'],
    ['Sym', ':', ';', '"', "'", ',', '.', '?', 'Backspace'],
    ['Num','Tab','Space','Enter','Hide'],
  ];

  let layout = LETTERS;
  let shift = false;
  let panel, toggle;

  function editable() {
    const el = document.activeElement;
    return el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable);
  }

  function setNativeValue(el, value) {
    const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, value);
    el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: value.slice(-1) }));
  }

  function insertChar(ch) {
    const el = document.activeElement;
    if (!editable()) return;
    if (el.isContentEditable) {
      document.execCommand('insertText', false, ch);
      return;
    }
    const start = el.selectionStart ?? el.value.length;
    const end = el.selectionEnd ?? start;
    const next = el.value.slice(0, start) + ch + el.value.slice(end);
    setNativeValue(el, next);
    el.setSelectionRange(start + ch.length, start + ch.length);
  }

  function backspace() {
    const el = document.activeElement;
    if (!editable() || el.isContentEditable) {
      if (editable()) document.execCommand('delete', false);
      return;
    }
    const start = el.selectionStart ?? el.value.length;
    const end = el.selectionEnd ?? start;
    if (start === end && start > 0) {
      const next = el.value.slice(0, start - 1) + el.value.slice(end);
      setNativeValue(el, next);
      el.setSelectionRange(start - 1, start - 1);
    } else {
      const next = el.value.slice(0, start) + el.value.slice(end);
      setNativeValue(el, next);
      el.setSelectionRange(start, start);
    }
  }

  function keyEvent(key, code, keyCode) {
    const el = document.activeElement || document.body;
    for (const type of ['keydown', 'keyup']) {
      el.dispatchEvent(new KeyboardEvent(type, { key, code, keyCode, which: keyCode, bubbles: true, cancelable: true }));
    }
  }

  function press(label) {
    switch (label) {
      case 'Backspace': backspace(); return;
      case 'Enter': {
        const el = document.activeElement;
        keyEvent('Enter', 'Enter', 13);
        if (el && el.form) el.form.requestSubmit ? el.form.requestSubmit() : el.form.submit();
        return;
      }
      case 'Tab': {
        const els = Array.from(document.querySelectorAll('input,textarea,select,button,[tabindex]'));
        const i = els.indexOf(document.activeElement);
        (els[i + 1] || els[0])?.focus();
        return;
      }
      case 'Shift': shift = !shift; render(); return;
      case 'Num': layout = layout === NUMBERS ? LETTERS : NUMBERS; render(); return;
      case 'Sym': layout = layout === SYMBOLS ? LETTERS : SYMBOLS; render(); return;
      case 'Space': insertChar(' '); return;
      case 'Hide': hide(); return;
      default: {
        let ch = label;
        if (shift && /^[a-z]$/.test(ch)) ch = ch.toUpperCase();
        insertChar(ch);
        if (shift && layout === LETTERS) { shift = false; render(); }
      }
    }
  }

  function render() {
    panel.innerHTML = '';
    for (const row of layout) {
      const r = document.createElement('div');
      r.className = 'osk-row';
      for (const label of row) {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = 'osk-key' + (label.length > 1 ? ' osk-wide' : '');
        b.textContent = label === 'Shift' && shift ? 'SHIFT✓' : label;
        b.addEventListener('mousedown', e => e.preventDefault());
        b.addEventListener('click', e => { e.preventDefault(); press(label); });
        r.appendChild(b);
      }
      panel.appendChild(r);
    }
  }

  function show() { if (panel) panel.style.display = 'block'; }
  function hide() { if (panel) panel.style.display = 'none'; }

  function build() {
    toggle = document.createElement('button');
    toggle.type = 'button';
    toggle.className = 'osk-toggle';
    toggle.textContent = '⌨';
    toggle.title = 'On-screen keyboard (Ctrl+Shift+K)';
    toggle.addEventListener('mousedown', e => e.preventDefault());
    toggle.addEventListener('click', e => {
      e.preventDefault();
      panel.style.display === 'block' ? hide() : show();
    });
    panel = document.createElement('div');
    panel.className = 'osk-panel';
    panel.style.display = 'none';
    document.body.appendChild(toggle);
    document.body.appendChild(panel);
    render();
    document.addEventListener('focusin', e => {
      if (editable() && panel.style.display !== 'block') show();
    });
    document.addEventListener('keydown', e => {
      if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        panel.style.display === 'block' ? hide() : show();
      }
      if (e.key === 'Escape') hide();
    });
  }

  if (document.body) build();
  else document.addEventListener('DOMContentLoaded', build);
})();
