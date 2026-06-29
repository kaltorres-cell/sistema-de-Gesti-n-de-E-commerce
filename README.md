# Sistema de Gestión de E-commerce (Microservicios)

Arquitectura de 3 microservicios en **Go**, comunicados vía **REST**, con un dashboard pastel para probarlos.

## Servicios

| Servicio | Lenguaje | Base de datos | Puerto |
|---|---|---|---|
| `users-service` | Go | PostgreSQL | 8081 |
| `products-service` | Go | MongoDB | 8082 |
| `orders-service` | Go (orquestador) | PostgreSQL | 8083 |
| `dashboard` | HTML/JS (nginx) | — | 8080 |

`orders-service` llama vía HTTP a `users-service` (valida que el usuario exista) y a `products-service`
(valida stock, calcula el total y descuenta inventario) al crear un pedido.

## Cómo correrlo

```bash
docker compose up --build
```

Esto levanta:
- `users-db` (Postgres) y `users-service` → http://localhost:8081
- `products-db` (Mongo) y `products-service` → http://localhost:8082
- `orders-db` (Postgres) y `orders-service` → http://localhost:8083
- `dashboard` → http://localhost:8080

Abre **http://localhost:8080** para usar el panel visual (colores en tonos bebé) y crear usuarios, productos y pedidos sin necesidad de Postman.

## Endpoints principales

### Usuarios (`:8081`)
- `GET /users` · `POST /users` `{name, email}`
- `GET /users/{id}` · `DELETE /users/{id}`
- `GET /health`

### Productos (`:8082`)
- `GET /products` · `POST /products` `{name, price, stock}`
- `GET /products/{id}` · `PUT /products/{id}` · `DELETE /products/{id}`
- `GET /health`

### Pedidos (`:8083`)
- `GET /orders`
- `POST /orders` `{user_id, items:[{product_id, quantity}]}`
- `GET /orders/{id}`
- `GET /health`

## Notas
- Cada servicio reintenta la conexión a su base de datos al iniciar (útil mientras Postgres/Mongo arrancan).
- El `docker-compose.yml` crea una red interna `ecommerce-net`; los servicios se comunican por nombre de contenedor (`users-service`, `products-service`, etc.).
- Para apagar todo: `docker compose down -v` (el `-v` borra los volúmenes de datos).
