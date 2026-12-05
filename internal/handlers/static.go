package handlers

import (
	"net/http"
	"os"
)

func ServeFile(nameTamplate string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, nameTamplate)
	}
}

func Home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {

		if r.Method == http.MethodGet {
			http.ServeFile(w, r, "./static/home.html")
			return
		}

		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)

	} else {
		PageNotFound404(w, r)
	}
}

func PageNotFound404(w http.ResponseWriter, r *http.Request) {
	content, err := os.ReadFile("./static/page-not-found.html")
	if err != nil {
		http.Error(w, "Страница не найдена", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(content)
}

func Favicon(w http.ResponseWriter, r *http.Request)     { ServeFile("./static/favicon.ico") }
func Account(w http.ResponseWriter, r *http.Request)     { ServeFile("./static/account.html") }
func Help(w http.ResponseWriter, r *http.Request)        { ServeFile("./static/help.html") }
func Login(w http.ResponseWriter, r *http.Request)       { ServeFile("./static/login.html") }
func Register(w http.ResponseWriter, r *http.Request)    { ServeFile("./static/register.html") }
func OrderCreate(w http.ResponseWriter, r *http.Request) { ServeFile("./static/order-create.html") }
func OrderDetail(w http.ResponseWriter, r *http.Request) { ServeFile("./static/order-detail.html") }
