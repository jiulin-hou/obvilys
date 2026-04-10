// Upload page logic

const dropZone   = document.getElementById('dropZone');
const fileInput  = document.getElementById('fileInput');
const fileSelected = document.getElementById('fileSelected');
const fileNameEl = document.getElementById('fileName');
const fileSizeEl = document.getElementById('fileSize');
const uploadBtn  = document.getElementById('uploadBtn');
const progressWrap = document.getElementById('progressWrap');
const progressBar  = document.getElementById('progressBar');
const progressLabel = document.getElementById('progressLabel');
const progressPct   = document.getElementById('progressPct');
const result     = document.getElementById('result');
const shareLink  = document.getElementById('shareLink');
const copyBtn    = document.getElementById('copyBtn');
const errorMsg   = document.getElementById('errorMsg');
const qrCanvas   = document.getElementById('qrCanvas');

let selectedFile = null;

// Drag & drop
dropZone.addEventListener('dragover', e => { e.preventDefault(); dropZone.classList.add('dragover'); });
dropZone.addEventListener('dragleave', () => dropZone.classList.remove('dragover'));
dropZone.addEventListener('drop', e => {
  e.preventDefault();
  dropZone.classList.remove('dragover');
  const f = e.dataTransfer.files[0];
  if (f) setFile(f);
});

fileInput.addEventListener('change', () => {
  if (fileInput.files[0]) setFile(fileInput.files[0]);
});

function setFile(f) {
  selectedFile = f;
  fileNameEl.textContent = f.name;
  fileSizeEl.textContent = formatBytes(f.size);
  fileSelected.classList.add('show');
  uploadBtn.disabled = false;
  uploadBtn.textContent = '加密并上传';
  hideError();
  result.classList.remove('show');
}

copyBtn.addEventListener('click', () => {
  navigator.clipboard.writeText(shareLink.textContent).then(() => {
    copyBtn.textContent = '已复制!';
    copyBtn.classList.add('copied');
    setTimeout(() => { copyBtn.textContent = '复制链接'; copyBtn.classList.remove('copied'); }, 2000);
  });
});

uploadBtn.addEventListener('click', doUpload);

function setProgress(phase, pct) {
  progressWrap.classList.add('show');
  progressLabel.textContent = phase;
  const p = Math.round(pct * 100);
  progressPct.textContent = p + '%';
  progressBar.style.width = p + '%';
}

function showError(msg) {
  errorMsg.textContent = msg;
  errorMsg.classList.add('show');
}

function hideError() {
  errorMsg.classList.remove('show');
}

async function doUpload() {
  if (!selectedFile) return;
  hideError();
  uploadBtn.disabled = true;

  try {
    // 1. Generate encryption key
    setProgress('生成加密密钥...', 0.02);
    const key = await generateKey();
    const keyEncoded = await exportKey(key);

    // 2. Handle optional password
    const password = document.getElementById('password').value;
    let saltEncoded = '';
    let authKeyHash = '';
    let encKey = key;

    if (password) {
      saltEncoded = generateSalt();
      encKey = await deriveKey(keyEncoded, password, saltEncoded);
      const authKeyEncoded = await exportKey(encKey);
      authKeyHash = await hashAuthKey(authKeyEncoded);
    }

    // 3. Encrypt metadata
    setProgress('加密文件元数据...', 0.05);
    const meta = { name: selectedFile.name, type: selectedFile.type || 'application/octet-stream', size: selectedFile.size };
    const encryptedMeta = await encryptMeta(meta, encKey);

    // 4. Encrypt file content
    setProgress('加密文件内容...', 0.1);
    const encryptedBuf = await encryptChunked(selectedFile, encKey, CHUNK_SIZE, p => {
      setProgress('加密文件内容...', 0.1 + p * 0.6);
    });
    const encryptedBlob = new Blob([encryptedBuf], { type: 'application/octet-stream' });

    // 5. Upload
    setProgress('上传中...', 0.7);
    const expiry = document.getElementById('expiry').value;
    const maxDownloads = document.getElementById('maxDownloads').value;

    const form = new FormData();
    form.append('file', encryptedBlob, 'encrypted');
    form.append('encrypted_meta', encryptedMeta);
    form.append('chunk_size', CHUNK_SIZE.toString());
    form.append('size', selectedFile.size.toString());
    form.append('expiry', expiry);
    form.append('max_downloads', maxDownloads);
    if (authKeyHash) form.append('auth_key_hash', authKeyHash);
    if (saltEncoded) form.append('password_salt', saltEncoded);

    const resp = await xhrUpload(form, p => setProgress('上传中...', 0.7 + p * 0.28));
    if (!resp.ok) throw new Error(await resp.text());
    const data = await resp.json();

    setProgress('完成!', 1.0);

    // 6. Build share URL with key in fragment
    const shareUrl = data.url + '#' + keyEncoded;
    shareLink.textContent = shareUrl;
    result.classList.add('show');

    // 7. QR code
    if (typeof QRCode !== 'undefined') {
      QRCode.toCanvas(qrCanvas, shareUrl, { width: 160, margin: 1 }, err => {
        if (err) console.error('QR error:', err);
      });
    } else {
      document.getElementById('qrWrap').style.display = 'none';
    }

  } catch (err) {
    showError('上传失败: ' + err.message);
    uploadBtn.disabled = false;
    uploadBtn.textContent = '重试上传';
  }
}

function xhrUpload(formData, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/upload');
    xhr.upload.onprogress = e => { if (e.lengthComputable) onProgress(e.loaded / e.total); };
    xhr.onload = () => resolve({ ok: xhr.status < 400, status: xhr.status, json: () => JSON.parse(xhr.responseText), text: () => xhr.responseText });
    xhr.onerror = () => reject(new Error('网络错误'));
    xhr.send(formData);
  });
}
