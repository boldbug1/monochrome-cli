const BRIDGE_BASE = 'http://127.0.0.1:47832';
const STATE_KEY = 'bridgeState';

async function saveState(patch) {
  const prev = (await chrome.storage.local.get(STATE_KEY))[STATE_KEY] || {};
  const next = { ...prev, ...patch, updatedAt: Date.now() };
  await chrome.storage.local.set({ [STATE_KEY]: next });
  return next;
}

async function setBadge(text, color) {
  try {
    await chrome.action.setBadgeText({ text });
    if (color) {
      await chrome.action.setBadgeBackgroundColor({ color });
    }
  } catch {
    // Ignore badge update failures.
  }
}

async function pushSessionToCLI(session, expires) {
  if (!session || typeof session !== 'string') {
    return { ok: false, error: 'No playback session found on monochrome.st yet' };
  }
  try {
    const res = await fetch(`${BRIDGE_BASE}/session`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ session, expires: Number(expires) || 0 }),
    });
    if (!res.ok) {
      const msg = `HTTP ${res.status}`;
      await saveState({ connected: false, lastError: msg });
      await setBadge('ERR', '#525252');
      return { ok: false, error: msg };
    }
    await saveState({
      connected: true,
      lastSyncedAt: Date.now(),
      expires: Number(expires) || 0,
      lastError: '',
    });
    await setBadge('OK', '#171717');
    return { ok: true, expires: Number(expires) || 0 };
  } catch {
    const msg = 'monochrome-cli is not running';
    await saveState({ connected: false, lastError: msg });
    await setBadge('OFF', '#525252');
    return { ok: false, error: msg };
  }
}

async function checkHealth() {
  try {
    const res = await fetch(`${BRIDGE_BASE}/health`);
    if (!res.ok) return { ok: false };
    const data = await res.json();
    await saveState({
      connected: true,
      hasSession: Boolean(data.has_session),
      expires: Number(data.expires) || 0,
      lastError: '',
    });
    return { ok: true, ...data };
  } catch {
    await saveState({ connected: false, lastError: 'monochrome-cli is not running' });
    return { ok: false };
  }
}

async function syncFromOpenTab() {
  const tabs = await chrome.tabs.query({ url: 'https://monochrome.st/*' });
  if (!tabs.length) {
    return { ok: false, error: 'Open monochrome.st in a tab first' };
  }
  for (const tab of tabs) {
    try {
      const resp = await chrome.tabs.sendMessage(tab.id, { type: 'GET_PAGE_SESSION' });
      if (resp?.data?.session) {
        return await pushSessionToCLI(resp.data.session, resp.data.expires);
      }
    } catch {
      // Content script might not be injected yet on a pre-existing tab.
    }
  }
  return { ok: false, error: 'Play any song once on monochrome.st, then retry' };
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  (async () => {
    try {
      if (message?.type === 'SESSION_UPDATE') {
        if (!sender.url || !sender.url.startsWith('https://monochrome.st/')) {
          sendResponse({ ok: false, error: 'Untrusted sender' });
          return;
        }
        const result = await pushSessionToCLI(message.session, message.expires);
        sendResponse(result);
        return;
      }
      if (message?.type === 'POPUP_SYNC_NOW') {
        const result = await syncFromOpenTab();
        sendResponse(result);
        return;
      }
      if (message?.type === 'POPUP_STATUS') {
        const health = await checkHealth();
        const stored = (await chrome.storage.local.get(STATE_KEY))[STATE_KEY] || {};
        sendResponse({ ok: true, health, state: stored });
        return;
      }
      sendResponse({ ok: false, error: 'Unknown message' });
    } catch (err) {
      sendResponse({ ok: false, error: err?.message || 'Unexpected error' });
    }
  })();
  return true;
});
