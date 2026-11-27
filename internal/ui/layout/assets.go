package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"

	"sim-tcb/web"
)

var (
	cssVersion = assetHash("static/css/app.css")
	jsVersion  = assetHash("static/js/app.js")
)

func assetHash(path string) string {
	data, err := fs.ReadFile(web.StaticFS, path)
	if err != nil {
		return "dev"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

func CSSHref() string {
	return "/static/css/app.css?v=" + cssVersion
}

func AppJSHref() string {
	return "/static/js/app.js?v=" + jsVersion
}
