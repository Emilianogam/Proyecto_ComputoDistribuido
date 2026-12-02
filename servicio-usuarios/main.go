package main

// Servicio de usuarios. Expone un CRUD sobre /usuarios y un /heartbeat
// que el gateway usa para saber si esta instancia sigue viva.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

var store *Store

// instanciaID identifica al contenedor que respondio.
// Lo mandamos en un header para poder ver el balanceo en la demo.
var instanciaID = "desconocida"

// nodo es el nodo del cluster donde Kubernetes coloco este pod. Lo manda en
// un header para que en la demo se vea que las replicas estan repartidas
// entre nodos distintos. Con Docker Compose queda vacio.
var nodo = ""

func conHeaders(siguiente http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Instancia", instanciaID)
		w.Header().Set("X-Nodo", nodo)
		siguiente(w, r)
	}
}

// /usuarios  -> GET (lista) y POST (crear)
func usuariosHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {

	case http.MethodGet:
		json.NewEncoder(w).Encode(store.GetAll())

	case http.MethodPost:
		var body struct {
			Nombre string `json:"nombre"`
			Email  string `json:"email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "json invalido", http.StatusBadRequest)
			return
		}
		if body.Nombre == "" {
			http.Error(w, "nombre requerido", http.StatusBadRequest)
			return
		}
		u, ok := store.Create(body.Nombre, body.Email)
		if !ok {
			http.Error(w, "no se pudo crear", http.StatusInternalServerError)
			return
		}
		publicar("creado", u.ID, u.Nombre)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(u)

	default:
		http.Error(w, "metodo no permitido", http.StatusMethodNotAllowed)
	}
}

// /usuarios/{id} -> GET, PUT, DELETE
func usuarioHandler(w http.ResponseWriter, r *http.Request) {
	idTexto := strings.TrimPrefix(r.URL.Path, "/usuarios/")
	id, err := strconv.Atoi(idTexto)
	if err != nil {
		http.Error(w, "id invalido", http.StatusBadRequest)
		return
	}

	switch r.Method {

	case http.MethodGet:
		u, ok := store.Get(id)
		if !ok {
			http.Error(w, "no encontrado", http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(u)

	case http.MethodPut:
		var body struct {
			Nombre string `json:"nombre"`
			Email  string `json:"email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "json invalido", http.StatusBadRequest)
			return
		}
		u, ok := store.Update(id, body.Nombre, body.Email)
		if !ok {
			http.Error(w, "no encontrado", http.StatusNotFound)
			return
		}
		publicar("actualizado", u.ID, u.Nombre)
		json.NewEncoder(w).Encode(u)

	case http.MethodDelete:
		if !store.Delete(id) {
			http.Error(w, "no encontrado", http.StatusNotFound)
			return
		}
		publicar("borrado", id, "")
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "metodo no permitido", http.StatusMethodNotAllowed)
	}
}

func heartbeatHandler(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{
		"servicio":  "usuarios",
		"instancia": instanciaID,
		"estado":    "vivo",
	})
}

func main() {
	if v := os.Getenv("INSTANCIA_ID"); v != "" {
		instanciaID = v
	}
	nodo = os.Getenv("NODO")

	// Los tres pilares: logs en JSON, metricas en /metrics y trazas a Jaeger.
	// Va antes que todo lo demas para que el resto del arranque ya quede
	// registrado.
	arrancarObservabilidad("usuarios")

	store = NuevoStore(os.Getenv("DATABASE_URL"))

	// Dentro de Docker todos escuchan en 8080. PORT existe para
	// poder levantar varias instancias fuera de Docker al probar.
	puerto := os.Getenv("PORT")
	if puerto == "" {
		puerto = "8080"
	}

	// Service discovery dinamico: la instancia se registra sola en Consul
	// y se borra del registro cuando el contenedor se detiene.
	registrarEnConsul("usuarios", instanciaID, puerto)
	go esperarApagado(instanciaID)

	// Servidor gRPC, en paralelo al servidor HTTP.
	puertoGRPC := os.Getenv("GRPC_PORT")
	if puertoGRPC == "" {
		puertoGRPC = "9090"
	}
	go arrancarGRPC(puertoGRPC)

	// Productor de Kafka: publica un evento en usuarios.eventos cada vez
	// que cambia un registro.
	arrancarKafka("usuarios")

	mux := http.NewServeMux()
	mux.HandleFunc("/usuarios", observar("/usuarios", conHeaders(usuariosHandler)))
	mux.HandleFunc("/usuarios/", observar("/usuarios/{id}", conHeaders(usuarioHandler)))
	mux.HandleFunc("/heartbeat", conHeaders(heartbeatHandler))

	// Prometheus lee las metricas de aqui cada pocos segundos.
	// Ni /metrics ni /heartbeat pasan por observar(): el heartbeat lo llama
	// el kubelet cada 5 segundos y llenaria Jaeger de trazas sin interes.
	mux.HandleFunc("/metrics", metricasHandler)

	log.Printf("servicio usuarios [%s] escuchando en :%s", instanciaID, puerto)
	log.Fatal(http.ListenAndServe(":"+puerto, mux))
}
