const badgeEl = document.getElementById('cli-badge');
const statusEl = document.getElementById('status-line');
const expiryEl = document.getElementById('expiry-line');
const syncBtn = document.getElementById('sync-btn');
const openBtn = document.getElementById('open-btn');

function formatExpiry(expires) {
  if (!expires) return 'No expiry reported';
  const secsLeft = Math.floor(expires - Date.now() / 1000);
  if (secsLeft <= 0) return 'Session expired — play a song on monochrome.st';
  const hrs = Math.floor(secsLeft / 3600);
  const mins = Math.floor((secsLeft % 3600) / 60);
  return hrs > 0 ? `Valid · ${hrs}h ${mins}m left` : `Valid · ${Math.max(1, mins)}m left`;
}

async function refreshStatus() {
  try {
    const resp = await chrome.runtime.sendMessage({ type: 'POPUP_STATUS' });
    if (!resp?.health?.ok) {
      badgeEl.textContent = 'OFFLINE';
      badgeEl.classList.remove('ok');
      statusEl.textContent = 'Start monochrome.exe to connect.';
      expiryEl.textContent = '';
      return;
    }
    badgeEl.textContent = 'ONLINE';
    badgeEl.classList.add('ok');
    if (resp.health.has_session) {
      statusEl.textContent = 'Connected & synced';
      expiryEl.textContent = formatExpiry(resp.health.expires);
    } else {
      statusEl.textContent = 'Connected · waiting for session';
      expiryEl.textContent = 'Open monochrome.st and play a track once.';
    }
  } catch {
    badgeEl.textContent = 'ERROR';
    badgeEl.classList.remove('ok');
    statusEl.textContent = 'Could not reach bridge.';
    expiryEl.textContent = '';
  }
}

syncBtn.addEventListener('click', async () => {
  syncBtn.disabled = true;
  statusEl.textContent = 'Syncing…';
  try {
    const resp = await chrome.runtime.sendMessage({ type: 'POPUP_SYNC_NOW' });
    if (resp?.ok) {
      statusEl.textContent = 'Synced to monochrome-cli';
      expiryEl.textContent = formatExpiry(resp.expires);
      badgeEl.textContent = 'ONLINE';
      badgeEl.classList.add('ok');
    } else {
      statusEl.textContent = resp?.error || 'Sync failed';
    }
  } catch {
    statusEl.textContent = 'Sync failed';
  } finally {
    syncBtn.disabled = false;
  }
});

openBtn.addEventListener('click', async () => {
  await chrome.tabs.create({ url: 'https://monochrome.st' });
});

refreshStatus();
