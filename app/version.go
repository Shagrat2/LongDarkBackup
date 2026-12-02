package main

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

// dataVersion increases whenever the backup set changes. The main page polls
// it so it can refresh without walking the backup folder on every request.
var dataVersion atomic.Int64

func bumpDataVersion() { dataVersion.Add(1) }

// backupsVersionHandler reports the current data version as JSON.
func backupsVersionHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `{"version":%d}`, dataVersion.Load())
}

// listRefreshScript reloads the list page when new backups appear. It only
// runs on the main page; other pages are left untouched.
const listRefreshScript = `<script>(function(){if(location.pathname!=="/"){return}var v=null;function check(){fetch("/api/backups/version",{cache:"no-store"}).then(function(r){return r.json()}).then(function(d){if(v===null){v=d.version;return}if(d.version!==v){location.reload()}}).catch(function(){})}check();setInterval(check,5000)})()</script>`
