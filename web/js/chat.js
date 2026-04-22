// Chat room client logic

(async function () {
  const pathParts = location.pathname.split('/');
  const roomId = pathParts[pathParts.length - 1];
  const keyEncoded = location.hash.slice(1);

  function showState(name) {
    ['Loading', 'Error', 'Chat'].forEach(s => {
      const el = document.getElementById('state' + s);
      if (el) el.style.display = s === name ? '' : 'none';
    });
  }

  function showError(msg) {
    document.getElementById('errorText').textContent = msg;
    showState('Error');
  }

  if (!roomId) {
    showError('无效的聊天室链接：缺少房间 ID。');
    return;
  }

  // Fetch room info
  let roomInfo;
  try {
    const resp = await fetch('/api/chat/' + roomId + '/info');
    if (resp.status === 404) { showError('聊天室不存在或已关闭。'); return; }
    if (!resp.ok) { showError('获取聊天室信息失败。'); return; }
    roomInfo = await resp.json();
  } catch (e) {
    showError('网络错误: ' + e.message);
    return;
  }

  // Resolve encryption key
  let encKey;
  if (keyEncoded) {
    try {
      encKey = await importKey(keyEncoded);
    } catch (e) {
      showError('密钥无效: ' + e.message);
      return;
    }
  } else if (roomInfo.has_password) {
    const password = prompt('请输入聊天室密码:');
    if (!password) { showError('未输入密码。'); return; }
    try {
      encKey = await deriveKeyFromPassword(password, roomInfo.password_salt);
    } catch (e) {
      showError('密钥派生失败: ' + e.message);
      return;
    }
  } else {
    showError('无效的聊天室链接：缺少加密密钥。');
    return;
  }

  // Compute auth hash for WebSocket connection
  const authKeyEncoded = await exportKey(encKey);
  const authHash = roomInfo.has_password ? await hashAuthKey(authKeyEncoded) : '';

  // Connect WebSocket
  const wsProto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  let wsUrl = wsProto + '//' + location.host + '/ws/chat/' + roomId;
  if (authHash) wsUrl += '?auth=' + encodeURIComponent(authHash);

  let ws;
  try {
    ws = new WebSocket(wsUrl);
  } catch (e) {
    showError('WebSocket 连接失败: ' + e.message);
    return;
  }

  const messagesEl = document.getElementById('messages');
  const msgInput = document.getElementById('msgInput');
  const sendBtn = document.getElementById('sendBtn');
  const leaveBtn = document.getElementById('leaveBtn');
  const fileInput = document.getElementById('chatFileInput');
  const filePreview = document.getElementById('filePreview');
  const filePreviewName = document.getElementById('filePreviewName');
  const filePreviewCancel = document.getElementById('filePreviewCancel');
  const fileSendBtn = document.getElementById('fileSendBtn');
  const roomCodeEl = document.getElementById('roomCode');
  const onlineCountEl = document.getElementById('onlineCount');
  const maxMembers = roomInfo.max_members;

  let selectedFile = null;

  // --- UI helpers (XSS-safe: never use innerHTML with external data) ---
  function addTextMessage(text, cls) {
    const div = document.createElement('div');
    div.className = 'chat-msg ' + cls;
    div.textContent = text;
    messagesEl.appendChild(div);
    messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  function addFileMessage(fileName, fileSize, fileId, cls) {
    const div = document.createElement('div');
    div.className = 'chat-msg ' + cls;
    const inner = document.createElement('div');
    inner.className = 'chat-msg-file';
    if (fileId) inner.dataset.fileId = fileId;
    inner.dataset.fileName = fileName;
    inner.textContent = fileName + ' (' + formatBytes(fileSize) + ')';
    div.appendChild(inner);
    messagesEl.appendChild(div);
    messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  function addSystemMsg(text) {
    const div = document.createElement('div');
    div.className = 'chat-msg system';
    div.textContent = text;
    messagesEl.appendChild(div);
    messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  function updateOnline(n) {
    onlineCountEl.textContent = n + '/' + maxMembers + ' 人在线';
  }

  // --- Encrypt/Decrypt text messages ---
  async function encryptText(text) {
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const plain = new TextEncoder().encode(text);
    const cipher = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, encKey, plain);
    const out = new Uint8Array(12 + cipher.byteLength);
    out.set(iv, 0);
    out.set(new Uint8Array(cipher), 12);
    return bufToBase64url(out.buffer);
  }

  async function decryptText(b64) {
    const buf = base64urlToBuf(b64);
    const iv = new Uint8Array(buf, 0, 12);
    const cipher = new Uint8Array(buf, 12);
    const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, encKey, cipher);
    return new TextDecoder().decode(plain);
  }

  // --- WebSocket handlers ---
  ws.onopen = () => {
    showState('Chat');
    roomCodeEl.textContent = '房间号: ' + roomInfo.code;
    updateOnline(roomInfo.online);
    addSystemMsg('已连接到聊天室');
  };

  ws.onclose = () => {
    addSystemMsg('连接已断开');
    sendBtn.disabled = true;
    msgInput.disabled = true;
  };

  ws.onerror = () => {
    showError('WebSocket 连接出错');
  };

  ws.onmessage = async (evt) => {
    try {
      let msg;
      try { msg = JSON.parse(evt.data); } catch { return; }

      switch (msg.type) {
        case 'text': {
          try {
            const text = await decryptText(msg.data);
            addTextMessage(text, 'theirs');
          } catch {
            addTextMessage('[解密失败]', 'theirs');
          }
          break;
        }
        case 'file': {
          try {
            const meta = await decryptMeta(msg.encrypted_meta, encKey);
            const name = typeof meta.name === 'string' ? meta.name : 'unknown';
            const size = typeof meta.size === 'number' ? meta.size : 0;
            addFileMessage(name, size, msg.file_id, 'theirs');
          } catch {
            addTextMessage('[文件消息解密失败]', 'theirs');
          }
          break;
        }
        case 'join':
          updateOnline(msg.online);
          addSystemMsg('有人加入了聊天室');
          break;
        case 'leave':
          updateOnline(msg.online);
          addSystemMsg('有人离开了聊天室');
          break;
        case 'room_closed':
          addSystemMsg('聊天室已关闭: ' + (
            msg.reason === 'owner_left'    ? '房主已离开' :
            msg.reason === 'owner_timeout' ? '房主未能重新连接' :
            '房间已被关闭'
          ));
          ws.close();
          break;
        case 'owner_away': {
          const banner = document.getElementById('ownerAwayBanner');
          const countdownEl = document.getElementById('ownerAwayCountdown');
          banner.style.display = '';
          const deadline = msg.deadline * 1000;
          const tick = () => {
            const secs = Math.max(0, Math.round((deadline - Date.now()) / 1000));
            countdownEl.textContent = secs;
            if (secs > 0) setTimeout(tick, 1000);
          };
          tick();
          break;
        }
        case 'owner_back':
          document.getElementById('ownerAwayBanner').style.display = 'none';
          addSystemMsg('房主已重新连接');
          break;
      }
    } catch (e) {
      console.error('chat: onmessage error:', e);
    }
  };

  // --- Send text ---
  async function sendText() {
    const text = msgInput.value.trim();
    if (!text || ws.readyState !== WebSocket.OPEN) return;

    const encrypted = await encryptText(text);
    ws.send(JSON.stringify({ type: 'text', data: encrypted }));

    addTextMessage(text, 'mine');
    msgInput.value = '';
  }

  sendBtn.addEventListener('click', sendText);
  msgInput.addEventListener('keydown', e => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      sendText();
    }
  });

  // --- File selection ---
  fileInput.addEventListener('change', () => {
    if (fileInput.files[0]) {
      selectedFile = fileInput.files[0];
      filePreviewName.textContent = selectedFile.name + ' (' + formatBytes(selectedFile.size) + ')';
      filePreview.style.display = 'flex';
    }
  });

  filePreviewCancel.addEventListener('click', () => {
    selectedFile = null;
    fileInput.value = '';
    filePreview.style.display = 'none';
  });

  // --- Send file ---
  fileSendBtn.addEventListener('click', async () => {
    if (!selectedFile || ws.readyState !== WebSocket.OPEN) return;
    fileSendBtn.disabled = true;

    try {
      const encBuf = await encryptChunked(selectedFile, encKey);
      const encBlob = new Blob([encBuf], { type: 'application/octet-stream' });

      const meta = { name: selectedFile.name, type: selectedFile.type || 'application/octet-stream', size: selectedFile.size };
      const encMeta = await encryptMeta(meta, encKey);

      const form = new FormData();
      form.append('file', encBlob, 'encrypted');
      let uploadUrl = '/api/chat/' + roomId + '/upload';
      if (authHash) uploadUrl += '?auth=' + encodeURIComponent(authHash);
      const resp = await fetch(uploadUrl, { method: 'POST', body: form });
      if (!resp.ok) throw new Error('上传失败');
      const data = await resp.json();

      ws.send(JSON.stringify({
        type: 'file',
        file_id: data.file_id,
        encrypted_meta: encMeta,
      }));

      addFileMessage(meta.name, meta.size, null, 'mine');

      selectedFile = null;
      fileInput.value = '';
      filePreview.style.display = 'none';
    } catch (e) {
      addSystemMsg('文件发送失败: ' + e.message);
    }
    fileSendBtn.disabled = false;
  });

  // --- Download file on click ---
  messagesEl.addEventListener('click', async (e) => {
    const fileEl = e.target.closest('.chat-msg-file');
    if (!fileEl || !fileEl.dataset.fileId) return;

    const fileId = fileEl.dataset.fileId;
    const fileName = fileEl.dataset.fileName || 'download';
    try {
      let dlUrl = '/api/chat/' + roomId + '/file/' + fileId;
      if (authHash) dlUrl += '?auth=' + encodeURIComponent(authHash);
      const resp = await fetch(dlUrl);
      if (!resp.ok) throw new Error('下载失败');

      const reader = resp.body.getReader();
      const chunks = [];
      let totalBytes = 0;
      const maxBytes = 2 * 1024 * 1024 * 1024; // 2GB safety limit
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        totalBytes += value.byteLength;
        if (totalBytes > maxBytes) throw new Error('文件过大');
        chunks.push(value);
      }
      const encBuf = concatBuffers(chunks);

      const decBlob = await decryptChunked(encBuf, encKey, CHUNK_SIZE, 'application/octet-stream');

      const url = URL.createObjectURL(decBlob);
      const a = document.createElement('a');
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      setTimeout(() => { URL.revokeObjectURL(url); a.remove(); }, 1000);
    } catch (e) {
      addSystemMsg('文件下载失败: ' + e.message);
    }
  });

  // --- Leave button ---
  leaveBtn.addEventListener('click', () => {
    if (confirm('确定要离开聊天室吗？')) {
      ws.close();
    }
  });

  // --- Before unload warning ---
  window.addEventListener('beforeunload', (e) => {
    if (ws.readyState === WebSocket.OPEN) {
      e.preventDefault();
      e.returnValue = '';
    }
  });
})();
