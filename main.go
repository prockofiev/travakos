package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", home)

	http.ListenAndServe(":8000", nil)
}

func home(w http.ResponseWriter, r *http.Request) {
	fmt.Println(r.Header)
	w.Write([]byte("Добро пожаловать на травакос!"))
}
