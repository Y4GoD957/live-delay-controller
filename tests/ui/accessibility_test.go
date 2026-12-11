package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// auditScript reports, for what is visible now: text below the WCAG AA contrast,
// controls without an accessible name, buttons whose label does not fit and a
// window or page that scrolls sideways.
const auditScript = `(() => {
	const problems = [];
	const rgba = (value) => { const n = value.match(/[\d.]+/g).map(Number); return [n[0], n[1], n[2], n[3] ?? 1]; };
	const over = (top, base) => [0, 1, 2].map((i) => top[i] * top[3] + base[i] * (1 - top[3])).concat(1);
	const luminance = (c) => [0, 1, 2].map((i) => c[i] / 255)
		.map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
		.reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
	const background = (node) => {
		const layers = [];
		for (let n = node; n; n = n.parentElement) layers.push(rgba(getComputedStyle(n).backgroundColor));
		return layers.reverse().reduce((base, top) => over(top, base), [255, 255, 255, 1]);
	};
	const dialog = [...document.querySelectorAll("dialog[open]")].pop();
	const root = dialog || document.body;
	const visible = (n) => n.checkVisibility({ visibilityProperty: true }) && n.getClientRects().length > 0;
	const label = (n) => n.tagName.toLowerCase() + (n.id ? "#" + n.id : "") + " " + JSON.stringify(n.textContent.trim().slice(0, 30));

	for (const node of root.querySelectorAll("*")) {
		if (!visible(node) || node.closest(":disabled, .sr-only, svg, option")) continue;
		if (![...node.childNodes].some((c) => c.nodeType === 3 && c.textContent.trim())) continue;
		const style = getComputedStyle(node);
		const back = background(node);
		const [a, b] = [luminance(over(rgba(style.color), back)), luminance(back)].sort((x, y) => y - x);
		const ratio = (a + 0.05) / (b + 0.05);
		const size = parseFloat(style.fontSize);
		const needed = size >= 24 || (size >= 18.5 && Number(style.fontWeight) >= 700) ? 3 : 4.5;
		if (ratio < needed - 0.05) problems.push("contrast " + ratio.toFixed(2) + " " + label(node));
	}
	for (const node of root.querySelectorAll("button, input, select, textarea, [tabindex], [role=img], [role=progressbar]")) {
		if (!visible(node) || node.tabIndex === -1 && node.matches("[tabindex]")) continue;
		const name = node.getAttribute("aria-label") || node.getAttribute("aria-labelledby") || node.title ||
			(node.labels && node.labels[0] && node.labels[0].textContent.trim()) ||
			(node.matches("input, select, textarea") ? "" : node.textContent.trim());
		if (!name) problems.push("unnamed " + label(node) + " " + node.className);
	}
	for (const node of root.querySelectorAll("button, .badge, h1, h2, th")) {
		if (visible(node) && node.scrollWidth > node.clientWidth + 1 && getComputedStyle(node).display !== "inline") {
			problems.push("clipped " + label(node));
		}
	}
	for (const node of [document.documentElement, document.querySelector("main"), dialog]) {
		if (node && visible(node) && node.scrollWidth > node.clientWidth + 1) problems.push("sideways scroll in " + label(node).slice(0, 40));
	}
	return problems;
})()`

// Every page, in both themes and languages, at the window sizes that the display
// scales of 100% to 200% leave on a 1180 by 780 window.
func TestInterfaceIsLegibleAndNamed(t *testing.T) {
	app := startApp(t, map[string]any{"interface": map[string]any{"setupDone": true}})
	good := startSink(t)
	app.addPlatform("Local test server", "rtmp://"+good.address+"/live")
	app.addPlatform("Unreachable destination with a long name", "rtmp://127.0.0.1:1/live")
	app.publish()
	b := startBrowser(t)

	found := map[string][]string{} // problem -> where
	audit := func(where string) {
		var problems []string
		b.eval(auditScript, &problems)
		for _, p := range problems {
			if !slices.Contains(found[p], where) {
				found[p] = append(found[p], where)
			}
		}
	}

	// the audit has to catch what it looks for, or passing means nothing
	b.viewport(1180, 780, 1)
	b.open(app.url())
	b.until("the interface", "document.querySelector('#page-title').textContent")
	var planted []string
	b.eval("document.querySelector('main').insertAdjacentHTML('afterbegin', '<div id=planted><p>faint</p><button></button><button>x</button></div>');"+
		"Object.assign(document.querySelector('#planted p').style, { color: '#222', background: '#111' });"+
		"Object.assign(document.querySelector('#planted button:last-child').style, { width: '4px', overflow: 'hidden', whiteSpace: 'nowrap', padding: '0' });", nil)
	b.eval(auditScript, &planted)
	for _, want := range []string{"contrast", "unnamed", "clipped"} {
		if !slices.ContainsFunc(planted, func(p string) bool { return strings.HasPrefix(p, want) }) {
			t.Fatalf("the audit missed a planted %s problem: %q", want, planted)
		}
	}

	sizes := []struct {
		width, height int
		scale         float64
	}{{1180, 780, 1}, {944, 624, 1.25}, {786, 520, 1.5}, {590, 390, 2}}

	for _, theme := range []string{"dark", "light"} {
		for _, language := range []string{"pt-BR", "en"} {
			var settings struct{ Interface map[string]any }
			if err := app.call("GET", "settings", nil, &settings); err != nil {
				t.Fatal(err)
			}
			settings.Interface["theme"], settings.Interface["language"] = theme, language
			if err := app.call("PUT", "settings", map[string]any{"interface": settings.Interface}, nil); err != nil {
				t.Fatal(err)
			}
			b.viewport(1180, 780, 1)
			b.open("about:blank") // only the fragment would not reload
			b.open(app.url())
			b.until("the interface", "document.documentElement.dataset.theme === '"+theme+"' && document.querySelector('#page-title').textContent")
			time.Sleep(2 * time.Second)

			var pages []string
			b.eval("[...document.querySelectorAll('#nav [data-page]')].map(e => e.dataset.page)", &pages)
			for _, size := range sizes {
				b.viewport(size.width, size.height, size.scale)
				for _, page := range pages {
					b.eval("document.querySelector('#nav [data-page="+page+"]').click()", nil)
					time.Sleep(400 * time.Millisecond)
					audit(fmt.Sprintf("%s %s %s %d%%", page, theme, language, int(size.scale*100)))
					if theme == "light" && language == "en" && size.scale == 1 {
						b.screenshot("light-en-" + page)
					}
				}
				b.eval("document.querySelector('#nav [data-page=platforms]').click(); document.querySelector('#add-platform').click()", nil)
				time.Sleep(300 * time.Millisecond)
				audit(fmt.Sprintf("add platform %s %s %d%%", theme, language, int(size.scale*100)))
				b.eval("document.querySelector('#platform-dialog').close()", nil)
				if b.is("!document.querySelector('#alerts').hidden") {
					b.eval("document.querySelector('#alerts-panel').showPopover()", nil)
					audit(fmt.Sprintf("notifications %s %s %d%%", theme, language, int(size.scale*100)))
					b.eval("document.querySelector('#alerts-panel').hidePopover()", nil)
				}
			}

			b.viewport(400, 560, 1)
			b.eval("document.querySelector('#compact').click()", nil)
			time.Sleep(500 * time.Millisecond)
			audit(fmt.Sprintf("compact %s %s", theme, language))
			b.eval("document.querySelector('#c-expand').click()", nil)
		}
	}

	for problem, where := range found {
		if len(where) > 3 {
			where = append(where[:3:3], fmt.Sprintf("and %d more", len(where)-3))
		}
		t.Errorf("%s [%s]", problem, strings.Join(where, "; "))
	}
}
