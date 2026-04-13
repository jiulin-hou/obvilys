// Chat room client logic

(async function () {
  // Parse room ID from URL path: /c/<id>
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
    // Have key from URL fragment — use directly (works for both password and non-password rooms)
    try {
      encKey = await importKey(keyEncoded);
    } catch (e) {
      showError('密钥无效: ' + e.message);
      return;
    }
  } else if (roomInfo.has_password) {
    // No key in URL but room has password — derive from password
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

  let selectedFile = null;

  // --- UI helpers ---
  function addMessage(html, cls) {
    const div = document.createElement('div');
    div.className = 'chat-msg ' + cls;
    div.innerHTML = html;
    messagesEl.appendChild(div);
    messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  function addSystemMsg(text) {
    addMessage(text, 'system');
  }

  function updateOnline(n) {
    onlineCountEl.textContent = n + ' 人在线';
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
    updateOnline(roomInfo.online + 1);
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
    let msg;
    try { msg = JSON.parse(evt.data); } catch { return; }

    switch (msg.type) {
      case 'text': {
        try {
          const text = await decryptText(msg.data);
          const escaped = text.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
          addMessage(escaped, 'theirs');
        } catch {
          addMessage('[解密失败]', 'theirs');
        }
        break;
      }
      case 'file': {
        try {
          const meta = await decryptMeta(msg.encrypted_meta, encKey);
          const fileId = msg.file_id;
          const html = '<div class="chat-msg-file" data-file-id="' + fileId + '">' +
            meta.name + ' (' + formatBytes(meta.size) + ')' +
            '</div>';
          addMessage(html, 'theirs');
        } catch {
          addMessage('[文件消息解密失败]', 'theirs');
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
        addSystemMsg('聊天室已关闭: ' + (msg.reason === 'owner_left' ? '房主已离开' : msg.reason));
        ws.close();
        break;
    }
  };

  // --- Send text ---
  async function sendText() {
    const text = msgInput.value.trim();
    if (!text || ws.readyState !== WebSocket.OPEN) return;

    const encrypted = await encryptText(text);
    ws.send(JSON.stringify({ type: 'text', data: encrypted }));

    const escaped = text.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
    addMessage(escaped, 'mine');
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
      // Encrypt file
      const encBuf = await encryptChunked(selectedFile, encKey);
      const encBlob = new Blob([encBuf], { type: 'application/octet-stream' });

      // Encrypt metadata
      const meta = { name: selectedFile.name, type: selectedFile.type || 'application/octet-stream', size: selectedFile.size };
      const encMeta = await encryptMeta(meta, encKey);

      // Upload via HTTP
      const form = new FormData();
      form.append('file', encBlob, 'encrypted');
      const resp = await fetch('/api/chat/' + roomId + '/upload', { method: 'POST', body: form });
      if (!resp.ok) throw new Error('上传失败');
      const data = await resp.json();

      // Broadcast file message via WebSocket
      ws.send(JSON.stringify({
        type: 'file',
        file_id: data.file_id,
        encrypted_meta: encMeta,
      }));

      // Show in own chat
      addMessage('<div class="chat-msg-file">' + meta.name + ' (' + formatBytes(meta.size) + ')</div>', 'mine');

      selectedFile = null;
      fileInput.value = '';
      filePreview.style.display = 'none';
    } catch (e) {
      alert('文件发送失败: ' + e.message);
    }
    fileSendBtn.disabled = false;
  });

  // --- Download file on click ---
  messagesEl.addEventListener('click', async (e) => {
    const fileEl = e.target.closest('.chat-msg-file');
    if (!fileEl || !fileEl.dataset.fileId) return;

    const fileId = fileEl.dataset.fileId;
    try {
      // Download encrypted file
      const resp = await fetch('/api/chat/' + roomId + '/file/' + fileId);
      if (!resp.ok) throw new Error('下载失败');

      const reader = resp.body.getReader();
      const chunks = [];
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        chunks.push(value);
      }
      const encBuf = concatBuffers(chunks);

      // Decrypt file
      const decBlob = await decryptChunked(encBuf, encKey, CHUNK_SIZE, 'application/octet-stream');

      // Trigger download
      const url = URL.createObjectURL(decBlob);
      const a = document.createElement('a');
      a.href = url;
      a.download = fileEl.textContent.split(' (')[0] || 'download';
      document.body.appendChild(a);
      a.click();
      setTimeout(() => { URL.revokeObjectURL(url); a.remove(); }, 1000);
    } catch (e) {
      alert('文件下载失败: ' + e.message);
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
