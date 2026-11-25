package main

// consul.go implementa el service discovery con un registro externo.
//
// Se usa solo cuando el sistema corre con Docker Compose, donde hay un
// contenedor de Consul. Al arrancar, la instancia se registra sola: le dice
// su nombre, su direccion y donde esta su health check. Al apagarse, se
// borra sola del registro.
//
// En Kubernetes esto no se usa. El cluster ya trae su propio service
// discovery: cada Service tiene un nombre de DNS interno y el cluster sabe
// que pods estan detras y cuales estan sanos. Por eso, si la variable
// CONSUL_URL no viene definida, el servicio arranca sin registrarse en
// ningun registro externo y todo sigue funcionando igual.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

type consulCheck struct {
	HTTP                           string `json:"HTTP"`
	Interval                       string `json:"Interval"`
	Timeout                        string `json:"Timeout"`
	DeregisterCriticalServiceAfter string `json:"DeregisterCriticalServiceAfter"`
}

type consulServicio struct {
	ID      string      `json:"ID"`
	Name    string      `json:"Name"`
	Address string      `json:"Address"`
	Port    int         `json:"Port"`
	Check   consulCheck `json:"Check"`
}

var consulURL = ""

// consulActivo dice si hay un registro externo configurado. Si es false,
// el service discovery lo hace el orquestador (Kubernetes) y aqui no hay
// nada que registrar ni que borrar.
var consulActivo = false

// registrarEnConsul da de alta esta instancia en el registro de Consul.
func registrarEnConsul(nombreServicio, instanciaID, puerto string) {
	consulURL = os.Getenv("CONSUL_URL")
	if consulURL == "" {
		log.Printf("sin CONSUL_URL: el service discovery lo hace el orquestador")
		return
	}
	consulActivo = true

	numPuerto, _ := strconv.Atoi(puerto)

	servicio := consulServicio{
		ID:      instanciaID,
		Name:    nombreServicio,
		Address: instanciaID, // el nombre del contenedor es el hostname en la red de Docker
		Port:    numPuerto,
		Check: consulCheck{
			HTTP:                           fmt.Sprintf("http://%s:%s/heartbeat", instanciaID, puerto),
			Interval:                       "10s",
			Timeout:                        "2s",
			DeregisterCriticalServiceAfter: "1m",
		},
	}

	cuerpo, err := json.Marshal(servicio)
	if err != nil {
		log.Printf("error armando el registro de consul: %v", err)
		return
	}

	cliente := &http.Client{Timeout: 3 * time.Second}

	// Consul puede tardar en arrancar, igual que Postgres. Reintentamos.
	for i := 0; i < 15; i++ {
		req, _ := http.NewRequest("PUT", consulURL+"/v1/agent/service/register", bytes.NewReader(cuerpo))
		req.Header.Set("Content-Type", "application/json")

		resp, err := cliente.Do(req)
		if err == nil {
			codigo := resp.StatusCode
			resp.Body.Close()
			if codigo == http.StatusOK {
				log.Printf("registrado en consul: %s (servicio %s)", instanciaID, nombreServicio)
				return
			}
		}
		log.Printf("esperando a consul (intento %d)", i+1)
		time.Sleep(2 * time.Second)
	}

	log.Printf("no se pudo registrar en consul, el servicio sigue atendiendo peticiones")
}

// borrarDeConsul quita esta instancia del registro.
func borrarDeConsul(instanciaID string) {
	if !consulActivo {
		return
	}

	cliente := &http.Client{Timeout: 3 * time.Second}
	req, _ := http.NewRequest("PUT", consulURL+"/v1/agent/service/deregister/"+instanciaID, nil)

	resp, err := cliente.Do(req)
	if err != nil {
		log.Printf("error borrando de consul: %v", err)
		return
	}
	resp.Body.Close()
	log.Printf("borrado de consul: %s", instanciaID)
}

// esperarApagado escucha la senal de apagado que manda el orquestador.
// Con Docker Compose aprovecha para borrarse del registro de Consul.
// En Kubernetes solo sirve para terminar de forma limpia: el cluster manda
// SIGTERM, saca al pod del Service y le da tiempo de cerrar antes de matarlo.
func esperarApagado(instanciaID string) {
	canal := make(chan os.Signal, 1)
	signal.Notify(canal, syscall.SIGTERM, syscall.SIGINT)

	<-canal
	log.Printf("apagando %s", instanciaID)
	borrarDeConsul(instanciaID)
	os.Exit(0)
}
