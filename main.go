package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
)

type Server struct {
	upgrader  websocket.Upgrader
	clients   map[*websocket.Conn]bool
	usernames map[*websocket.Conn][]byte
	broadcast chan []byte
	mutex     sync.Mutex
}

var (
	key []byte

	templ *template.Template
)

func init() {
	var err error
	templ, err = template.ParseGlob("templates/*.html")
	if err != nil {
		log.Fatalf("Error while pasring templates: %v", err)
	}

	err = godotenv.Load()
	if err != nil {
		log.Fatalf("Error loading .env file: %v", err)
	}

	key = []byte(os.Getenv("SECRET"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Secret key: %v\n", key)

}

func generateJWT(userID string) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(time.Hour * 24).Unix(),
	})
	return token.SignedString([]byte(key))
}

func validateJWT(tokenString string) (*jwt.Token, error) {
	return jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte(key), nil
	})
}

func newServer() *Server {
	return &Server{
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		clients:   make(map[*websocket.Conn]bool),
		usernames: make(map[*websocket.Conn][]byte),
		broadcast: make(chan []byte),
	}
}

func (s *Server) wsHandler(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	if username == "" {
		http.Error(w, "Username required", http.StatusBadRequest)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		fmt.Println("Error upgrading to websocketss", err)
		return
	}

	defer conn.Close()
	s.mutex.Lock()
	s.clients[conn] = true
	s.usernames[conn] = []byte(username + ": ")
	s.mutex.Unlock()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			s.mutex.Lock()
			delete(s.clients, conn)
			delete(s.usernames, conn)
			s.mutex.Unlock()
			break
		}
		s.broadcast <- append(s.usernames[conn], message...)
	}
}

func (s *Server) handleMessages() {
	for {
		message := <-s.broadcast

		s.mutex.Lock()
		for client := range s.clients {
			err := client.WriteMessage(websocket.TextMessage, message)
			if err != nil {
				client.Close()
				delete(s.clients, client)
				delete(s.usernames, client)
			}
		}
		s.mutex.Unlock()
	}
}

func messagePage(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	err := templ.ExecuteTemplate(w, "index.html", username)
	if err != nil {
		http.Error(w, "Error executing template: "+err.Error(), http.StatusInternalServerError)
		log.Printf("Error executing tempalte: %v", err)
		return
	}

}

func loginPage(w http.ResponseWriter, r *http.Request) {
	err := templ.ExecuteTemplate(w, "login.html", nil)
	if err != nil {
		http.Error(w, "Error executing template: "+err.Error(), http.StatusInternalServerError)
		log.Printf("Error executing tempalte: %v", err)
		return
	}
}

func loginUser(w http.ResponseWriter, r *http.Request) {
	fmt.Println("Recived new user")
	username := r.FormValue("username")
	if username == "" {
		http.Error(w, "Invalid username input", http.StatusBadRequest)
		log.Printf("Invalid username input")
		return
	}

	http.Redirect(w, r, "/message?username="+username, http.StatusSeeOther)
}

func main() {
	token, err := generateJWT("1234")
	if err != nil {
		log.Fatalf("Error with genertaing token: %v", err)
	}
	fmt.Printf("Token: %v\n", token)

	cos, err := validateJWT(token)
	if err != nil {
		log.Fatalf("Error with validating token: %v", err)
	}
	fmt.Printf("Cos: %v\n", cos.Valid)

	server := newServer()

	http.HandleFunc("/", loginPage)
	http.HandleFunc("/message", messagePage)
	http.HandleFunc("POST /loginuser", loginUser)
	http.HandleFunc("/ws", server.wsHandler)

	go server.handleMessages()

	fmt.Println("Server listening on :8080")
	http.ListenAndServe(":8080", nil)
}
