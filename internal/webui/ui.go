package webui

import (
	_ "embed"
	"net/http"
	"strings"
)

// The page is one document: index.html with the style, the texts and the script
// put in place, so that it opens with a single request on a slow phone link.
var (
	//go:embed ui/index.html
	pageHTML string
	//go:embed ui/app.css
	pageCSS string
	//go:embed ui/i18n.js
	pageTexts string
	//go:embed ui/app.js
	pageScript string

	webUIHTML = strings.NewReplacer(
		"/*CSS*/", pageCSS,
		"/*I18N*/", pageTexts,
		"/*JS*/", pageScript,
		"<!--ENCODERS-->", encoderOptions,
	).Replace(pageHTML)
)

const encoderOptions = `<option value="auto" data-i18n="enc_auto"></option><option value="auto_hevc">H.265, auto</option><option value="auto_av1">AV1, auto</option>` +
	`<option value="av1_nvenc">AV1 NVIDIA (av1_nvenc)</option><option value="av1_amf">AV1 AMD (av1_amf)</option>` +
	`<option value="av1_qsv">AV1 Intel (av1_qsv)</option><option value="libsvtav1">AV1 CPU (libsvtav1)</option>` +
	`<option value="hevc_nvenc">H.265 NVIDIA (hevc_nvenc)</option><option value="hevc_amf">H.265 AMD (hevc_amf)</option>` +
	`<option value="hevc_qsv">H.265 Intel (hevc_qsv)</option><option value="libx265">H.265 CPU (libx265)</option>`

var (
	//go:embed favicon.png
	faviconPNG []byte
	//go:embed ui/icon-180.png
	icon180PNG []byte
	//go:embed ui/icon-512.png
	icon512PNG []byte
	// Archivo, SIL Open Font License 1.1: see ui/archivo-OFL.txt.
	//go:embed ui/archivo.woff2
	archivoFont []byte
)

// manifest lets a phone install the page on its home screen.
const manifest = `{"name":"Reforge","short_name":"Reforge","start_url":"./","display":"standalone",` +
	`"background_color":"#14181f","theme_color":"#14181f","icons":[` +
	`{"src":"./icon-180.png","sizes":"180x180","type":"image/png"},{"src":"./icon-512.png","sizes":"512x512","type":"image/png"}]}`

type asset struct {
	contentType string
	body        []byte
}

// assets are served without the PIN, because the sign-in page needs them.
var assets = map[string]asset{
	"/favicon.png":          {"image/png", faviconPNG},
	"/favicon.ico":          {"image/png", faviconPNG},
	"/icon-180.png":         {"image/png", icon180PNG},
	"/icon-512.png":         {"image/png", icon512PNG},
	"/archivo.woff2":        {"font/woff2", archivoFont},
	"/manifest.webmanifest": {"application/manifest+json", []byte(manifest)},
}

func (a asset) serve(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", a.contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(a.body)
}
