package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Product struct {
	ID    string  `json:"id,omitempty" bson:"_id,omitempty"`
	Name  string  `json:"name" bson:"name"`
	Price float64 `json:"price" bson:"price"`
	Stock int     `json:"stock" bson:"stock"`
}

var collection *mongo.Collection

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func connectMongo(uri string) *mongo.Client {
	var client *mongo.Client
	var err error
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		client, err = mongo.Connect(ctx, options.Client().ApplyURI(uri))
		if err == nil {
			if pingErr := client.Ping(ctx, nil); pingErr == nil {
				cancel()
				return client
			}
		}
		cancel()
		log.Printf("esperando a MongoDB... intento %d", i+1)
		time.Sleep(3 * time.Second)
	}
	log.Fatalf("no se pudo conectar a MongoDB: %v", err)
	return nil
}

func productsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodOptions {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/products":
		cur, err := collection.Find(ctx, bson.M{})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer cur.Close(ctx)
		var products []Product
		for cur.Next(ctx) {
			var p Product
			cur.Decode(&p)
			products = append(products, p)
		}
		json.NewEncoder(w).Encode(products)

	case r.Method == http.MethodPost && r.URL.Path == "/products":
		var p Product
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, "JSON invalido", 400)
			return
		}
		res, err := collection.InsertOne(ctx, p)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		p.ID = res.InsertedID.(primitive.ObjectID).Hex()
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(p)

	case strings.HasPrefix(r.URL.Path, "/products/"):
		idStr := strings.TrimPrefix(r.URL.Path, "/products/")
		oid, err := primitive.ObjectIDFromHex(idStr)
		if err != nil {
			http.Error(w, "id invalido", 400)
			return
		}
		switch r.Method {
		case http.MethodGet:
			var p Product
			err := collection.FindOne(ctx, bson.M{"_id": oid}).Decode(&p)
			if err == mongo.ErrNoDocuments {
				http.Error(w, "producto no encontrado", 404)
				return
			} else if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			p.ID = idStr
			json.NewEncoder(w).Encode(p)
		case http.MethodDelete:
			_, err := collection.DeleteOne(ctx, bson.M{"_id": oid})
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.WriteHeader(204)
		case http.MethodPut:
			var p Product
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				http.Error(w, "JSON invalido", 400)
				return
			}
			_, err := collection.UpdateOne(ctx, bson.M{"_id": oid}, bson.M{"$set": bson.M{
				"name": p.Name, "price": p.Price, "stock": p.Stock,
			}})
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.WriteHeader(200)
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
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "products-service"})
}

func main() {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://products-db:27017"
	}
	client := connectMongo(uri)
	defer client.Disconnect(context.Background())

	dbName := os.Getenv("MONGO_DB")
	if dbName == "" {
		dbName = "productsdb"
	}
	collection = client.Database(dbName).Collection("products")

	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/products", productsHandler)
	http.HandleFunc("/products/", productsHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}
	fmt.Printf("products-service escuchando en :%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
