package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type User struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

var db *sql.DB

func connectWithRetry(dsn string) *sql.DB {
	var conn *sql.DB
	var err error
	for i := 0; i < 10; i++ {
		conn, err = sql.Open("postgres", dsn)
		if err == nil {
			if pingErr := conn.Ping(); pingErr == nil {
				return conn
			}
		}
		log.Printf("esperando a PostgreSQL... intento %d", i+1)
		time.Sleep(3 * time.Second)
	}
	log.Fatalf("no se pudo conectar a PostgreSQL: %v", err)
	return nil
}

func initSchema() {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		name TEXT NOT NULL,
		email TEXT UNIQUE NOT NULL,
		created_at TIMESTAMP DEFAULT NOW()
	)`)
	if err != nil {
		log.Fatalf("error creando esquema: %v", err)
	}
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodOptions {
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/users":
		rows, err := db.Query("SELECT id, name, email, created_at FROM users ORDER BY id")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()
		var users []User
		for rows.Next() {
			var u User
			rows.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt)
			users = append(users, u)
		}
		json.NewEncoder(w).Encode(users)

	case r.Method == http.MethodPost && r.URL.Path == "/users":
		var u User
		if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
			http.Error(w, "JSON invalido", 400)
			return
		}
		err := db.QueryRow(
			"INSERT INTO users (name, email) VALUES ($1, $2) RETURNING id, created_at",
			u.Name, u.Email,
		).Scan(&u.ID, &u.CreatedAt)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(u)

	case strings.HasPrefix(r.URL.Path, "/users/"):
		idStr := strings.TrimPrefix(r.URL.Path, "/users/")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			http.Error(w, "id invalido", 400)
			return
		}
		switch r.Method {
		case http.MethodGet:
			var u User
			err := db.QueryRow("SELECT id, name, email, created_at FROM users WHERE id=$1", id).
				Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt)
			if err == sql.ErrNoRows {
				http.Error(w, "usuario no encontrado", 404)
				return
			} else if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			json.NewEncoder(w).Encode(u)
		case http.MethodDelete:
			_, err := db.Exec("DELETE FROM users WHERE id=$1", id)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.WriteHeader(204)
		default:
			http.Error(w, "metodo no permitido", 405)
		}

	default:
		http.Error(w, "no encontrado", 404)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "users-service"})
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@users-db:5432/usersdb?sslmode=disable"
	}
	db = connectWithRetry(dsn)
	defer db.Close()
	initSchema()

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/users", usersHandler)
	http.HandleFunc("/users/", usersHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}
	fmt.Printf("users-service escuchando en :%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
