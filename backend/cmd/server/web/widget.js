(() => {
  const script = document.currentScript || Array.from(document.scripts).find((el) => el.src.includes('/w/widget.js'));
  const scriptURL = script ? new URL(script.src, location.href) : null;
  const siteToken = (script && script.dataset.siteToken) || (scriptURL && scriptURL.searchParams.get('site_token'));
  if (!siteToken) return;

  const root = document.createElement('div');
  const shadow = root.attachShadow({ mode: 'open' });
  shadow.innerHTML = `
    <style>
      :host { all: initial; }
      [hidden] { display: none !important; }
      .bubble { position: fixed; right: 20px; bottom: 20px; background: #2563eb; color: white; border-radius: 999px; padding: 14px 18px; font: 14px system-ui; cursor: pointer; z-index: 2147483647; }
      .box { position: fixed; right: 20px; bottom: 76px; width: 300px; background: white; border: 1px solid #ddd; border-radius: 12px; box-shadow: 0 8px 30px #0003; padding: 14px; font: 14px system-ui; z-index: 2147483647; }
      .notice { margin-bottom: 8px; padding: 9px 10px; border: 1px solid #dbeafe; border-radius: 8px; background: #eff6ff; color: #475569; font-size: 12px; line-height: 1.5; }
      .msgs { height: 220px; overflow: auto; background: #f8fafc; padding: 4px 8px; }
      .message-row { display: flex; padding: 8px 0; border-bottom: 1px solid #edf1f5; }
      .message-row:last-child { border-bottom: 0; }
      .message-row.visitor { justify-content: flex-end; }
      .message-row.admin { justify-content: flex-start; }
      .message { max-width: 78%; padding: 8px 11px; border-radius: 10px; line-height: 1.45; white-space: pre-wrap; overflow-wrap: anywhere; }
      .message.visitor { background: #dbeafe; color: #1e3a8a; border-bottom-right-radius: 3px; }
      .message.admin { background: #ffffff; color: #334155; border: 1px solid #e5eaf0; border-bottom-left-radius: 3px; }
      .field { display: grid; gap: 4px; margin-top: 8px; }
      .field label { font-size: 12px; color: #475569; }
      .field input, .field textarea { width: 100%; box-sizing: border-box; border: 1px solid #d5dbe5; border-radius: 6px; padding: 7px; font: 14px system-ui; }
      .field textarea { min-height: 52px; resize: vertical; }
      .row { display: flex; gap: 6px; margin-top: 8px; }
      .row textarea { flex: 1; }
      button { background: #2563eb; color: white; border: 0; border-radius: 6px; padding: 8px; }
      button:disabled { opacity: .55; cursor: wait; }
      .error { color: #b42318; font-size: 12px; margin-top: 5px; min-height: 16px; }
      .captcha-modal { position: fixed; inset: 0; z-index: 2147483647; display: grid; place-items: center; padding: 16px; background: #0f172a66; }
      .captcha-dialog { width: min(340px, calc(100vw - 32px)); padding: 16px; background: #fff; border: 1px solid #e2e8f0; border-radius: 14px; box-shadow: 0 18px 50px #0f172a33; font: 14px system-ui; }
      .captcha-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
      .captcha-close { padding: 0; background: transparent; color: #64748b; font-size: 22px; line-height: 1; }
      .captcha-stage { position: relative; width: 300px; max-width: 100%; height: 180px; margin: auto; overflow: hidden; border-radius: 8px; background: #e2e8f0; }
      .captcha-stage img { position: absolute; display: block; user-select: none; }
      .captcha-stage #captchaMaster { inset: 0; width: 100%; height: 100%; }
      .captcha-stage #captchaTile { z-index: 1; pointer-events: none; }
      .captcha-slider { width: 300px; max-width: 100%; height: 42px; margin: 12px auto 8px; padding: 3px; border: 1px solid #d8e0eb; border-radius: 8px; background: #f8fafc; box-sizing: border-box; }
      .captcha-track { position: relative; width: 100%; height: 100%; border-radius: 6px; background: #e8eef6; }
      .captcha-track:after { content: '向右拖动 / Drag right'; position: absolute; inset: 0; display: grid; place-items: center; color: #94a3b8; font-size: 12px; pointer-events: none; }
      .captcha-handle { position: absolute; z-index: 1; top: 0; left: 0; width: 42px; height: 36px; padding: 0; touch-action: none; }
      .captcha-hint { margin: 8px 0; color: #64748b; font-size: 12px; text-align: center; }
      .captcha-refresh { display: block; margin: 0 auto; background: #eef3fa; color: #334155; }
    </style>
    <div class="bubble">在线咨询 · Chat</div>
    <div class="box" hidden>
      <div class="notice">消息留言板 · Message Board<br>留下消息后，客服会在后台查看并回复。<br>Leave a message and support will review it.</div>
      <div class="msgs"></div>
      <div class="field"><label>邮箱（必填） · Email (required)</label><input type="email" placeholder="you@example.com" autocomplete="email" required></div>
      <div class="row"><textarea rows="2" placeholder="请输入消息 · Enter your message"></textarea><button>发送 · Send</button></div>
      <div class="error" aria-live="polite"></div>
    </div>
    <div class="captcha-modal" hidden>
      <div class="captcha-dialog">
        <div class="captcha-head"><strong>安全验证 · Security check</strong><button class="captcha-close" type="button" aria-label="关闭 Close">×</button></div>
        <div class="captcha-stage"><img id="captchaMaster" alt="验证码背景 Captcha background"><img id="captchaTile" alt="验证码拼图 Captcha piece"></div>
        <div class="captcha-slider"><div class="captcha-track"><button class="captcha-handle" type="button" aria-label="拖动滑块 Drag slider">↔</button></div></div>
        <div class="captcha-hint">拖动滑块完成验证 · Drag the slider to verify</div>
        <button class="captcha-refresh" type="button">换一张 · Refresh</button>
      </div>
    </div>
  `;
  document.body.appendChild(root);
  const initialCaptchaModal = root.shadowRoot.querySelector('.captcha-modal');
  initialCaptchaModal.hidden = true;
  initialCaptchaModal.style.display = 'none';

  const bubble = shadow.querySelector('.bubble');
  const box = shadow.querySelector('.box');
  const messages = shadow.querySelector('.msgs');
  const emailInput = shadow.querySelector('input');
  const textarea = shadow.querySelector('textarea');
  const sendButton = shadow.querySelector('.row button');
  const error = shadow.querySelector('.error');
  const captchaModal = shadow.querySelector('.captcha-modal');
  const captchaStage = shadow.querySelector('.captcha-stage');
  const captchaMaster = shadow.querySelector('#captchaMaster');
  const captchaTile = shadow.querySelector('#captchaTile');
  const captchaTrack = shadow.querySelector('.captcha-track');
  const captchaHandle = shadow.querySelector('.captcha-handle');
  let visitorToken = localStorage.getItem('chatlet:' + siteToken) || '';
  let afterID = 0;
  let captchaData = null;
  let captchaX = 0;
  let captchaY = 0;
  let captchaVerified = false;
  let pendingSend = false;
  emailInput.value = localStorage.getItem('chatlet-email:' + siteToken) || '';
  const base = new URL(script.src).origin;

  function validEmail(value) { return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value) && value.length <= 320; }
  function appendMessage(message) {
    const row = document.createElement('div');
    row.className = 'message-row ' + (message.sender_type === 'admin' ? 'admin' : 'visitor');
    const content = document.createElement('div');
    content.className = 'message ' + (message.sender_type === 'admin' ? 'admin' : 'visitor');
    content.textContent = message.content;
    row.appendChild(content);
    messages.appendChild(row);
  }
  async function pull() {
    if (!visitorToken) return;
    const response = await fetch(base + '/w/messages?after_id=' + afterID, { headers: { 'X-Visitor-Token': visitorToken } });
    if (!response.ok) return;
    (await response.json()).forEach((item) => { afterID = item.id; appendMessage(item); });
    messages.scrollTop = messages.scrollHeight;
  }
  async function loadCaptcha() {
    const response = await fetch(base + '/w/captcha');
    if (!response.ok) throw new Error('验证码加载失败 · Captcha failed to load');
    captchaData = await response.json();
    captchaX = captchaData.tile_x;
    captchaY = captchaData.tile_y;
    captchaVerified = false;
    captchaMaster.src = new URL(captchaData.master_image, base).href;
    captchaTile.src = new URL(captchaData.tile_image, base).href;
    requestAnimationFrame(resetCaptcha);
  }
  function resetCaptcha() {
    if (!captchaData) return;
    const scale = captchaStage.clientWidth / captchaData.image_width;
    captchaTile.style.width = (captchaData.tile_width * scale) + 'px';
    captchaTile.style.height = (captchaData.tile_height * scale) + 'px';
    captchaTile.style.left = (captchaData.tile_x * scale) + 'px';
    captchaTile.style.top = (captchaData.tile_y * scale) + 'px';
    captchaHandle.style.left = '0px';
  }
  function openCaptcha() { captchaModal.hidden = false; captchaModal.style.display = 'grid'; requestAnimationFrame(resetCaptcha); }
  function finishCaptcha(offset) {
    const scale = captchaStage.clientWidth / captchaData.image_width;
    const max = Math.max(0, captchaData.image_width - captchaData.tile_width - captchaData.tile_x);
    const position = Math.max(0, Math.min(max, offset / scale));
    captchaX = captchaData.tile_x + Math.round(position);
    captchaY = captchaData.tile_y;
    captchaVerified = true;
    captchaTile.style.left = (captchaX * scale) + 'px';
    captchaHandle.style.left = (position * scale) + 'px';
    captchaModal.hidden = true;
    captchaModal.style.display = 'none';
    if (pendingSend) {
      pendingSend = false;
      sendMessage();
    }
  }
  bubble.onclick = () => { box.hidden = !box.hidden; if (!box.hidden) { error.textContent = ''; pull(); } };
  async function sendMessage() {
    const content = textarea.value.trim();
    const email = emailInput.value.trim();
    if (!validEmail(email)) { error.textContent = '请输入有效邮箱 · Enter a valid email'; emailInput.focus(); return; }
    if (!content) { error.textContent = '请输入消息 · Enter a message'; return; }
    if (!captchaVerified || !captchaData) return;
    sendButton.disabled = true;
    error.textContent = '';
    try {
      const response = await fetch(base + '/w/messages', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ SiteToken: siteToken, VisitorToken: visitorToken, Email: email, Content: content, CaptchaID: captchaData.captcha_id, CaptchaX: captchaX, CaptchaY: captchaY }) });
      if (!response.ok) { error.textContent = response.status === 401 ? '验证码无效，请重新验证 · Invalid captcha, please try again' : '发送失败，请稍后重试 · Send failed, please try again'; captchaData = null; captchaVerified = false; return; }
      const data = await response.json();
      visitorToken = data.visitor_token;
      localStorage.setItem('chatlet:' + siteToken, visitorToken);
      localStorage.setItem('chatlet-email:' + siteToken, email);
      textarea.value = '';
      captchaData = null;
      captchaVerified = false;
      pull();
    } finally { sendButton.disabled = false; }
  }
  sendButton.onclick = async () => {
    const content = textarea.value.trim();
    const email = emailInput.value.trim();
    if (!validEmail(email)) { error.textContent = '请输入有效邮箱 · Enter a valid email'; emailInput.focus(); return; }
    if (!content) { error.textContent = '请输入消息 · Enter a message'; return; }
    if (!captchaVerified) {
      pendingSend = true;
      error.textContent = '请先完成验证码 · Complete the captcha to send';
      try { if (!captchaData) await loadCaptcha(); openCaptcha(); } catch (e) { pendingSend = false; error.textContent = e.message; }
      return;
    }
    sendMessage();
  };
  let dragging = false;
  captchaHandle.onpointerdown = (event) => { if (!captchaData || captchaVerified) return; dragging = true; captchaHandle.setPointerCapture(event.pointerId); event.preventDefault(); };
  captchaHandle.onpointermove = (event) => { if (!dragging) return; const rect = captchaTrack.getBoundingClientRect(); const position = Math.max(0, Math.min(captchaTrack.clientWidth - captchaHandle.clientWidth, event.clientX - rect.left - captchaHandle.clientWidth / 2)); captchaHandle.style.left = position + 'px'; const scale = captchaStage.clientWidth / captchaData.image_width; captchaTile.style.left = (captchaData.tile_x * scale + position) + 'px'; };
  captchaHandle.onpointerup = () => { if (dragging) { dragging = false; finishCaptcha(parseFloat(captchaHandle.style.left) || 0); } };
  function closeCaptcha() {
    captchaModal.hidden = true;
    captchaModal.style.display = 'none';
    pendingSend = false;
  }
  shadow.querySelector('.captcha-close').onclick = closeCaptcha;
  captchaModal.onclick = (event) => { if (event.target === captchaModal) closeCaptcha(); };
  shadow.querySelector('.captcha-refresh').onclick = async () => { try { await loadCaptcha(); openCaptcha(); } catch (e) { error.textContent = e.message; } };
  setInterval(pull, 10000);
})();
