package handlers

import (
	"net/http"
	"path/filepath"
)

// RegisterStatic регистрирует раздачу статических файлов фронтенда.
//
// index.html лежит в webRoot/html, а ассеты — в webRoot/css, webRoot/js,
// webRoot/fonts и webRoot/img. Пути в index.html — относительные с "../",
// поэтому фронтенд работает и через сервер, и при открытии файла напрямую.
func RegisterStatic(mux *http.ServeMux, webRoot string) {
	index := filepath.Join(webRoot, "html", "index.html")
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, index)
	})
	mux.Handle("/css/", http.StripPrefix("/css/", http.FileServer(http.Dir(filepath.Join(webRoot, "css")))))
	mux.Handle("/js/", http.StripPrefix("/js/", http.FileServer(http.Dir(filepath.Join(webRoot, "js")))))
	mux.Handle("/fonts/", http.StripPrefix("/fonts/", http.FileServer(http.Dir(filepath.Join(webRoot, "fonts")))))
	mux.Handle("/img/", http.StripPrefix("/img/", http.FileServer(http.Dir(filepath.Join(webRoot, "img")))))
}
