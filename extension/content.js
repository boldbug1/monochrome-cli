const STORAGE_KEY = 'playback-session';
const POLL_MS = 5000;

let lastSent = '';

function readSession() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed.session !== 'string' || !parsed.session.trim()) {
      return null;
    }
    return {
      session: parsed.session.trim(),
      expires: Number(parsed.expires) || 0,
    };
  } catch {
    return null;
  }
}

async function reportIfChanged(force = false) {
  const data = readSession();
  if (!data) return;
  const sig = `${data.session}:${data.expires}`;
  if (!force && sig === lastSent) return;
  lastSent = sig;
  try {
    await chrome.runtime.sendMessage({
      type: 'SESSION_UPDATE',
      session: data.session,
      expires: data.expires,
    });
  } catch {
    // Extension reloaded or service worker unavailable momentarily.
    lastSent = '';
  }
}

// Initial check when monochrome.st loads.
reportIfChanged(true);

// Sync when another tab updates localStorage or user returns to this tab.
window.addEventListener('storage', (e) => {
  if (e.key === STORAGE_KEY) {
    reportIfChanged(true);
  }
});
window.addEventListener('focus', () => reportIfChanged(false));
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) reportIfChanged(false);
});

// Lightweight same-tab check so session creation/renewal is caught within seconds.
setInterval(() => reportIfChanged(false), POLL_MS);

// Allow popup "Sync Now" button to request the latest session directly.
chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg?.type === 'GET_PAGE_SESSION') {
    sendResponse({ data: readSession() });
    return false;
  }
  return false;
});
