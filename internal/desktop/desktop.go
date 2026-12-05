// Package desktop shows the web UI in a native window with a tray icon, so
// the program can be used like a desktop app instead of through a browser.
//
// Windows uses WebView2 with a notification-area icon; macOS (cgo builds)
// uses WKWebView with a menu bar icon. Elsewhere Supported reports false and
// the program keeps serving the web UI.
package desktop

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Options configures Run.
type Options struct {
	URL      string // page shown in the window
	Title    string // window title and tray tooltip
	StateDir string // where window placement and the WebView2 profile are kept
	OnQuit   func() // called when the user picks 退出 in the tray menu
	// Ready is closed once URL can be loaded; until then the window shows a
	// loading page. nil means ready.
	Ready <-chan struct{}
}

// openExternalJS routes links that leave the app (other sites, new-tab links)
// to the default browser instead of opening WebView2 popup windows.
const openExternalJS = `(function(){
  function abs(u){ try { return new URL(u, location.href); } catch (e) { return null; } }
  function external(u){ return u && /^https?:$/.test(u.protocol) && u.origin !== location.origin; }
  document.addEventListener('click', function(e){
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a || a.hasAttribute('download')) return;
    var raw = a.getAttribute('href') || '';
    if (raw.charAt(0) === '#') return;
    var u = abs(raw);
    if (!u || !/^https?:$/.test(u.protocol)) return;
    if (external(u) || a.target === '_blank') { e.preventDefault(); window.__openExternal(u.href); }
  }, true);
  var orig = window.open;
  window.open = function(u){
    var x = abs(u);
    if (x && /^https?:$/.test(x.protocol)) { window.__openExternal(x.href); return null; }
    return orig.apply(window, arguments);
  };
})();`

// themeJS reports the page theme (and background color) to the window so
// the title bar can match it; it runs again whenever the theme changes.
const themeJS = `(function(){
  var mq = matchMedia('(prefers-color-scheme: dark)');
  function sync(){
    if (!window.__setTheme || !document.body) return;
    var t = document.documentElement.getAttribute('data-theme');
    var dark = t ? t === 'dark' : mq.matches;
    var m = (getComputedStyle(document.body).backgroundColor || '').match(/\d+/g) || [];
    if (m.length < 3) return;
    window.__setTheme(dark, +m[0], +m[1], +m[2]);
  }
  function later(){ sync(); setTimeout(sync, 350); }
  function start(){
    later();
    new MutationObserver(later).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class', 'style'] });
    if (mq.addEventListener) mq.addEventListener('change', later);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start); else start();
})();`

func isReady(ready <-chan struct{}) bool {
	if ready == nil {
		return true
	}
	select {
	case <-ready:
		return true
	default:
		return false
	}
}

func waitReady(ready <-chan struct{}) {
	if ready != nil {
		<-ready
	}
}

// Page background colors of the light and dark themes (app.css --bg).
var (
	lightBG = [3]int{0xf2, 0xf3, 0xf5}
	darkBG  = [3]int{0x13, 0x14, 0x16}
)

// loadingHTML is shown while the server is still starting.
func loadingHTML(dark bool, bg [3]int) string {
	fg := "#6b7280"
	if dark {
		fg = "#8a8f98"
	}
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><style>
html,body{margin:0;height:100%%;background:rgb(%d,%d,%d);color:%s;font:14px -apple-system,"PingFang SC","Microsoft YaHei UI","Segoe UI",sans-serif}
body{display:flex;align-items:center;justify-content:center;gap:10px;user-select:none;-webkit-user-select:none}
.s{width:18px;height:18px;border:2px solid currentColor;border-top-color:transparent;border-radius:50%%;animation:r .8s linear infinite}
@keyframes r{to{transform:rotate(360deg)}}
</style></head><body><div class="s"></div>正在启动…</body></html>`, bg[0], bg[1], bg[2], fg)
}

// openRouteJS returns the script that opens a page route (a hash such as
// #/chat/<cid>) in the window. Anything else opens the start page.
func openRouteJS(route string) string {
	if !strings.HasPrefix(route, "#/") {
		route = "#/"
	}
	b, _ := json.Marshal(route)
	return "location.hash = " + string(b) + ";"
}
