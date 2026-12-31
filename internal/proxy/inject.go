package proxy

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"devfocus-os/internal/state"
	"devfocus-os/internal/topics"
)

// injectedCSS uses the completely isolated `dfos-*` namespace so it NEVER conflicts with
// the standalone `youtube-dev-focus` Chrome extension (even when that extension is installed & paused!).
const injectedCSS = `
[data-dfos-hidden="true"],
[data-dfos-ad-hidden="true"],
[data-dfos-empty-row="true"],
[data-dfos-empty-shelf="true"] {
  display: none !important;
}

/* Pre-paint cosmetic YouTube ad hiding when blockAds is enabled */
html.dfos-active.dfos-block-ads ytd-ad-slot-renderer,
html.dfos-active.dfos-block-ads ytd-in-feed-ad-layout-renderer,
html.dfos-active.dfos-block-ads ytd-promoted-sparkles-web-renderer,
html.dfos-active.dfos-block-ads ytd-promoted-sparkles-text-search-renderer,
html.dfos-active.dfos-block-ads ytd-display-ad-renderer,
html.dfos-active.dfos-block-ads ytd-companion-slot-renderer,
html.dfos-active.dfos-block-ads ytd-action-companion-ad-renderer,
html.dfos-active.dfos-block-ads ytd-banner-promo-renderer,
html.dfos-active.dfos-block-ads ytd-statement-banner-renderer,
html.dfos-active.dfos-block-ads ytd-mealbar-promo-renderer,
html.dfos-active.dfos-block-ads ytd-brand-video-shelf-renderer,
html.dfos-active.dfos-block-ads ytd-primetime-promo-renderer,
html.dfos-active.dfos-block-ads #masthead-ad,
html.dfos-active.dfos-block-ads #player-ads,
html.dfos-active.dfos-block-ads .ytp-ad-overlay-container,
html.dfos-active.dfos-block-ads .ytp-ad-text-overlay,
html.dfos-active.dfos-block-ads .ytp-ad-image-overlay,
html.dfos-active.dfos-block-ads ytd-rich-item-renderer:has(ytd-ad-slot-renderer) {
  display: none !important;
}

/* Immediate pre-paint Shorts shelf hiding when hideShorts is enabled */
html.dfos-active.dfos-hide-shorts ytd-reel-shelf-renderer,
html.dfos-active.dfos-hide-shorts ytd-rich-shelf-renderer[is-shorts],
html.dfos-active.dfos-hide-shorts ytm-shorts-lockup-view-model,
html.dfos-active.dfos-hide-shorts ytm-shorts-lockup-view-model-v2,
html.dfos-active.dfos-hide-shorts ytd-reel-item-renderer {
  display: none !important;
}

/* Optional distraction-free comment hiding */
html.dfos-active.dfos-hide-comments ytd-comments#comments {
  display: none !important;
}

/* Floating minimal status pill (draggable & hideable) */
#dfos-status-pill {
  position: fixed;
  right: 18px;
  bottom: 18px;
  z-index: 2147483000;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px 7px 12px;
  border-radius: 999px;
  background: rgba(15, 23, 42, 0.94);
  color: #f8fafc;
  border: 1px solid rgba(148, 163, 184, 0.3);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.4);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  font-size: 12px;
  line-height: 1;
  letter-spacing: 0.01em;
  user-select: none;
  cursor: grab;
  touch-action: none;
}

#dfos-status-pill.dfos-dragging {
  cursor: grabbing;
  border-color: rgba(56, 189, 248, 0.85);
}

#dfos-status-pill:hover {
  border-color: rgba(56, 189, 248, 0.55);
}

#dfos-status-pill .dfos-grip {
  color: #64748b;
  font-size: 12px;
  letter-spacing: -1px;
  cursor: grab;
}

#dfos-status-pill .dfos-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #22c55e;
  box-shadow: 0 0 8px rgba(34, 197, 94, 0.75);
  flex-shrink: 0;
}

#dfos-status-pill.dfos-paused .dfos-dot {
  background: #f59e0b;
  box-shadow: 0 0 8px rgba(245, 158, 11, 0.75);
}

#dfos-status-pill.dfos-cooldown .dfos-dot {
  background: #ef4444;
  box-shadow: 0 0 8px rgba(239, 68, 68, 0.75);
}

#dfos-status-pill .dfos-text {
  color: #e2e8f0;
  font-weight: 500;
  white-space: nowrap;
}

#dfos-status-pill .dfos-btn {
  appearance: none;
  border: 1px solid rgba(148, 163, 184, 0.3);
  background: rgba(30, 41, 59, 0.9);
  color: #f1f5f9;
  border-radius: 999px;
  padding: 4px 9px;
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
}

#dfos-status-pill .dfos-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

#dfos-status-pill .dfos-btn:hover:not(:disabled) {
  background: rgba(56, 189, 248, 0.22);
  border-color: rgba(56, 189, 248, 0.6);
}

#dfos-status-pill .dfos-hide-btn {
  appearance: none;
  border: none;
  background: transparent;
  color: #94a3b8;
  font-size: 14px;
  line-height: 1;
  padding: 2px 4px;
  border-radius: 999px;
  cursor: pointer;
}

#dfos-status-pill .dfos-hide-btn:hover {
  color: #f8fafc;
  background: rgba(148, 163, 184, 0.2);
}

/* Tiny unobtrusive restore tab when pill is hidden */
#dfos-pill-restore {
  position: fixed;
  right: 12px;
  bottom: 12px;
  z-index: 2147483000;
  width: 28px;
  height: 28px;
  border-radius: 999px;
  border: 1px solid rgba(148, 163, 184, 0.35);
  background: rgba(15, 23, 42, 0.8);
  color: #38bdf8;
  font-size: 13px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  opacity: 0.45;
  transition: opacity 0.2s ease, transform 0.15s ease;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.35);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}

#dfos-pill-restore:hover {
  opacity: 1;
  transform: scale(1.06);
}

/* Fullscreen stop overlay when interval or daily limit ends mid-playback */
#dfos-stop-overlay {
  position: fixed;
  inset: 0;
  z-index: 2147483400;
  background: rgba(2, 6, 23, 0.94);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}

#dfos-stop-card {
  width: 460px;
  max-width: 94vw;
  background: #0f172a;
  color: #f8fafc;
  border: 1px solid rgba(248, 113, 113, 0.4);
  border-radius: 20px;
  padding: 26px;
  box-shadow: 0 25px 60px rgba(0, 0, 0, 0.65);
  text-align: center;
}

#dfos-stop-card .df-badge {
  display: inline-block;
  padding: 5px 12px;
  border-radius: 999px;
  background: rgba(239, 68, 68, 0.16);
  color: #f87171;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  margin-bottom: 12px;
}

#dfos-stop-card h2 {
  margin: 0 0 8px;
  font-size: 20px;
  font-weight: 800;
}

#dfos-stop-card p {
  margin: 0 0 16px;
  font-size: 13px;
  color: #94a3b8;
  line-height: 1.5;
}

#dfos-stop-card .df-timer-box {
  padding: 12px;
  border-radius: 12px;
  background: rgba(30, 41, 59, 0.85);
  border: 1px solid rgba(148, 163, 184, 0.22);
  font-size: 14px;
  font-weight: 700;
  color: #38bdf8;
  margin-bottom: 18px;
}

#dfos-stop-card .df-actions {
  display: flex;
  gap: 10px;
  justify-content: center;
  flex-wrap: wrap;
}

#dfos-stop-card button {
  padding: 10px 16px;
  border-radius: 10px;
  border: 1px solid rgba(148, 163, 184, 0.35);
  background: #1e293b;
  color: #f8fafc;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

#dfos-stop-card button.df-primary {
  background: #0284c7;
  border-color: #38bdf8;
}

#dfos-modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 2147483500;
  background: rgba(2, 6, 23, 0.78);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}

#dfos-modal {
  width: 360px;
  max-width: 92vw;
  background: #0f172a;
  color: #f8fafc;
  border: 1px solid rgba(148, 163, 184, 0.28);
  border-radius: 16px;
  padding: 20px;
  box-shadow: 0 20px 50px rgba(0, 0, 0, 0.6);
}

#dfos-modal h3 { margin: 0 0 6px 0; font-size: 16px; font-weight: 700; }
#dfos-modal p { margin: 0 0 14px 0; font-size: 13px; color: #94a3b8; line-height: 1.45; }
#dfos-modal input, #dfos-modal select {
  width: 100%; box-sizing: border-box; margin-bottom: 10px; padding: 9px 11px;
  border-radius: 10px; border: 1px solid rgba(148, 163, 184, 0.35);
  background: #1e293b; color: #f8fafc; font-size: 13px;
}
#dfos-modal .df-row { display: flex; gap: 8px; justify-content: flex-end; margin-top: 6px; }
#dfos-modal .df-err { color: #f87171; font-size: 12px; margin-bottom: 8px; min-height: 16px; }
#dfos-modal button {
  padding: 8px 14px; border-radius: 10px; border: 1px solid rgba(148, 163, 184, 0.35);
  background: #1e293b; color: #f8fafc; font-size: 13px; font-weight: 600; cursor: pointer;
}
#dfos-modal button.df-primary { background: #0284c7; border-color: #38bdf8; }
`

const injectedJSTemplate = `
(function () {
  'use strict';
  if (window.__DEVFOCUS_OS_LOADED__) return;
  window.__DEVFOCUS_OS_LOADED__ = true;

  var API_BASE = '/__devfocus_api__';
  var BOOT = __DEVFOCUS_BOOTSTRAP_JSON__;
  var PILL_POS_KEY = 'dfos_pill_pos_v1';
  var PILL_HIDDEN_KEY = 'dfos_pill_hidden_v1';
  var TAB_ID = (function () {
    try {
      var existing = sessionStorage.getItem('dfos_tab_id_v1');
      if (existing) return existing;
      var buf = new Uint8Array(8);
      if (window.crypto && crypto.getRandomValues) crypto.getRandomValues(buf);
      else for (var i = 0; i < buf.length; i++) buf[i] = Math.floor(Math.random() * 256);
      var id = 't_' + Array.prototype.map.call(buf, function (b) { return ('0' + b.toString(16)).slice(-2); }).join('');
      sessionStorage.setItem('dfos_tab_id_v1', id);
      return id;
    } catch (_) {
      return 't_' + String(Math.floor(Math.random() * 1e9));
    }
  })();
  var pillDragInstalled = false;
  var stoppedVideoByOverlay = false;

  var VIDEO_CARD_SELECTORS = [
    'ytd-rich-item-renderer',
    'ytd-video-renderer',
    'ytd-compact-video-renderer',
    'ytd-grid-video-renderer',
    'ytd-playlist-renderer',
    'ytd-compact-playlist-renderer',
    'ytd-radio-renderer',
    'ytd-compact-radio-renderer',
    'ytd-movie-renderer',
    'ytd-post-renderer',
    'ytd-backstage-post-thread-renderer',
    'ytd-mini-game-card-view-model',
    'yt-lockup-view-model',
    'ytm-shorts-lockup-view-model',
    'ytm-shorts-lockup-view-model-v2',
    'ytd-reel-item-renderer'
  ];
  var OUTER_CARD_SELECTOR = VIDEO_CARD_SELECTORS.join(', ');
  var ENDSCREEN_SELECTOR = '.ytp-videowall-still';

  var TITLE_SELECTORS = [
    '#video-title',
    '#video-title-link',
    'a.yt-lockup-metadata-view-model-wiz__title',
    'a.yt-lockup-metadata-view-model__title',
    '.yt-lockup-metadata-view-model-wiz__title span',
    '.yt-lockup-metadata-view-model__title span',
    '.shortsLockupViewModelHostMetadataTitle span',
    '.shortsLockupViewModelHostMetadataTitle',
    '.ytp-videowall-still-info-title',
    'h3 a',
    'h3 span',
    'h3'
  ];

  var CHANNEL_SELECTORS = [
    'ytd-channel-name #text',
    'ytd-channel-name a',
    '#channel-name #text',
    '#channel-name a',
    '.yt-content-metadata-view-model-wiz__metadata-row a',
    '.yt-content-metadata-view-model__metadata-row a',
    '.yt-content-metadata-view-model-wiz__metadata-row',
    '.yt-content-metadata-view-model__metadata-row',
    '.ytp-videowall-still-info-author'
  ];

  var DESCRIPTION_SELECTORS = [
    '.metadata-snippet-text',
    '#description-text',
    'yt-formatted-string.metadata-snippet-text'
  ];

  var AD_CONTAINER_SELECTOR = [
    'ytd-ad-slot-renderer',
    'ytd-in-feed-ad-layout-renderer',
    'ytd-promoted-sparkles-web-renderer',
    'ytd-promoted-sparkles-text-search-renderer',
    'ytd-display-ad-renderer',
    'ytd-companion-slot-renderer',
    'ytd-action-companion-ad-renderer',
    'ytd-banner-promo-renderer',
    'ytd-statement-banner-renderer',
    'ytd-mealbar-promo-renderer',
    'ytd-brand-video-shelf-renderer',
    'ytd-primetime-promo-renderer',
    '#masthead-ad',
    '#player-ads',
    '.ytp-ad-overlay-container',
    '.ytp-ad-text-overlay',
    '.ytp-ad-image-overlay'
  ].join(', ');

  var SKIP_BUTTON_SELECTORS = [
    '.ytp-skip-ad-button',
    '.ytp-ad-skip-button',
    '.ytp-ad-skip-button-modern',
    'button.ytp-ad-skip-button-modern',
    '.ytp-ad-skip-button-container button'
  ];

  var OVERLAY_CLOSE_SELECTORS = [
    '.ytp-ad-overlay-close-button',
    '.ytp-ad-overlay-close-container button'
  ];

  var statusState = BOOT.status;
  var lastFilterJSON = JSON.stringify((statusState && statusState.filter) || {});
  var compiled = null;
  var lastStats = { shown: 0, hidden: 0, adsBlocked: 0 };
  var rafId = null;
  var scanTimer = null;
  var observer = null;

  var inAdSession = false;
  var savedMuted = false;
  var savedPlaybackRate = 1;
  var adsSkipped = 0;
  var cosmeticAdsBlocked = 0;
  var seenAdElements = new WeakSet();

  function escapeRegExp(str) {
    return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }

  function buildKeywordRegex(rawKeyword) {
    var cleaned = String(rawKeyword || '').trim().toLowerCase();
    if (!cleaned) return null;
    var parts = cleaned.split(/\s+/).map(escapeRegExp);
    var body = parts.join('[\\s\\-_]+');
    var endsAlphaNum = /[a-z0-9]$/.test(cleaned);
    var leftBoundary = '(?:^|[^a-z0-9_])';
    var rightBoundary = endsAlphaNum ? '(?=$|[^a-z0-9_])' : '(?=$|[^a-z_])';
    try { return new RegExp(leftBoundary + body + rightBoundary, 'i'); } catch (_) { return null; }
  }

  function normalizeText(v) {
    return String(v || '').replace(/https?:\/\/\S+/gi, ' ').replace(/\s+/g, ' ').trim();
  }

  function normalizeChannelName(name) {
    return normalizeText(name).replace(/^@/, '').toLowerCase();
  }

  function compileMatcher(filter) {
    var disabled = {};
    (filter.disabledBuiltinTopics || []).forEach(function (id) { disabled[id] = true; });
    var customMatchers = [];
    (filter.customTopics || []).forEach(function (t) {
      if (!t || t.enabled === false) return;
      var label = normalizeText(t.label);
      var re = buildKeywordRegex(label);
      if (re) customMatchers.push({ label: label, regex: re });
    });
    var builtinMatchers = [];
    (BOOT.builtinTopics || []).forEach(function (bt) {
      if (disabled[bt.id]) return;
      var kws = [];
      (bt.keywords || []).forEach(function (kw) {
        var re = buildKeywordRegex(kw);
        if (re) kws.push({ keyword: kw, regex: re });
      });
      if (kws.length) builtinMatchers.push({ id: bt.id, name: bt.name, keywords: kws });
    });
    var trustedChannels = [];
    (filter.trustedChannels || []).forEach(function (ch) {
      if (!ch || ch.enabled === false) return;
      var norm = normalizeChannelName(ch.name);
      if (norm) trustedChannels.push({ name: ch.name, normalized: norm });
    });
    var noiseMatchers = [];
    if (filter.excludeGamingNoise !== false) {
      (BOOT.noiseKeywords || []).forEach(function (kw) {
        var re = buildKeywordRegex(kw);
        if (re) noiseMatchers.push({ keyword: kw, regex: re });
      });
    }
    return {
      filter: filter,
      customMatchers: customMatchers,
      builtinMatchers: builtinMatchers,
      trustedChannels: trustedChannels,
      noiseMatchers: noiseMatchers
    };
  }

  function evaluateVideo(video, ignoreMode) {
    if (!ignoreMode && !statusState.filteringActive) {
      return { allow: true, reason: 'free_mode' };
    }
    var f = (statusState && statusState.filter) || {};
    if (video && video.isShort && f.hideShorts) {
      return { allow: false, reason: 'shorts_hidden' };
    }
    var title = normalizeText(video && video.title);
    var channel = normalizeText(video && video.channel);
    var description = normalizeText(video && video.description);
    if (!title && !channel && !description) {
      return { allow: true, reason: 'pending_metadata' };
    }
    var combined = [title, channel, description].filter(Boolean).join(' | ');
    var normCh = normalizeChannelName(channel);

    if (normCh) {
      for (var i = 0; i < compiled.trustedChannels.length; i++) {
        if (normCh === compiled.trustedChannels[i].normalized) {
          return { allow: true, reason: 'trusted_channel', matchedBy: compiled.trustedChannels[i].name };
        }
      }
    }
    for (var i = 0; i < compiled.customMatchers.length; i++) {
      if (compiled.customMatchers[i].regex.test(combined)) {
        return { allow: true, reason: 'custom_topic', matchedBy: compiled.customMatchers[i].label };
      }
    }
    for (var i = 0; i < compiled.noiseMatchers.length; i++) {
      if (compiled.noiseMatchers[i].regex.test(combined)) {
        return { allow: false, reason: 'noise_excluded' };
      }
    }
    for (var i = 0; i < compiled.builtinMatchers.length; i++) {
      var kws = compiled.builtinMatchers[i].keywords;
      for (var j = 0; j < kws.length; j++) {
        if (kws[j].regex.test(combined)) {
          return { allow: true, reason: 'builtin_topic', matchedBy: compiled.builtinMatchers[i].name };
        }
      }
    }
    return { allow: false, reason: 'not_programming' };
  }

  function readElementText(el) {
    if (!el) return '';
    var text = (el.textContent || '').replace(/\s+/g, ' ').trim();
    if (text) return text;
    if (typeof el.getAttribute === 'function') {
      var t = (el.getAttribute('title') || '').replace(/\s+/g, ' ').trim();
      if (t) return t;
      var a = (el.getAttribute('aria-label') || '').replace(/\s+/g, ' ').trim();
      if (a) return a;
    }
    return '';
  }

  function queryFirstText(rootEl, selectors) {
    if (!rootEl || typeof rootEl.querySelector !== 'function') return '';
    for (var i = 0; i < selectors.length; i++) {
      var node = rootEl.querySelector(selectors[i]);
      if (node) {
        var txt = readElementText(node);
        if (txt) return txt;
      }
    }
    return '';
  }

  function isShortElement(cardEl) {
    var tag = String(cardEl.tagName || '').toLowerCase();
    if (tag === 'ytm-shorts-lockup-view-model' || tag === 'ytm-shorts-lockup-view-model-v2' || tag === 'ytd-reel-item-renderer') return true;
    return Boolean(cardEl.querySelector('ytm-shorts-lockup-view-model, ytm-shorts-lockup-view-model-v2, a[href*="/shorts/"]'));
  }

  function extractVideoInfo(cardEl) {
    var isShort = isShortElement(cardEl);
    var title = queryFirstText(cardEl, TITLE_SELECTORS);
    if (!title) {
      var link = cardEl.querySelector('a[title], a[aria-label]');
      if (link) title = readElementText(link);
    }
    return {
      title: title,
      channel: queryFirstText(cardEl, CHANNEL_SELECTORS),
      description: queryFirstText(cardEl, DESCRIPTION_SELECTORS),
      isShort: isShort
    };
  }

  function isNestedInsideOuterCard(el) {
    return Boolean(el && el.parentElement && el.parentElement.closest && el.parentElement.closest(OUTER_CARD_SELECTOR));
  }

  function isAdCard(el) {
    return Boolean(el && el.querySelector && el.querySelector('ytd-ad-slot-renderer, ytd-in-feed-ad-layout-renderer'));
  }

  function applyDocumentClasses() {
    var cl = document.documentElement && document.documentElement.classList;
    if (!cl) return;
    var active = Boolean(statusState.filteringActive);
    var f = statusState.filter || {};
    cl.toggle('dfos-active', active);
    cl.toggle('dfos-hide-shorts', active && Boolean(f.hideShorts));
    cl.toggle('dfos-hide-comments', active && Boolean(f.hideComments));
    cl.toggle('dfos-block-ads', Boolean(f.blockAds));
  }

  function updateShortsShelves(active, hideShorts) {
    var shouldHide = active && hideShorts;
    var sections = document.querySelectorAll('ytd-rich-section-renderer, grid-shelf-view-model, ytd-reel-shelf-renderer');
    for (var i = 0; i < sections.length; i++) {
      var sec = sections[i];
      var tag = String(sec.tagName || '').toLowerCase();
      var hasShorts = tag === 'ytd-reel-shelf-renderer' || Boolean(sec.querySelector('ytd-rich-shelf-renderer[is-shorts], ytm-shorts-lockup-view-model, ytm-shorts-lockup-view-model-v2, a[href*="/shorts/"]'));
      if (hasShorts && shouldHide) {
        if (sec.getAttribute('data-dfos-hidden') !== 'true') {
          sec.setAttribute('data-dfos-hidden', 'true');
          sec.setAttribute('data-dfos-reason', 'shorts_shelf');
        }
      } else if (sec.getAttribute('data-dfos-reason') === 'shorts_shelf') {
        sec.removeAttribute('data-dfos-hidden');
        sec.removeAttribute('data-dfos-reason');
      }
    }
  }

  function cleanupEmptyContainers(active) {
    var rows = document.querySelectorAll('ytd-rich-grid-row');
    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      if (!active) {
        if (row.hasAttribute('data-dfos-empty-row')) row.removeAttribute('data-dfos-empty-row');
        continue;
      }
      var items = Array.from(row.querySelectorAll('ytd-rich-item-renderer'));
      var empty = items.length > 0 && items.every(function (el) { return el.getAttribute('data-dfos-hidden') === 'true'; });
      if (empty) {
        if (row.getAttribute('data-dfos-empty-row') !== 'true') row.setAttribute('data-dfos-empty-row', 'true');
      } else if (row.hasAttribute('data-dfos-empty-row')) {
        row.removeAttribute('data-dfos-empty-row');
      }
    }

    var shelves = document.querySelectorAll('ytd-shelf-renderer, ytd-rich-section-renderer');
    for (var j = 0; j < shelves.length; j++) {
      var shelf = shelves[j];
      if (shelf.getAttribute('data-dfos-reason') === 'shorts_shelf') continue;
      if (!active) {
        if (shelf.hasAttribute('data-dfos-empty-shelf')) shelf.removeAttribute('data-dfos-empty-shelf');
        continue;
      }
      var sItems = Array.from(shelf.querySelectorAll(OUTER_CARD_SELECTOR)).filter(function (el) {
        return !isNestedInsideOuterCard(el) && !isAdCard(el);
      });
      var sEmpty = sItems.length > 0 && sItems.every(function (el) { return el.getAttribute('data-dfos-hidden') === 'true'; });
      if (sEmpty) {
        if (shelf.getAttribute('data-dfos-empty-shelf') !== 'true') shelf.setAttribute('data-dfos-empty-shelf', 'true');
      } else if (shelf.hasAttribute('data-dfos-empty-shelf')) {
        shelf.removeAttribute('data-dfos-empty-shelf');
      }
    }
  }

  function hideCosmeticAds(enabled) {
    if (!enabled) {
      document.querySelectorAll('[data-dfos-ad-hidden="true"]').forEach(function (el) {
        el.removeAttribute('data-dfos-ad-hidden');
      });
      return;
    }
    var nodes = document.querySelectorAll(AD_CONTAINER_SELECTOR);
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      var target = (node.closest && node.closest('ytd-rich-item-renderer')) || node;
      if (target.getAttribute('data-dfos-ad-hidden') !== 'true') {
        target.setAttribute('data-dfos-ad-hidden', 'true');
      }
      if (!seenAdElements.has(target)) {
        seenAdElements.add(target);
        cosmeticAdsBlocked++;
      }
    }
  }

  function clickFirstMatching(rootEl, selectors) {
    for (var i = 0; i < selectors.length; i++) {
      var btn = rootEl.querySelector(selectors[i]);
      if (btn && typeof btn.click === 'function') {
        btn.click();
        return true;
      }
    }
    return false;
  }

  function handlePlayerAd(enabled) {
    var player = document.querySelector('#movie_player') || document.querySelector('.html5-video-player');
    var video = (player && player.querySelector('video')) || document.querySelector('video.html5-main-video');
    if (!enabled || !player || !player.classList) {
      if (inAdSession && video) {
        inAdSession = false;
        try { video.muted = savedMuted; video.playbackRate = savedPlaybackRate || 1; } catch (_) {}
      }
      return;
    }
    var isAd = player.classList.contains('ad-showing') || player.classList.contains('ad-interrupting');
    if (!isAd) {
      if (inAdSession && video) {
        inAdSession = false;
        try { video.muted = savedMuted; video.playbackRate = savedPlaybackRate || 1; } catch (_) {}
      }
      clickFirstMatching(player, OVERLAY_CLOSE_SELECTORS);
      return;
    }
    if (!inAdSession) {
      inAdSession = true;
      savedMuted = video ? Boolean(video.muted) : false;
      savedPlaybackRate = (video && video.playbackRate > 0) ? video.playbackRate : 1;
      adsSkipped++;
    }
    clickFirstMatching(player, SKIP_BUTTON_SELECTORS);
    if (video) {
      try {
        video.muted = true;
        if (Number.isFinite(video.duration) && video.duration > 0) video.currentTime = video.duration;
        else video.playbackRate = 16;
      } catch (_) {}
    }
    clickFirstMatching(player, OVERLAY_CLOSE_SELECTORS);
  }

  function runScan(forceReeval) {
    rafId = null;
    scanTimer = null;
    if (!document.documentElement) return;
    applyDocumentClasses();

    var f = statusState.filter || {};
    var active = Boolean(statusState.filteringActive);
    updateShortsShelves(active, Boolean(f.hideShorts));
    hideCosmeticAds(Boolean(f.blockAds));
    handlePlayerAd(Boolean(f.blockAds));

    var selector = (active && f.hideEndscreen) ? (OUTER_CARD_SELECTOR + ', ' + ENDSCREEN_SELECTOR) : OUTER_CARD_SELECTOR;
    var rawList = document.querySelectorAll(selector);
    var shown = 0, hidden = 0;

    for (var i = 0; i < rawList.length; i++) {
      var card = rawList[i];
      if (isNestedInsideOuterCard(card) || isAdCard(card)) continue;

      if (!active) {
        if (card.hasAttribute('data-dfos-hidden')) {
          card.removeAttribute('data-dfos-hidden');
          card.removeAttribute('data-dfos-reason');
        }
        shown++;
        continue;
      }

      var info = extractVideoInfo(card);
      var sig = info.title + '|' + info.channel + '|' + (info.isShort ? '1' : '0');

      if (!forceReeval && card.__dfosSig === sig && card.hasAttribute('data-dfos-reason') && card.getAttribute('data-dfos-reason') !== 'pending_metadata') {
        if (card.getAttribute('data-dfos-hidden') === 'true') hidden++;
        else shown++;
        continue;
      }

      var decision = evaluateVideo(info, false);
      if (decision.reason === 'pending_metadata') {
        if (card.hasAttribute('data-dfos-hidden')) card.removeAttribute('data-dfos-hidden');
        card.setAttribute('data-dfos-reason', 'pending_metadata');
      } else if (decision.allow) {
        card.__dfosSig = sig;
        if (card.hasAttribute('data-dfos-hidden')) card.removeAttribute('data-dfos-hidden');
        card.setAttribute('data-dfos-reason', decision.reason);
        shown++;
      } else {
        card.__dfosSig = sig;
        if (card.getAttribute('data-dfos-hidden') !== 'true') card.setAttribute('data-dfos-hidden', 'true');
        card.setAttribute('data-dfos-reason', decision.reason);
        hidden++;
      }
    }

    if (!active || !f.hideEndscreen) {
      document.querySelectorAll(ENDSCREEN_SELECTOR).forEach(function (tile) {
        if (tile.hasAttribute('data-dfos-hidden')) tile.removeAttribute('data-dfos-hidden');
      });
    }

    cleanupEmptyContainers(active);
    lastStats = { shown: shown, hidden: hidden, adsBlocked: cosmeticAdsBlocked + adsSkipped };
    renderStatusPill();
  }

  function scheduleScan(fast) {
    if (fast) {
      if (rafId !== null) return;
      rafId = requestAnimationFrame(function () { runScan(false); });
      return;
    }
    if (scanTimer !== null) return;
    scanTimer = setTimeout(function () {
      scanTimer = null;
      if (rafId === null) {
        rafId = requestAnimationFrame(function () { runScan(false); });
      }
    }, 80);
  }

  function formatDuration(sec) {
    sec = Math.max(0, Math.floor(sec || 0));
    var h = Math.floor(sec / 3600);
    var m = Math.floor((sec % 3600) / 60);
    var s = sec % 60;
    if (h > 0) return h + 'h ' + String(m).padStart(2, '0') + 'm';
    return m + 'm ' + String(s).padStart(2, '0') + 's';
  }

  function detectCurrentPageState() {
    var p = window.location.pathname || '/';
    var video = document.querySelector('video.html5-main-video') || document.querySelector('video');
    var playing = Boolean(video && !video.paused && !video.ended && video.readyState >= 2);

    if (p.indexOf('/shorts') === 0) {
      if (playing || !document.hidden) return { active: true, nonDev: true, isWatch: false, isShort: true };
      return { active: false, nonDev: false, isWatch: false, isShort: true };
    }
    if (p === '/watch') {
      // Multi-screen & multi-tab tracking: count ANY playing non-CS video even if tab is on a secondary monitor or backgrounded!
      if (!playing) {
        return { active: !document.hidden, nonDev: false, isWatch: true, isShort: false };
      }
      var titleEl = document.querySelector('ytd-watch-metadata h1 yt-formatted-string, h1.ytd-watch-metadata, #title h1');
      var chEl = document.querySelector('ytd-watch-metadata ytd-channel-name a, #owner ytd-channel-name a');
      var title = readElementText(titleEl) || document.title.replace(/\s*-\s*YouTube$/i, '');
      var channel = readElementText(chEl);
      var dec = evaluateVideo({ title: title, channel: channel, description: '', isShort: false }, true);
      return { active: true, nonDev: !dec.allow, isWatch: true, isShort: false, title: title };
    }
    if (document.hidden) return { active: false, nonDev: false, isWatch: false, isShort: false };
    return { active: true, nonDev: false, isWatch: false, isShort: false };
  }

  function removeStopOverlay() {
    var existing = document.getElementById('dfos-stop-overlay');
    if (existing) existing.remove();
    if (stoppedVideoByOverlay) {
      stoppedVideoByOverlay = false;
      var videos = document.querySelectorAll('video');
      for (var i = 0; i < videos.length; i++) {
        try { videos[i].muted = false; } catch (_) {}
      }
    }
  }

  function showStopOverlay(titleText) {
    if (!document.body) return;
    var overlay = document.getElementById('dfos-stop-overlay');
    var cd = statusState.cooldownRemainingSeconds || 0;
    var rem = statusState.remainingSeconds || 0;
    var locked = Boolean(statusState.commitmentLocked);

    var heading = cd > 0 ? 'Free Mode Interval Ended' : 'Daily Non-Dev Allowance Ended';
    var subtitle = 'DevFocus OS paused this non-CS video immediately to keep you focused. Programming & CS videos remain unrestricted.';
    if (titleText) subtitle = '"' + titleText + '" was stopped. Programming & CS videos remain unrestricted.';

    var timerText = '';
    if (cd > 0) {
      timerText = 'Next Free Mode interval unlocks in ' + formatDuration(cd) + ' (4h cooldown)';
    } else if (rem <= 0) {
      timerText = locked
        ? ('Commitment Lock active until ' + (statusState.commitmentLockedUntil || 'expiry') + ' — resets at midnight')
        : 'Daily 2-hour non-dev allowance exhausted — resets at midnight';
    } else {
      timerText = 'DevFocus strict mode active · Daily remaining: ' + formatDuration(rem);
    }

    if (!overlay) {
      overlay = document.createElement('div');
      overlay.id = 'dfos-stop-overlay';
      var card = document.createElement('div');
      card.id = 'dfos-stop-card';

      var badge = document.createElement('div');
      badge.className = 'df-badge';
      badge.textContent = '● DevFocus OS · Playback Stopped';

      var h2 = document.createElement('h2');
      h2.className = 'df-stop-h2';

      var p = document.createElement('p');
      p.className = 'df-stop-p';

      var tbox = document.createElement('div');
      tbox.className = 'df-timer-box';

      var actions = document.createElement('div');
      actions.className = 'df-actions';

      var homeBtn = document.createElement('button');
      homeBtn.type = 'button';
      homeBtn.className = 'df-primary';
      homeBtn.textContent = 'Back to Dev YouTube';
      homeBtn.addEventListener('click', function () { window.location.href = 'https://www.youtube.com/'; });
      actions.appendChild(homeBtn);

      if (!locked && rem <= 0 && cd <= 0) {
        var unlockBtn = document.createElement('button');
        unlockBtn.type = 'button';
        unlockBtn.textContent = 'Unlock Extra Time';
        unlockBtn.addEventListener('click', function () { openUnlockModal(); });
        actions.appendChild(unlockBtn);
      }

      card.appendChild(badge);
      card.appendChild(h2);
      card.appendChild(p);
      card.appendChild(tbox);
      card.appendChild(actions);
      overlay.appendChild(card);
      document.body.appendChild(overlay);
    }

    var h2El = overlay.querySelector('.df-stop-h2');
    var pEl = overlay.querySelector('.df-stop-p');
    var tEl = overlay.querySelector('.df-timer-box');
    if (h2El && h2El.textContent !== heading) h2El.textContent = heading;
    if (pEl && pEl.textContent !== subtitle) pEl.textContent = subtitle;
    if (tEl && tEl.textContent !== timerText) tEl.textContent = timerText;
  }

  // Immediately stop any playing non-CS video the moment interval/daily limit ends (CS videos stay uninterrupted)
  function enforceActiveVideoStop() {
    if (!statusState || !statusState.filteringActive) {
      removeStopOverlay();
      return;
    }
    var p = window.location.pathname || '/';
    var f = statusState.filter || {};
    var shouldBlockPage = false;
    var vidTitle = '';

    if (p.indexOf('/shorts') === 0 && f.hideShorts) {
      shouldBlockPage = true;
      vidTitle = 'YouTube Shorts';
    } else if (p === '/watch') {
      var titleEl = document.querySelector('ytd-watch-metadata h1 yt-formatted-string, h1.ytd-watch-metadata, #title h1');
      var chEl = document.querySelector('ytd-watch-metadata ytd-channel-name a, #owner ytd-channel-name a');
      var title = readElementText(titleEl) || document.title.replace(/\s*-\s*YouTube$/i, '');
      var channel = readElementText(chEl);
      if (title || channel) {
        var dec = evaluateVideo({ title: title, channel: channel, description: '', isShort: false }, true);
        if (!dec.allow && dec.reason !== 'pending_metadata') {
          shouldBlockPage = true;
          vidTitle = title;
        }
      }
    }

    if (!shouldBlockPage) {
      removeStopOverlay();
      return;
    }

    var videos = document.querySelectorAll('video');
    for (var i = 0; i < videos.length; i++) {
      var v = videos[i];
      try {
        if (!v.paused) v.pause();
        v.muted = true;
      } catch (_) {}
    }
    stoppedVideoByOverlay = true;
    showStopOverlay(vidTitle);
  }

  function isPillHidden() {
    try { return localStorage.getItem(PILL_HIDDEN_KEY) === '1'; } catch (_) { return false; }
  }

  function setPillHidden(hidden) {
    try { localStorage.setItem(PILL_HIDDEN_KEY, hidden ? '1' : '0'); } catch (_) {}
  }

  function applySavedPillPosition(pill) {
    if (!pill) return;
    try {
      var raw = localStorage.getItem(PILL_POS_KEY);
      if (!raw) return;
      var pos = JSON.parse(raw);
      if (typeof pos.left === 'number' && typeof pos.top === 'number') {
        var rect = pill.getBoundingClientRect();
        var w = rect.width || 280;
        var h = rect.height || 36;
        var maxL = Math.max(8, window.innerWidth - w - 8);
        var maxT = Math.max(8, window.innerHeight - h - 8);
        pill.style.left = Math.max(8, Math.min(pos.left, maxL)) + 'px';
        pill.style.top = Math.max(8, Math.min(pos.top, maxT)) + 'px';
        pill.style.right = 'auto';
        pill.style.bottom = 'auto';
      }
    } catch (_) {}
  }

  function installPillDrag(pill) {
    if (pillDragInstalled || !pill) return;
    pillDragInstalled = true;
    var dragging = false;
    var offsetX = 0;
    var offsetY = 0;

    pill.addEventListener('pointerdown', function (e) {
      if (e.button !== 0) return;
      if (e.target && e.target.closest && e.target.closest('button')) return;
      var rect = pill.getBoundingClientRect();
      dragging = true;
      offsetX = e.clientX - rect.left;
      offsetY = e.clientY - rect.top;
      pill.style.left = rect.left + 'px';
      pill.style.top = rect.top + 'px';
      pill.style.right = 'auto';
      pill.style.bottom = 'auto';
      pill.classList.add('dfos-dragging');
      try { pill.setPointerCapture(e.pointerId); } catch (_) {}
    });

    pill.addEventListener('pointermove', function (e) {
      if (!dragging) return;
      var rect = pill.getBoundingClientRect();
      var maxL = Math.max(8, window.innerWidth - rect.width - 8);
      var maxT = Math.max(8, window.innerHeight - rect.height - 8);
      var nextL = Math.max(8, Math.min(e.clientX - offsetX, maxL));
      var nextT = Math.max(8, Math.min(e.clientY - offsetY, maxT));
      pill.style.left = nextL + 'px';
      pill.style.top = nextT + 'px';
    });

    function endDrag(e) {
      if (!dragging) return;
      dragging = false;
      pill.classList.remove('dfos-dragging');
      try { pill.releasePointerCapture(e.pointerId); } catch (_) {}
      var rect = pill.getBoundingClientRect();
      try { localStorage.setItem(PILL_POS_KEY, JSON.stringify({ left: Math.round(rect.left), top: Math.round(rect.top) })); } catch (_) {}
    }

    pill.addEventListener('pointerup', endDrag);
    pill.addEventListener('pointercancel', endDrag);
    window.addEventListener('resize', function () { applySavedPillPosition(pill); });
  }

  function openUnlockModal() {
    if (document.getElementById('dfos-modal-backdrop')) return;
    var backdrop = document.createElement('div');
    backdrop.id = 'dfos-modal-backdrop';
    var box = document.createElement('div');
    box.id = 'dfos-modal';
    var h3 = document.createElement('h3');
    h3.textContent = 'Unlock Extra Non-Dev Time';
    var p = document.createElement('p');
    p.textContent = 'Your 2-hour daily allowance for other topics is used up. Enter your Master Password to grant extra time.';
    var pwd = document.createElement('input');
    pwd.type = 'password';
    pwd.placeholder = 'Master Password';
    var mins = document.createElement('select');
    [15, 30, 60, 120].forEach(function (m) {
      var opt = document.createElement('option');
      opt.value = String(m);
      opt.textContent = '+' + m + ' minutes';
      if (m === 30) opt.selected = true;
      mins.appendChild(opt);
    });
    var err = document.createElement('div');
    err.className = 'df-err';
    var row = document.createElement('div');
    row.className = 'df-row';
    var cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.textContent = 'Cancel';
    cancelBtn.addEventListener('click', function () { backdrop.remove(); });
    var unlockBtn = document.createElement('button');
    unlockBtn.type = 'button';
    unlockBtn.className = 'df-primary';
    unlockBtn.textContent = 'Unlock';
    unlockBtn.addEventListener('click', function () {
      err.textContent = '';
      fetch(API_BASE + '/unlock', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
        body: JSON.stringify({ password: pwd.value, minutes: Number(mins.value), startNow: true })
      }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
        .then(function (res) {
          if (!res.ok) { err.textContent = (res.d && res.d.error) || 'Unlock failed'; return; }
          backdrop.remove();
          statusState = res.d;
          runScan(true);
          if (window.location.pathname === '/watch') window.location.reload();
        }).catch(function () { err.textContent = 'Connection error'; });
    });
    row.appendChild(cancelBtn);
    row.appendChild(unlockBtn);
    box.appendChild(h3); box.appendChild(p); box.appendChild(pwd); box.appendChild(mins); box.appendChild(err); box.appendChild(row);
    backdrop.appendChild(box);
    document.body.appendChild(backdrop);
    pwd.focus();
  }

  function renderStatusPill() {
    if (!document.body) return;
    var pill = document.getElementById('dfos-status-pill');
    var restore = document.getElementById('dfos-pill-restore');

    if (statusState.filter && statusState.filter.showStatusPill === false) {
      if (pill) pill.remove();
      if (restore) restore.remove();
      pillDragInstalled = false;
      return;
    }

    if (isPillHidden()) {
      if (pill) { pill.remove(); pillDragInstalled = false; }
      if (!restore) {
        restore = document.createElement('button');
        restore.id = 'dfos-pill-restore';
        restore.type = 'button';
        restore.title = 'Show DevFocus OS floating pill';
        restore.textContent = '🛡';
        restore.addEventListener('click', function () {
          setPillHidden(false);
          restore.remove();
          renderStatusPill();
        });
        document.body.appendChild(restore);
      }
      return;
    }

    if (restore) restore.remove();

    if (!pill) {
      pill = document.createElement('div');
      pill.id = 'dfos-status-pill';
      pill.setAttribute('role', 'status');
      pill.title = 'Drag to reposition';

      var grip = document.createElement('span'); grip.className = 'dfos-grip'; grip.textContent = '⋮⋮';
      var dot = document.createElement('span'); dot.className = 'dfos-dot';
      var text = document.createElement('span'); text.className = 'dfos-text';
      var btn = document.createElement('button'); btn.type = 'button'; btn.className = 'dfos-btn dfos-action';
      btn.addEventListener('click', function () {
        if (!statusState.filteringActive) {
          fetch(API_BASE + '/free/stop', { method: 'POST', headers: { 'X-DevFocus-Client': '1' } })
            .then(function (r) { return r.json(); })
            .then(function (s) { statusState = s; enforceActiveVideoStop(); runScan(true); scheduleNextSync(); });
        } else if ((statusState.cooldownRemainingSeconds || 0) > 0) {
          return;
        } else if (statusState.remainingSeconds > 0) {
          fetch(API_BASE + '/free/start', { method: 'POST', headers: { 'X-DevFocus-Client': '1' } })
            .then(function (r) { return r.json(); })
            .then(function (s) { if (!s.error) { statusState = s; enforceActiveVideoStop(); runScan(true); scheduleNextSync(); } });
        } else if (!statusState.commitmentLocked) {
          openUnlockModal();
        }
      });
      var settingsBtn = document.createElement('button');
      settingsBtn.type = 'button';
      settingsBtn.className = 'dfos-btn';
      settingsBtn.textContent = 'Settings';
      settingsBtn.addEventListener('click', function () { window.open('/__devfocus__/', '_blank', 'noopener'); });

      var hideBtn = document.createElement('button');
      hideBtn.type = 'button';
      hideBtn.className = 'dfos-hide-btn';
      hideBtn.title = 'Hide floating pill';
      hideBtn.textContent = '×';
      hideBtn.addEventListener('click', function () {
        setPillHidden(true);
        renderStatusPill();
      });

      pill.appendChild(grip);
      pill.appendChild(dot);
      pill.appendChild(text);
      pill.appendChild(btn);
      pill.appendChild(settingsBtn);
      pill.appendChild(hideBtn);
      document.body.appendChild(pill);
      applySavedPillPosition(pill);
      installPillDrag(pill);
    }

    var isFree = !statusState.filteringActive;
    var cd = statusState.cooldownRemainingSeconds || 0;
    var intRem = typeof statusState.intervalRemainingSeconds === 'number' ? statusState.intervalRemainingSeconds : statusState.remainingSeconds;
    pill.classList.toggle('dfos-paused', isFree);
    pill.classList.toggle('dfos-cooldown', !isFree && cd > 0);
    var textEl = pill.querySelector('.dfos-text');
    var btnEl = pill.querySelector('.dfos-action');

    var nextText = '';
    var nextBtn = '';
    var btnDisabled = false;
    if (isFree) {
      var tabsNote = (statusState.activeNonDevTabs && statusState.activeNonDevTabs > 1) ? (' · ' + statusState.activeNonDevTabs + ' screens') : '';
      nextText = 'Free' + (statusState.timerTicking ? '' : ' (Paused)') + ' · Int: ' + formatDuration(intRem) + ' · Day: ' + formatDuration(statusState.remainingSeconds) + tabsNote;
      nextBtn = 'Resume';
    } else if (cd > 0) {
      nextText = 'DevFocus · Cooldown: ' + formatDuration(cd) + ' · ' + lastStats.hidden + ' hidden';
      nextBtn = 'Cooldown';
      btnDisabled = true;
    } else {
      var adsPart = (statusState.filter && statusState.filter.blockAds) ? (' · ' + lastStats.adsBlocked + ' ads') : '';
      nextText = 'DevFocus · ' + lastStats.hidden + ' hidden · ' + lastStats.shown + ' dev' + adsPart + ' · Free: ' + formatDuration(statusState.remainingSeconds);
      if (statusState.remainingSeconds > 0) {
        nextBtn = 'Free Mode';
      } else if (statusState.commitmentLocked) {
        nextBtn = 'Locked 🔒';
        btnDisabled = true;
      } else {
        nextBtn = 'Unlock 🔒';
      }
    }
    if (textEl.textContent !== nextText) textEl.textContent = nextText;
    if (btnEl.textContent !== nextBtn) btnEl.textContent = nextBtn;
    btnEl.disabled = btnDisabled;
  }

  var syncTimer = null;
  var adCheckTimer = null;
  var playerObserver = null;
  var observedPlayerEl = null;

  function scheduleNextSync() {
    if (syncTimer) clearTimeout(syncTimer);
    // Adaptive status sync: 2.5s in Free Mode (live multi-screen tracking & instant stop),
    // 12s in strict DevFocus when visible, and paused completely when hidden in strict mode!
    var delay = !statusState.filteringActive ? 2500 : 12000;
    syncTimer = setTimeout(function () {
      syncTimer = null;
      if (document.hidden && statusState.filteringActive) {
        scheduleNextSync();
        return;
      }
      syncStatus();
    }, delay);
  }

  function syncStatus() {
    var ps = detectCurrentPageState();
    var reqPromise = !statusState.filteringActive
      ? fetch(API_BASE + '/heartbeat', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
          body: JSON.stringify({ tabId: TAB_ID, active: ps.active, nonDev: ps.nonDev })
        })
      : fetch(API_BASE + '/status');
    reqPromise
      .then(function (r) { return r.json(); })
      .then(function (s) {
        if (!s || typeof s.filteringActive === 'undefined') return;
        var modeChanged = s.filteringActive !== statusState.filteringActive;
        var nextFJ = JSON.stringify(s.filter || {});
        var filterChanged = nextFJ !== lastFilterJSON;
        statusState = s;
        if (filterChanged) {
          lastFilterJSON = nextFJ;
          compiled = compileMatcher(s.filter || {});
        }
        enforceActiveVideoStop();
        if (modeChanged || filterChanged) {
          runScan(true);
        } else {
          renderStatusPill();
        }
      })
      .catch(function () {})
      .then(function () { scheduleNextSync(); });
  }

  // Event-driven player ad observer: ZERO continuous 500ms polling when no ad is playing!
  function ensurePlayerAdObserver() {
    var player = document.querySelector('#movie_player') || document.querySelector('.html5-video-player');
    if (!player || player === observedPlayerEl) return;
    if (playerObserver) playerObserver.disconnect();
    observedPlayerEl = player;
    playerObserver = new MutationObserver(function () {
      if (!statusState.filter || !statusState.filter.blockAds) return;
      var isAd = player.classList.contains('ad-showing') || player.classList.contains('ad-interrupting');
      handlePlayerAd(true);
      if (isAd && !adCheckTimer) {
        adCheckTimer = setInterval(function () {
          var stillAd = player.classList.contains('ad-showing') || player.classList.contains('ad-interrupting');
          handlePlayerAd(Boolean(statusState.filter && statusState.filter.blockAds));
          if (!stillAd) {
            clearInterval(adCheckTimer);
            adCheckTimer = null;
          }
        }, 350);
      }
    });
    playerObserver.observe(player, { attributes: true, attributeFilter: ['class'] });
  }

  function startObserver() {
    if (observer || !document.body) return;
    observer = new MutationObserver(function (mutations) {
      for (var i = 0; i < mutations.length; i++) {
        var m = mutations[i];
        var t = m.target;
        if (!t) continue;
        if (t.id && (t.id === 'dfos-status-pill' || t.id === 'dfos-pill-restore' || t.id === 'dfos-stop-overlay' || t.id === 'dfos-modal-backdrop' || t.id === 'devfocus-status-pill' || t.id === 'movie_player')) continue;
        if (t.closest && (t.closest('#dfos-status-pill') || t.closest('#dfos-pill-restore') || t.closest('#dfos-stop-overlay') || t.closest('#dfos-modal-backdrop') || t.closest('#devfocus-status-pill') || t.closest('#movie_player') || t.closest('ytd-video-preview'))) continue;
        if (m.type === 'childList' && m.addedNodes.length > 0) {
          scheduleScan(true);
          return;
        }
        if (m.type === 'characterData') {
          scheduleScan(false);
          return;
        }
      }
    });
    observer.observe(document.body, { childList: true, subtree: true, characterData: true });
  }

  function init() {
    if (navigator.serviceWorker && typeof navigator.serviceWorker.getRegistrations === 'function') {
      navigator.serviceWorker.getRegistrations().then(function (regs) {
        regs.forEach(function (r) { r.unregister().catch(function () {}); });
      }).catch(function () {});
    }

    compiled = compileMatcher((statusState && statusState.filter) || {});
    applyDocumentClasses();

    // Event-driven 0ms video playback guard (replaces 500ms polling loop!)
    document.addEventListener('play', function () {
      if (statusState.filteringActive) enforceActiveVideoStop();
      ensurePlayerAdObserver();
    }, true);
    document.addEventListener('loadedmetadata', function () {
      if (statusState.filteringActive) enforceActiveVideoStop();
      ensurePlayerAdObserver();
    }, true);
    document.addEventListener('visibilitychange', function () {
      if (!document.hidden) {
        syncStatus();
        if (statusState.filteringActive) scheduleScan(false);
      }
    });

    // Adaptive status sync + light 5s safety fallback only when visible
    scheduleNextSync();
    setInterval(function () {
      if (!document.hidden && statusState.filteringActive) {
        enforceActiveVideoStop();
        ensurePlayerAdObserver();
        runScan(false);
      }
    }, 5000);

    window.addEventListener('yt-navigate-finish', function () { ensurePlayerAdObserver(); enforceActiveVideoStop(); scheduleScan(true); });
    window.addEventListener('yt-page-data-updated', function () { ensurePlayerAdObserver(); enforceActiveVideoStop(); scheduleScan(true); });
    window.addEventListener('popstate', function () { ensurePlayerAdObserver(); enforceActiveVideoStop(); scheduleScan(true); });

    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', function () {
        startObserver();
        ensurePlayerAdObserver();
        enforceActiveVideoStop();
        runScan(true);
      });
    } else {
      startObserver();
      ensurePlayerAdObserver();
      enforceActiveVideoStop();
      runScan(true);
    }
  }

  init();
})();
`

func buildInjectionBlock(nonce string, snap state.StatusSnapshot) string {
	bootPayload := map[string]any{
		"builtinTopics": topics.BuiltinTopics,
		"noiseKeywords": topics.NoiseExclusionKeywords,
		"status":        snap,
	}
	bootJSON, err := json.Marshal(bootPayload)
	if err != nil {
		bootJSON = []byte(`{"builtinTopics":[],"noiseKeywords":[],"status":{"filteringActive":true,"remainingSeconds":7200,"filter":{}}}`)
	}
	safeBoot := strings.ReplaceAll(string(bootJSON), "</", `<\/`)
	js := strings.Replace(injectedJSTemplate, "__DEVFOCUS_BOOTSTRAP_JSON__", safeBoot, 1)

	nonceAttr := ""
	if nonce != "" {
		nonceAttr = fmt.Sprintf(` nonce="%s"`, html.EscapeString(nonce))
	}
	return fmt.Sprintf(`<style id="dfos-style"%s>%s</style><script id="dfos-script"%s>%s</script>`,
		nonceAttr, injectedCSS, nonceAttr, js)
}

func formatSecondsHuman(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm %02ds", m, s)
}

// buildBlockedPageHTML renders a self-contained YouTube block page when a non-dev video or Short is blocked at the OS proxy layer.
func buildBlockedPageHTML(title, channel, reason string, snap state.StatusSnapshot) string {
	safeTitle := html.EscapeString(title)
	if safeTitle == "" {
		safeTitle = "Non-Programming Content"
	}
	safeChannel := html.EscapeString(channel)
	if safeChannel == "" {
		safeChannel = "YouTube"
	}
	reasonLabel := "Not matched as a programming / CS topic"
	switch reason {
	case "shorts_hidden":
		reasonLabel = "YouTube Shorts are blocked in DevFocus OS mode"
	case "noise_excluded":
		reasonLabel = "Filtered as gaming / non-dev distraction"
	}

	remainingStr := formatSecondsHuman(snap.RemainingSeconds)
	intervalStr := formatSecondsHuman(snap.IntervalRemainingSeconds)
	cooldownStr := formatSecondsHuman(snap.CooldownRemainingSeconds)
	hasBudget := snap.RemainingSeconds > 0
	inCooldown := snap.CooldownRemainingSeconds > 0

	actionSection := ""
	if inCooldown {
		actionSection = fmt.Sprintf(`
      <div class="budget-box exhausted">
        <div class="budget-label">Mandatory Interval Cooldown Active</div>
        <div class="budget-val">Next interval in %s</div>
        <div class="budget-label" style="margin-top:6px;">Daily pool left: %s · Free Mode must be taken in intervals with a minimum gap.</div>
      </div>
      <div class="actions">
        <a href="https://www.youtube.com/" class="btn primary">Back to Dev YouTube</a>
      </div>
    `, cooldownStr, remainingStr)
	} else if hasBudget {
		actionSection = fmt.Sprintf(`
      <div class="budget-box">
        <div class="budget-label">Current Interval Allowance · Daily Pool Remaining</div>
        <div class="budget-val">%s <span style="font-size:14px;color:#94a3b8;font-weight:500;">(of %s today)</span></div>
      </div>
      <div class="actions">
        <button id="start-free-btn" class="btn primary">Start Free Mode Interval</button>
        <a href="https://www.youtube.com/" class="btn secondary">Back to Dev YouTube</a>
      </div>
    `, intervalStr, remainingStr)
	} else if snap.CommitmentLocked {
		actionSection = fmt.Sprintf(`
      <div class="budget-box exhausted">
        <div class="budget-label">Daily Non-Dev Allowance Exhausted · Commitment Lock Active</div>
        <div class="budget-val">Locked until %s</div>
        <div class="budget-label" style="margin-top:6px;">Extra time and timer resets are disabled even with your Master Password.</div>
      </div>
      <div class="actions">
        <a href="https://www.youtube.com/" class="btn primary">Back to Dev YouTube</a>
      </div>
    `, html.EscapeString(snap.CommitmentLockedUntil))
	} else {
		actionSection = `
      <div class="budget-box exhausted">
        <div class="budget-label">Daily 2-Hour Non-Dev Allowance Exhausted</div>
        <div class="budget-val">0m 00s left today</div>
      </div>
      <div class="unlock-card">
        <h3>Master Password Required to Unlock</h3>
        <input id="pwd" type="password" placeholder="Enter Master Password" />
        <select id="mins">
          <option value="15">+15 minutes</option>
          <option value="30" selected>+30 minutes</option>
          <option value="60">+60 minutes</option>
        </select>
        <div id="err" class="err"></div>
        <div class="actions">
          <button id="unlock-btn" class="btn primary">Unlock Extra Time</button>
          <a href="https://www.youtube.com/" class="btn secondary">Back to Dev YouTube</a>
        </div>
      </div>
    `
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>Blocked by DevFocus OS</title>
<style>
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
    background: radial-gradient(circle at top, #0f172a, #020617);
    color: #f8fafc; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    padding: 20px;
  }
  .card {
    max-width: 520px; width: 100%; background: rgba(15, 23, 42, 0.92);
    border: 1px solid rgba(148, 163, 184, 0.25); border-radius: 20px;
    padding: 28px; box-shadow: 0 25px 60px rgba(0, 0, 0, 0.55);
  }
  .badge {
    display: inline-flex; align-items: center; gap: 8px; padding: 6px 12px;
    border-radius: 999px; background: rgba(34, 197, 94, 0.14); color: #4ade80;
    font-size: 12px; font-weight: 700; letter-spacing: 0.03em; text-transform: uppercase;
  }
  h1 { margin: 16px 0 8px; font-size: 22px; line-height: 1.3; }
  .meta { color: #94a3b8; font-size: 14px; margin-bottom: 18px; }
  .reason {
    padding: 12px 14px; border-radius: 12px; background: rgba(30, 41, 59, 0.85);
    border-left: 3px solid #38bdf8; font-size: 13px; color: #cbd5e1; margin-bottom: 18px;
  }
  .budget-box {
    padding: 14px; border-radius: 14px; background: rgba(14, 165, 233, 0.12);
    border: 1px solid rgba(56, 189, 248, 0.3); margin-bottom: 18px; text-align: center;
  }
  .budget-box.exhausted {
    background: rgba(239, 68, 68, 0.12); border-color: rgba(248, 113, 113, 0.35);
  }
  .budget-label { font-size: 12px; color: #94a3b8; margin-bottom: 4px; }
  .budget-val { font-size: 24px; font-weight: 800; color: #f8fafc; }
  .unlock-card h3 { margin: 0 0 10px; font-size: 15px; }
  input, select {
    width: 100%; padding: 10px 12px; margin-bottom: 10px; border-radius: 10px;
    border: 1px solid rgba(148, 163, 184, 0.35); background: #1e293b; color: #f8fafc; font-size: 14px;
  }
  .err { color: #f87171; font-size: 13px; min-height: 18px; margin-bottom: 8px; }
  .actions { display: flex; gap: 10px; flex-wrap: wrap; }
  .btn {
    flex: 1; text-align: center; text-decoration: none; padding: 11px 16px;
    border-radius: 12px; font-size: 14px; font-weight: 600; cursor: pointer;
    border: 1px solid rgba(148, 163, 184, 0.3);
  }
  .btn.primary { background: #0284c7; border-color: #38bdf8; color: #fff; }
  .btn.primary:hover { background: #0369a1; }
  .btn.secondary { background: #1e293b; color: #e2e8f0; }
  .footer { margin-top: 18px; text-align: center; font-size: 12px; color: #64748b; }
  .footer a { color: #38bdf8; text-decoration: none; }
</style>
</head>
<body>
  <div class="card">
    <div class="badge">● DevFocus OS Active</div>
    <h1>` + safeTitle + `</h1>
    <div class="meta">Channel: ` + safeChannel + `</div>
    <div class="reason">` + html.EscapeString(reasonLabel) + `</div>
    ` + actionSection + `
    <div class="footer">Protected at OS level · <a href="/__devfocus__/">Open DevFocus Dashboard</a></div>
  </div>
<script>
  var startBtn = document.getElementById('start-free-btn');
  if (startBtn) {
    startBtn.addEventListener('click', function () {
      fetch('/__devfocus_api__/free/start', { method: 'POST', headers: { 'X-DevFocus-Client': '1' } })
        .then(function (r) { return r.json(); })
        .then(function (d) {
          if (d && !d.error) window.location.reload();
        });
    });
  }
  var unlockBtn = document.getElementById('unlock-btn');
  if (unlockBtn) {
    unlockBtn.addEventListener('click', function () {
      var err = document.getElementById('err');
      err.textContent = '';
      fetch('/__devfocus_api__/unlock', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-DevFocus-Client': '1' },
        body: JSON.stringify({
          password: document.getElementById('pwd').value,
          minutes: Number(document.getElementById('mins').value),
          startNow: true
        })
      }).then(function (r) { return r.json().then(function (d) { return { ok: r.ok, d: d }; }); })
        .then(function (res) {
          if (!res.ok) {
            err.textContent = (res.d && res.d.error) || 'Unlock failed';
            return;
          }
          window.location.reload();
        }).catch(function () { err.textContent = 'Request failed'; });
    });
  }
</script>
</body>
</html>`)
	return b.String()
}
