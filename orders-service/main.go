package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type OrderItem struct {
	ProductID string  `json:"product_id"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
}

type Order struct {
	ID        int         `json:"id"`
	UserID    int         `json:"user_id"`
	Items     []OrderItem `json:"items"`
	Total     float64     `json:"total"`
	Status    string      `json:"status"`
	CreatedAt time.Time   `json:"created_at"`
}

type OrderRequest struct {
	UserID int         `json:"user_id"`
	Items  []OrderItem `json:"items"`
}

var db *sql.DB
var usersServiceURL string
var productsServiceURL string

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
		log.Printf("esperando a PostgreSQL (orders)... intento %d", i+1)
		time.Sleep(3 * time.Second)
	}
	log.Fatalf("no se pudo conectar a PostgreSQL: %v", err)
	return nil
}

func initSchema() {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS orders (
		id SERIAL PRIMARY KEY,
		user_id INT NOT NULL,
		items JSONB NOT NULL,
		total NUMERIC NOT NULL,
		status TEXT DEFAULT 'CREADO',
		created_at TIMESTAMP DEFAULT NOW()
	)`)
	if err != nil {
		log.Fatalf("error creando esquema de pedidos: %v", err)
	}
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func userExists(userID int) bool {
	resp, err := http.Get(fmt.Sprintf("%s/users/%d", usersServiceURL, userID))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

type productInfo struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

func getProduct(productID string) (*productInfo, error) {
	resp, err := http.Get(fmt.Sprintf("%s/products/%s", productsServiceURL, productID))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("producto %s no encontrado", productID)
	}
	body, _ := io.ReadAll(resp.Body)
	var p productInfo
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func updateProductStock(productID string, newStock int, p *productInfo) error {
	payload, _ := json.Marshal(map[string]interface{}{
		"name": p.Name, "price": p.Price, "stock": newStock,
	})
	req, err := http.NewRequest(http.MethodPut,
		fmt.Sprintf("%s/products/%s", productsServiceURL, productID),
		bytes.NewBuffer(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func createOrder(w http.ResponseWriter, r *http.Request) {
	var req OrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "JSON invalido", 400)
		return
	}

	if !userExists(req.UserID) {
		http.Error(w, "usuario no encontrado en users-service", 404)
		return
	}

	var total float64
	for i, item := range req.Items {
		p, err := getProduct(item.ProductID)
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		if p.Stock < item.Quantity {
			http.Error(w, fmt.Sprintf("stock insuficiente para producto %s", p.Name), 409)
			return
		}
		req.Items[i].Price = p.Price
		total += p.Price * float64(item.Quantity)
	}

	itemsJSON, _ := json.Marshal(req.Items)
	var order Order
	err := db.QueryRow(
		`INSERT INTO orders (user_id, items, total, status) VALUES ($1, $2, $3, 'CREADO')
		 RETURNING id, user_id, items, total, status, created_at`,
		req.UserID, itemsJSON, total,
	).Scan(&order.ID, &order.UserID, &itemsJSON, &order.Total, &order.Status, &order.CreatedAt)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.Unmarshal(itemsJSON, &order.Items)

	for _, item := range req.Items {
		p, _ := getProduct(item.ProductID)
		if p != nil {
			updateProductStock(item.ProductID, p.Stock-item.Quantity, p)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(order)
}

func ordersHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodOptions {
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/orders":
		rows, err := db.Query("SELECT id, user_id, items, total, status, created_at FROM orders ORDER BY id DESC")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()
		var orders []Order
		for rows.Next() {
			var o Order
			var itemsJSON []byte
			rows.Scan(&o.ID, &o.UserID, &itemsJSON, &o.Total, &o.Status, &o.CreatedAt)
			json.Unmarshal(itemsJSON, &o.Items)
			orders = append(orders, o)
		}
		json.NewEncoder(w).Encode(orders)

	case r.Method == http.MethodPost && r.URL.Path == "/orders":
		createOrder(w, r)

	case strings.HasPrefix(r.URL.Path, "/orders/"):
		idStr := strings.TrimPrefix(r.URL.Path, "/orders/")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			http.Error(w, "id invalido", 400)
			return
		}
		if r.Method == http.MethodGet {
			var o Order
			var itemsJSON []byte
			err := db.QueryRow("SELECT id, user_id, items, total, status, created_at FROM orders WHERE id=$1", id).
				Scan(&o.ID, &o.UserID, &itemsJSON, &o.Total, &o.Status, &o.CreatedAt)
			if err == sql.ErrNoRows {
				http.Error(w, "pedido no encontrado", 404)
				return
			} else if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			json.Unmarshal(itemsJSON, &o.Items)
			json.NewEncoder(w).Encode(o)
		} else {
			http.Error(w, "metodo no permitido", 405)
		}

	default:
		http.Error(w, "no encontrado", 404)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "orders-service"})
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@orders-db:5432/ordersdb?sslmode=disable"
	}
	db = connectWithRetry(dsn)
	defer db.Close()
	initSchema()

	usersServiceURL = os.Getenv("USERS_SERVICE_URL")
	if usersServiceURL == "" {
		usersServiceURL = "http://users-service:8081"
	}
	productsServiceURL = os.Getenv("PRODUCTS_SERVICE_URL")
	if productsServiceURL == "" {
		productsServiceURL = "http://products-service:8082"
	}

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/orders", ordersHandler)
	http.HandleFunc("/orders/", ordersHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8083"
	}
	fmt.Printf("orders-service escuchando en :%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
