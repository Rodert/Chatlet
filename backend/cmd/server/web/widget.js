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
      .error { color: #b42318; font-size: 12px; margin-top: 5px; min-height: 16px; }
    </style>
    <div class="bubble">在线咨询</div>
    <div class="box" hidden>
      <div class="notice">留言板：消息提交后会进入客服后台，由客服查看后再回复，这里不是实时聊天窗口。</div>
      <div class="msgs"></div>
      <div class="field"><label>邮箱（必填）</label><input type="email" placeholder="you@example.com" autocomplete="email" required></div>
      <div class="row"><textarea rows="2" placeholder="请输入消息"></textarea><button>发送</button></div>
      <div class="error" aria-live="polite"></div>
    </div>
  `;
  document.body.appendChild(root);

  const bubble = shadow.querySelector('.bubble');
  const box = shadow.querySelector('.box');
  const messages = shadow.querySelector('.msgs');
  const emailInput = shadow.querySelector('input');
  const textarea = shadow.querySelector('textarea');
  const sendButton = shadow.querySelector('button');
  const error = shadow.querySelector('.error');
  let visitorToken = localStorage.getItem('chatlet:' + siteToken) || '';
  let afterID = 0;
  emailInput.value = localStorage.getItem('chatlet-email:' + siteToken) || '';
  const base = new URL(script.src).origin;

  function validEmail(value) {
    return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value) && value.length <= 320;
  }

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
    const items = await response.json();
    items.forEach((item) => {
      afterID = item.id;
      appendMessage(item);
    });
    messages.scrollTop = messages.scrollHeight;
  }

  bubble.onclick = () => {
    box.hidden = !box.hidden;
    if (!box.hidden) {
      error.textContent = '';
      pull();
    }
  };

  sendButton.onclick = async () => {
    const content = textarea.value.trim();
    const email = emailInput.value.trim();
    if (!validEmail(email)) {
      error.textContent = '请输入有效邮箱';
      emailInput.focus();
      return;
    }
    if (!content) return;
    sendButton.disabled = true;
    error.textContent = '';
    try {
      const response = await fetch(base + '/w/messages', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ SiteToken: siteToken, VisitorToken: visitorToken, Email: email, Content: content }),
      });
      if (!response.ok) {
        error.textContent = '发送失败，请稍后重试';
        return;
      }
      const data = await response.json();
      visitorToken = data.visitor_token;
      localStorage.setItem('chatlet:' + siteToken, visitorToken);
      localStorage.setItem('chatlet-email:' + siteToken, email);
      textarea.value = '';
      pull();
    } finally {
      sendButton.disabled = false;
    }
  };

  setInterval(pull, 10000);
})();
