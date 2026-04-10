// Download page logic

(async function () {
  // Extract file ID from URL path: /d/<id>
  const pathParts = location.pathname.split('/');
  const fileId = pathParts[pathParts.length - 1];
  // Extract key from URL fragment
  const keyEncoded = location.hash.slice(1);

  function showState(name) {
    ['Loading', 'Error', 'Ready'].forEach(s => {
      document.getElementById('state' + s).style.display = s === name ? '' : 'none';
    });
  }

  function fatalError(msg) {
    document.getElementById('stateErrorMsg').textContent = msg;
    showState('Error');
  }

  if (!fileId || !keyEncoded) {
    fatalError('无效的分享链接：缺少文件 ID 或加密密钥。');
    return;
  }

  // Fetch file metadata
  let meta;
  try {
    const resp = await fetch('/api/file/' + fileId);
    if (resp.status === 404) { fatalError('文件不存在或已过期。'); return; }
    if (!resp.ok) { fatalError('获取文件信息失败: ' + resp.statusText); return; }
    meta = await resp.json();
  } catch (e) {
    fatalError('网络错误: ' + e.message);
    return;
  }

  // Check expiry
  const expiresAt = new Date(meta.expires_at);
  if (expiresAt < new Date()) { fatalError('此文件已过期。'); return; }

  // Check download limit
  if (meta.max_downloads > 0 && meta.download_count >= meta.max_downloads) {
    fatalError('此文件的下载次数已达上限。');
    return;
  }

  // Populate UI — expiry countdown
  function updateCountdown() {
    const diff = expiresAt - new Date();
    if (diff <= 0) { document.getElementById('dlExpiry').textContent = '已过期'; return; }
    const h = Math.floor(diff / 3600000);
    const m = Math.floor((diff % 3600000) / 60000);
    const s = Math.floor((diff % 60000) / 1000);
    const label = h > 0 ? `${h}h ${m}m` : m > 0 ? `${m}m ${s}s` : `${s}s`;
    document.getElementById('dlExpiry').textContent = `${expiresAt.toLocaleDateString()} (${label} 后到期)`;
  }
  updateCountdown();
  setInterval(updateCountdown, 1000);

  document.getElementById('dlDownloads').textContent =
    meta.max_downloads > 0
      ? `${meta.download_count} / ${meta.max_downloads}`
      : `${meta.download_count} / 不限`;

  // Try to decrypt metadata to show filename/size (key might need password)
  let encKey = null;
  let fileMeta = null;

  async function tryDecryptMeta(password) {
    const k = await deriveKey(keyEncoded, password || '', meta.password_salt || '');
    try {
      const fm = await decryptMeta(meta.encrypted_meta, k);
      return { key: k, meta: fm };
    } catch {
      return null;
    }
  }

  if (!meta.has_password) {
    const res = await tryDecryptMeta('');
    if (res) { encKey = res.key; fileMeta = res.meta; }
  }

  if (fileMeta) {
    document.getElementById('dlFileName').textContent = fileMeta.name;
    document.getElementById('dlFileSize').textContent = formatBytes(fileMeta.size);
  }

  showState('Ready');

  // Password section
  if (meta.has_password) {
    document.getElementById('passwordSection').style.display = '';
    document.getElementById('downloadBtn').disabled = true;

    document.getElementById('dlPassword').addEventListener('keydown', e => {
      if (e.key === 'Enter') document.getElementById('verifyBtn').click();
    });

    document.getElementById('verifyBtn').addEventListener('click', async () => {
      const pw = document.getElementById('dlPassword').value;
      const pwErrEl = document.getElementById('passwordError');
      pwErrEl.classList.remove('show');

      if (!pw) { pwErrEl.textContent = '请输入密码'; pwErrEl.classList.add('show'); return; }

      // Verify against server
      const derivedK = await deriveKey(keyEncoded, pw, meta.password_salt);
      const derivedKeyEncoded = await exportKey(derivedK);
      const authHash = await hashAuthKey(derivedKeyEncoded);

      const vResp = await fetch('/api/file/' + fileId + '/auth', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ auth_key_hash: authHash }),
      });

      if (!vResp.ok) {
        pwErrEl.textContent = '密码错误，请重试。';
        pwErrEl.classList.add('show');
        return;
      }

      // Password correct — derive key and decrypt meta
      const res = await tryDecryptMeta(pw);
      if (!res) {
        pwErrEl.textContent = '密钥派生失败，请检查密码。';
        pwErrEl.classList.add('show');
        return;
      }
      encKey = res.key;
      fileMeta = res.meta;
      document.getElementById('dlFileName').textContent = fileMeta.name;
      document.getElementById('dlFileSize').textContent = formatBytes(fileMeta.size);
      document.getElementById('passwordSection').style.display = 'none';
      document.getElementById('downloadBtn').disabled = false;

      // Store authHash for download request
      document.getElementById('downloadBtn').dataset.auth = authHash;
    });
  }

  // Download button
  document.getElementById('downloadBtn').addEventListener('click', async () => {
    if (!encKey) { alert('请先验证密码'); return; }
    const btn = document.getElementById('downloadBtn');
    btn.disabled = true;

    const progressWrap = document.getElementById('dlProgressWrap');
    const progressBar  = document.getElementById('dlProgressBar');
    const progressLabel = document.getElementById('dlProgressLabel');
    const progressPct  = document.getElementById('dlProgressPct');
    const dlError = document.getElementById('dlError');
    dlError.classList.remove('show');

    function setProgress(phase, pct) {
      progressWrap.classList.add('show');
      progressLabel.textContent = phase;
      const p = Math.round(pct * 100);
      progressPct.textContent = p + '%';
      progressBar.style.width = p + '%';
    }

    try {
      // Build download URL
      let dlUrl = '/api/file/' + fileId + '/download';
      const auth = btn.dataset.auth;
      if (auth) dlUrl += '?auth=' + encodeURIComponent(auth);

      setProgress('下载中...', 0.05);
      const resp = await fetch(dlUrl);
      if (resp.status === 410) throw new Error('下载次数已达上限');
      if (resp.status === 403) throw new Error('访问被拒绝');
      if (!resp.ok) throw new Error('下载失败: ' + resp.statusText);

      // Stream into ArrayBuffer with progress
      const contentLength = Number(resp.headers.get('Content-Length')) || 0;
      const reader = resp.body.getReader();
      const chunks = [];
      let received = 0;

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        chunks.push(value);
        received += value.length;
        if (contentLength > 0) setProgress('下载中...', 0.05 + (received / contentLength) * 0.45);
      }

      setProgress('解密中...', 0.5);
      const encBuf = concatBuffers(chunks.map(c => c.buffer));
      const mimeType = fileMeta ? fileMeta.type : 'application/octet-stream';
      const decBlob = await decryptChunked(encBuf, encKey, CHUNK_SIZE, mimeType, p => {
        setProgress('解密中...', 0.5 + p * 0.48);
      });

      setProgress('完成!', 1.0);

      // Trigger browser download
      const fileName = fileMeta ? fileMeta.name : 'download';
      const url = URL.createObjectURL(decBlob);
      const a = document.createElement('a');
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      setTimeout(() => { URL.revokeObjectURL(url); a.remove(); }, 1000);

    } catch (e) {
      dlError.textContent = '错误: ' + e.message;
      dlError.classList.add('show');
      btn.disabled = false;
    }
  });
})();
