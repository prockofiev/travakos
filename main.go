package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", home)
	http.HandleFunc("/about", about)

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("При запуске сервера произошла ошибка:", err)
	}
}

func home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {

		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("Добро пожаловать на травакос!"))
			return
		}

		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)

	} else {
		http.Error(w, "404 Страница не найдена!", http.StatusNotFound)
	}
}

func about(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Сервис по заказу услуг покоса травы."))
		return
	}

	w.Header().Set("Allow", http.MethodGet)
	http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)
}
