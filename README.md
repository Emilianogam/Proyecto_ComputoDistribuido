# Gestor de tareas - Sistema distribuido

Proyecto final de Computo Distribuido.

## Entregas

| Entrega | Contenido |
|---|---|
| 1 | Frontend, 3 servicios con 3 instancias cada uno, base de datos, middleware propio en Go con service discovery estatico y round robin |
| 2 | Service discovery dinamico con **Consul**, y **nginx** como reverse proxy, gateway y load balancer |
| 3 | **gRPC con protobuf** en la capa de backends: comunicacion entre servicios y entre el load balancer y los servicios |
| 4 | **Apache Kafka**: cola de mensajeria asincrona con un topico por servicio |
| Final | **Kubernetes**: 3 microservicios con 3 replicas cada uno, **mTLS con Linkerd** y los **tres pilares de la observabilidad** (logs, metricas y trazas) |

En la entrega 2 el middleware escrito en Go se reemplazo por nginx, y el
archivo estatico `services.json` se reemplazo por el registro de Consul.

En la entrega 3 cada servicio expone, ademas de su API HTTP, una API gRPC
definida con protobuf. La API HTTP se conserva porque el navegador no habla
gRPC; las llamadas entre servicios si usan gRPC.

En la entrega 4 se agrego Kafka. gRPC y Kafka resuelven cosas distintas y
conviven: gRPC es sincrono, el que llama espera la respuesta; Kafka es
asincrono, el que publica no espera a nadie.

## Entrega final: Kubernetes

La documentacion tecnica completa y el diagrama de componentes estan en
[`doc/Docs_0261310_Emiliano_Garcia_Mendez.pdf`](doc/Docs_0261310_Emiliano_Garcia_Mendez.pdf).

El sistema corre en un cluster de Kubernetes creado con kind, con tres
nodos: uno de control y dos trabajadores. Cada microservicio es un
Deployment con 3 replicas, repartidas entre los nodos.

| Requisito | Como se cumple |
|---|---|
| Cluster de Kubernetes | kind, 3 nodos. Definido en `k8s/kind-cluster.yaml` |
| 3 microservicios con 3 replicas | Un Deployment por servicio con `replicas: 3`. El ReplicaSet de cada uno repone los pods que se caigan |
| Comunicacion con mTLS | Linkerd inyecta un proxy en cada pod. Los proxies se autentican con certificado por los dos lados y cifran todo el trafico entre pods |
| Logs | JSON a la salida estandar, recolectados por Promtail y guardados en Loki |
| Metricas | Endpoint `/metrics` en cada pod, leido por Prometheus |
| Trazas | Propagacion W3C `traceparent` entre servicios y envio por OTLP a Jaeger |

Grafana junta las tres fuentes en un tablero. Como cada linea de log lleva el
`trace_id`, se puede saltar de un log a la traza completa de esa peticion.

### Que cambio respecto a Docker Compose

| Antes | Ahora |
|---|---|
| `usuarios-1`, `usuarios-2` y `usuarios-3` escritos a mano | Un Deployment con `replicas: 3` |
| Consul como registro de servicios | El Service de Kubernetes. Consul se retiro |
| Consul revisaba `/heartbeat` | Las probes de readiness y liveness revisan el mismo `/heartbeat` |
| nginx repartia entre las 3 instancias | nginx reenvia al Service y el reparto se hace dentro del cluster |
| Trafico sin cifrar entre contenedores | mTLS entre todos los pods |
| Logs de texto | Logs JSON, metricas y trazas |

nginx se conserva como gateway: sigue siendo la unica entrada al backend.
Kafka no se desplego en el cluster por limites de memoria; el codigo que
publica eventos sigue en los servicios y tolera su ausencia.

### Como correrlo

Requisitos: Docker Desktop con al menos 6 GB de memoria, `kind`, `kubectl` y
el CLI de `linkerd`. Los tres scripts se corren en orden y se pueden repetir:

```bash
./k8s/levantar.sh          # cluster, imagenes y aplicacion
./k8s/linkerd.sh           # service mesh y mTLS
./k8s/observabilidad.sh    # Jaeger, Prometheus, Loki, Promtail y Grafana
```

| Que | Donde |
|---|---|
| Frontend | <http://localhost:3000> |
| API (gateway nginx) | <http://localhost:8000> |
| Grafana | <http://localhost:8000/grafana/> |
| Jaeger | <http://localhost:8000/jaeger/> |
| gRPC | `127.0.0.1:9001` usuarios, `9002` tareas, `9003` categorias |

Para borrar todo: `kind delete cluster --name distribuidos`.

### Como probarlo

```bash
# Los pods, y en que nodo quedo cada uno
kubectl -n distribuidos get pods -o wide

# Que el trafico entre servicios va cifrado
linkerd viz edges deployment -n distribuidos

# Trafico, tasa de exito y latencia por servicio, medidos por el mesh
linkerd viz stat deploy -n distribuidos

# El cluster se cura solo: se borran los pods y el ReplicaSet los repone
kubectl -n distribuidos delete pod -l app=usuarios --wait=false
kubectl -n distribuidos get pods -l app=usuarios

# Metricas de un pod
kubectl -n distribuidos exec deploy/usuarios -c usuarios -- wget -qO- localhost:8080/metrics

# Logs en JSON
kubectl -n distribuidos logs -l app=usuarios -c usuarios --tail=5

# Comunicacion entre servicios por gRPC (tareas llama a usuarios y categorias)
grpcurl -plaintext 127.0.0.1:9002 list
grpcurl -plaintext 127.0.0.1:9002 tareas.Tareas/Resumen
```

Para gRPC se usa `127.0.0.1` y no `localhost`. kind abre los puertos solo en
IPv4, y en macOS `localhost` se resuelve primero a la direccion IPv6 `::1`. El
navegador reintenta solo por IPv4 cuando falla; grpcurl no, y la conexion se
rechaza.

En la respuesta del resumen pueden faltar los conteos. No es un error: en
protobuf los campos con valor cero no se transmiten, y grpcurl no imprime lo
que no llego. Con datos en la base aparecen.

### Salida de las pruebas

Trafico cifrado entre servicios (`linkerd viz edges`):

```
SRC          DST          SRC_NS         DST_NS         SECURED
categorias   postgres     distribuidos   distribuidos   √
nginx        categorias   distribuidos   distribuidos   √
nginx        tareas       distribuidos   distribuidos   √
nginx        usuarios     distribuidos   distribuidos   √
tareas       categorias   distribuidos   distribuidos   √
tareas       postgres     distribuidos   distribuidos   √
tareas       usuarios     distribuidos   distribuidos   √
usuarios     postgres     distribuidos   distribuidos   √
```

Prometheus guardando metricas de los tres servicios:

```
{"metric":{"servicio":"usuarios"},"value":[1795663539.657,"20"]}
{"metric":{"servicio":"categorias"},"value":[1795663539.657,"20"]}
{"metric":{"servicio":"tareas"},"value":[1795663539.657,"25"]}
```

Jaeger recibiendo trazas de los tres:

```
{"data":["tareas","usuarios","categorias"],"total":3}
```

Una sola peticion a `/tareas/resumen`, vista en los logs de Loki: tres
servicios, tres pods y el mismo `trace_id`.

```
tareas      tareas-6fdb8565cc-gfskd         GET /tareas/resumen -> 200   trace=eb8ab5f0231ef61e1ada543065a2244c
categorias  categorias-55f99d5499-4mbwp     /categorias.Categorias/Contar  trace=eb8ab5f0231ef61e1ada543065a2244c
usuarios    usuarios-6ddbfbb54-gztp7        /usuarios.Usuarios/Contar      trace=eb8ab5f0231ef61e1ada543065a2244c
```

### Archivos de la entrega final

```
k8s/
├── kind-cluster.yaml        el cluster: 3 nodos y puertos hacia la maquina
├── levantar.sh              script 1
├── linkerd.sh               script 2
├── observabilidad.sh        script 3
├── manifiestos/
│   ├── 00-namespace.yaml    namespace con la marca que activa Linkerd
│   ├── 01-config.yaml       ConfigMap y Secret
│   ├── 02-postgres.yaml     base de datos con volumen persistente
│   ├── 03-usuarios.yaml     Deployment de 3 replicas, probes y Service
│   ├── 04-tareas.yaml       idem
│   ├── 05-categorias.yaml   idem
│   ├── 06-nginx.yaml        gateway; su configuracion va en un ConfigMap
│   └── 07-frontend.yaml
└── observabilidad/          Jaeger, Prometheus, Loki, Promtail y Grafana

servicio-*/observabilidad.go los tres pilares, escritos con la libreria estandar
doc/                         el PDF y los diagramas
```

Lo que sigue en este README documenta las entregas 1 a 4, con Docker Compose.
Esos archivos (`docker-compose.yml`, `setup.sh` y la carpeta `nginx/`) se
conservan, pero el cluster no los usa: la configuracion de nginx que corre en
Kubernetes esta en `k8s/manifiestos/06-nginx.yaml`.

## Arquitectura con Docker Compose (entregas 1 a 4)

```
                       navegador
                           |
                    frontend (nginx)
                    localhost:3000
                           |
                  nginx (reverse proxy,
                  gateway y load balancer)
                    localhost:8000
                           |
        +------------------+------------------+
        |                  |                  |
   usuarios-1/2/3     tareas-1/2/3     categorias-1/2/3
        |                  |                  |
        +------------------+------------------+
                           |
                     PostgreSQL

   Consul (localhost:8500) registra las 9 instancias
   y les hace health check cada 10 segundos.

   Kafka recibe los eventos que publican los servicios:

        usuarios-*  ->  usuarios.eventos    \\
        tareas-*    ->  tareas.eventos       >--> auditoria
        categorias-* -> categorias.eventos  //
```

Cada instancia escucha en dos puertos: 8080 para HTTP y 9090 para gRPC.
nginx balancea los dos protocolos.

| Puerto en el host | Protocolo | Destino |
|---|---|---|
| 3000 | HTTP | frontend |
| 8000 | HTTP  | las 9 instancias, segun la ruta |
| 9001 | gRPC  | las 3 instancias de usuarios |
| 9002 | gRPC  | las 3 instancias de tareas |
| 9003 | gRPC  | las 3 instancias de categorias |
| 8500 | HTTP  | interfaz de Consul |

Kafka y el servicio de auditoria no exponen puerto al host: solo se usan
desde la red interna. La auditoria se consulta por nginx, en `/eventos`.

Catorce contenedores. Solo tres exponen puerto al exterior: el frontend
(3000), nginx (8000) y la interfaz de Consul (8500). Los nueve servicios y la
base de datos solo se alcanzan por la red interna de Docker, usando el nombre
del contenedor como hostname.

## Modulos

### Frontend
HTML, CSS y JavaScript servidos por nginx, en su propio contenedor. Solo
conoce la direccion del proxy, nunca llama a un servicio directamente.
Muestra que instancia respondio cada peticion leyendo el header
`X-Instancia`, y tiene un boton que dispara nueve peticiones seguidas para
ver el round robin en accion. El panel de registro de servicios se construye
consultando la API de Consul a traves de nginx.

### Backend (3 servicios)
Cada servicio corre en su propio contenedor, con su propia imagen, y expone
un CRUD completo:

| Servicio   | Ruta          | Campos                    |
|------------|---------------|---------------------------|
| usuarios   | `/usuarios`   | id, nombre, email         |
| tareas     | `/tareas`     | id, titulo, completada    |
| categorias | `/categorias` | id, nombre, color         |

Cada uno corre en tres instancias. Los tres se conectan a la misma base
PostgreSQL, cada uno a su propia tabla, que se crea sola al arrancar.

**Patron de diseno: Repository.** El archivo `store.go` de cada servicio
concentra todo el acceso a la base de datos. Los handlers HTTP de `main.go`
nunca escriben SQL: le piden los datos al repositorio.

Los servicios son stateless: no guardan nada en memoria entre peticiones.
Todo el estado vive en PostgreSQL, y por eso las tres instancias de un
servicio son intercambiables.

### Service discovery: Consul

Consul corre en su propio contenedor y es el registro de servicios.

**Registro.** Al arrancar, cada instancia se da de alta sola llamando a la
API de Consul (`PUT /v1/agent/service/register`). Manda su ID, el nombre del
servicio al que pertenece, su direccion y su puerto. El codigo esta en
`consul.go` de cada servicio, en la funcion `registrarEnConsul`.

**Health check.** En el mismo registro, la instancia le dice a Consul donde
esta su endpoint de salud. Consul llama a `http://<instancia>:8080/heartbeat`
cada 10 segundos con un timeout de 2 segundos, y marca la instancia como
`passing` o `critical`. Si una instancia lleva mas de un minuto en estado
critico, Consul la borra del registro sola.

**Borrado.** Al detener el contenedor, Docker manda SIGTERM. La instancia
atrapa esa senal, llama a `PUT /v1/agent/service/deregister/<id>` y despues
sale. El codigo esta en las funciones `esperarApagado` y `borrarDeConsul`.

La diferencia con la entrega anterior: antes el registro era un archivo
estatico que habia que editar a mano y reiniciar el middleware. Ahora las
instancias aparecen y desaparecen del registro solas.

El registro se puede ver en la interfaz de Consul en <http://localhost:8500>,
o en JSON en `http://localhost:8000/consul/v1/health/service/usuarios`.

### Reverse proxy, gateway y load balancer: nginx

nginx corre en su propio contenedor y es la unica puerta de entrada al
backend. Toda la configuracion esta en `nginx/nginx.conf`.

**Reverse proxy.** Recibe la peticion del navegador y la reenvia al backend
con `proxy_pass`. El cliente nunca sabe con que contenedor hablo.

**Gateway / enrutamiento.** El primer segmento de la ruta decide el servicio.
`/usuarios/3` entra al bloque `location /usuarios` y se va al upstream de
usuarios. Ademas expone `/consul/` para que el frontend pueda consultar el
registro sin hablar con Consul directamente.

**Load balancing.** Cada servicio tiene un bloque `upstream` con sus tres
instancias. nginx reparte entre ellas con round robin, que es su algoritmo
por defecto. Con `max_fails=1` y `fail_timeout=10s`, si una instancia falla
una peticion nginx deja de mandarle trafico durante diez segundos.

### Script de automatizacion
`setup.sh` verifica las dependencias, construye las imagenes, levanta los
catorce contenedores y hace una prueba de humo contra Consul y los tres
servicios.

### gRPC y protobuf

Cada servicio expone dos APIs sobre los mismos datos: la HTTP en el puerto
8080, que usa el navegador, y la gRPC en el 9090, que usan los otros
servicios y las pruebas con grpcurl.

**Los contratos** estan en la carpeta `proto/`, uno por servicio. Ahi se
definen los mensajes y los metodos. De esos archivos se genera el codigo Go
del servidor y del cliente con `protoc`; el codigo generado vive en
`pb/` dentro de cada servicio y esta versionado en el repo. Para
regenerarlo esta `generar-proto.sh`.

Los metodos comunes a los tres servicios son `Listar`, `Obtener` y
`Contar`. Todas las respuestas incluyen un campo `instancia` con el nombre
del contenedor que contesto, igual que el header `X-Instancia` del lado
HTTP, para poder ver el balanceo.

**Comunicacion entre servicios.** El servicio de tareas expone ademas el
metodo `Resumen`, que es la unica operacion que necesita datos de mas de un
servicio. Para contestarlo, tareas llama por gRPC a `usuarios.Contar` y a
`categorias.Contar`. El codigo del cliente esta en
`servicio-tareas/clientes.go`.

**Comunicacion entre el load balancer y los servicios.** Esas llamadas no
van directo a una instancia: van a nginx, que escoge una de las tres por
round robin. Por eso las direcciones en el compose son `nginx:9001` y
`nginx:9003`, no `usuarios-1` ni `categorias-2`. En nginx el reenvio se
hace con `grpc_pass` sobre HTTP/2, con un upstream por servicio.

La respuesta de `Resumen` trae tres campos de instancia: cual armo el
resumen y cual contesto cada llamada. Si repites la llamada varias veces,
esos nombres van rotando, que es la prueba de que el balanceo tambien
aplica al trafico gRPC.

El frontend tiene un boton **Resumen por gRPC** que muestra ese resultado.
El navegador no habla gRPC, asi que llama al endpoint HTTP
`/tareas/resumen`, y es el servicio de tareas el que hace las llamadas gRPC.

## Pruebas con grpcurl

grpcurl descubre los metodos por reflexion, que esta activada en los tres
servicios, asi que no hace falta pasarle los archivos `.proto`.

Si no tienes grpcurl instalado, esta forma no requiere instalar nada:

```bash
alias grpcurl='docker run --rm --network proyecto-distribuido_default fullstorydev/grpcurl:latest'
```

Con ese alias, usa `nginx` en lugar de `localhost` en los comandos de
abajo, porque grpcurl corre dentro de la red de Docker.

Con Homebrew: `brew install grpcurl`, y entonces los comandos van tal cual.

```bash
# Descubrir que servicios gRPC hay detras de cada puerto
grpcurl -plaintext localhost:9001 list
grpcurl -plaintext localhost:9002 list
grpcurl -plaintext localhost:9003 list

# Ver los metodos y los mensajes de un servicio
grpcurl -plaintext localhost:9001 describe usuarios.Usuarios
grpcurl -plaintext localhost:9001 describe usuarios.ListarResponse

# Llamar a los metodos de usuarios
grpcurl -plaintext -d '{}' localhost:9001 usuarios.Usuarios/Listar
grpcurl -plaintext -d '{}' localhost:9001 usuarios.Usuarios/Contar
grpcurl -plaintext -d '{"id": 1}' localhost:9001 usuarios.Usuarios/Obtener

# Llamar a los metodos de categorias
grpcurl -plaintext -d '{}' localhost:9003 categorias.Categorias/Contar

# Llamar a los metodos de tareas
grpcurl -plaintext -d '{}' localhost:9002 tareas.Tareas/Listar
grpcurl -plaintext -d '{}' localhost:9002 tareas.Tareas/Contar

# El resumen: esta llamada hace que tareas llame por gRPC a usuarios y a
# categorias pasando por el balanceador
grpcurl -plaintext -d '{}' localhost:9002 tareas.Tareas/Resumen

# Repetirla varias veces deja ver el round robin sobre gRPC:
# los campos de instancia van cambiando
for i in 1 2 3 4 5 6; do
  grpcurl -plaintext -d '{}' localhost:9002 tareas.Tareas/Resumen
done
```

### Salida de las pruebas

Pruebas corridas el 21 de octubre de 2026, con el sistema levantado y la
base con 6 usuarios, 8 tareas y 4 categorias.

**1. Descubrimiento por reflexion.** Confirma que el servicio gRPC esta
expuesto detras del balanceador y que la reflexion funciona.

```
$ grpcurl -plaintext nginx:9001 list
grpc.reflection.v1.ServerReflection
grpc.reflection.v1alpha.ServerReflection
usuarios.Usuarios
```

**2. Llamada a un metodo.** El campo `instancia` dice que contenedor
contesto, igual que el header `X-Instancia` del lado HTTP.

```
$ grpcurl -plaintext -d '{}' nginx:9001 usuarios.Usuarios/Contar
{
  "total": 6,
  "instancia": "usuarios-1"
}
```

**3. Comunicacion entre servicios.** Esta llamada llega a una instancia de
tareas, que a su vez llama por gRPC a usuarios y a categorias a traves del
balanceador.

```
$ grpcurl -plaintext -d '{}' nginx:9002 tareas.Tareas/Resumen
{
  "usuarios": 6,
  "tareas": 8,
  "categorias": 4,
  "instancia": "tareas-2",
  "instanciaUsuarios": "usuarios-2",
  "instanciaCategorias": "categorias-2"
}
```

**4. Balanceo sobre gRPC.** La misma consulta hecha antes por HTTP
(`GET /tareas/resumen`) habia caido en `tareas-1`, `usuarios-1` y
`categorias-1`. La llamada gRPC de arriba, hecha despues, cayo en las tres
instancias numero 2. Los contadores de round robin de nginx avanzaron entre
una y otra, lo que confirma que el balanceo aplica igual al trafico gRPC que
al HTTP, y que las llamadas entre servicios tambien pasan por el
balanceador.

```
$ curl -s http://localhost:8000/tareas/resumen
{"usuarios":6,"tareas":8,"categorias":4,"instancia":"tareas-1",
 "instancia_usuarios":"usuarios-1","instancia_categorias":"categorias-1"}
```

Nota: grpcurl imprime los nombres de campo en lowerCamelCase
(`instanciaUsuarios`) porque asi los serializa protobuf a JSON. En el
`.proto` el campo se llama `instancia_usuarios`.

Si no tienes grpcurl instalado, los comandos de arriba se corrieron asi:

```bash
docker run --rm --network proyecto-distribuido_default \
  fullstorydev/grpcurl:latest -plaintext nginx:9001 list
```


### Cola de mensajeria: Apache Kafka

Kafka corre en su propio contenedor, en modo KRaft, que es un solo nodo
haciendo de broker y de controlador sin necesidad de Zookeeper.

**Los topicos.** Hay uno por servicio, cada uno con tres particiones:

| Topico | Lo publica | Que lleva |
|---|---|---|
| `usuarios.eventos`   | las 3 instancias de usuarios   | altas, cambios y bajas de usuarios |
| `tareas.eventos`     | las 3 instancias de tareas     | altas, cambios y bajas de tareas |
| `categorias.eventos` | las 3 instancias de categorias | altas, cambios y bajas de categorias |

Son tres particiones porque hay tres instancias publicando en cada topico.
Los topicos los crea el servicio de auditoria al arrancar.

**El productor** esta en `eventos.go` de cada servicio. Cada vez que un
handler crea, actualiza o borra un registro, publica un mensaje JSON en el
topico de su servicio:

```json
{
  "servicio": "usuarios",
  "accion": "creado",
  "id": 7,
  "detalle": "Emiliano",
  "instancia": "usuarios-2",
  "momento": "2026-10-23T18:04:11Z"
}
```

Lo que hace que sea **asincrono** es que la publicacion ocurre en una
goroutine aparte: la peticion HTTP del usuario ya recibio su respuesta
cuando el mensaje sale hacia Kafka. Si Kafka estuviera caido, el CRUD
seguiria funcionando y solo se registraria el error en el log. Por eso los
servicios no declaran `depends_on` sobre Kafka: no lo necesitan para
arrancar.

La llave del mensaje es el id del registro, con un balanceador `Hash`. Eso
manda todos los eventos de un mismo registro a la misma particion, donde
Kafka garantiza el orden. Asi un "creado" nunca llega despues de su
"borrado".

**El consumidor** es un servicio nuevo, `servicio-auditoria`. No tiene base
de datos ni CRUD: esta suscrito a los tres topicos con el grupo de
consumidores `auditoria` y guarda en memoria los ultimos cien eventos. Los
expone en `GET /eventos`, que es lo que muestra el boton **Eventos de
Kafka** del frontend.

Como usa un grupo de consumidores, Kafka lleva el control de hasta donde
leyo. Si la auditoria se reinicia, retoma donde se quedo en vez de volver a
procesar todo.

**Por que esto importa en un sistema distribuido.** El productor y el
consumidor no se conocen. Los servicios no saben que existe la auditoria, y
si manana se agregan dos consumidores mas, nadie toca el codigo de los
servicios. Eso es desacoplamiento, y es lo que una llamada gRPC o HTTP no
da, porque ahi el que llama tiene que saber a quien llama y esperar a que
conteste.

## Pruebas de Kafka

```bash
# Los tres topicos existen
docker compose exec kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --list

# Detalle de un topico: particiones y replicas
docker compose exec kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --describe --topic usuarios.eventos

# Ver los mensajes que ya pasaron por una cola
docker compose exec kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server kafka:9092 --topic usuarios.eventos --from-beginning

# Crear algo y ver el evento aparecer
curl -X POST http://localhost:8000/usuarios \
  -H "Content-Type: application/json" \
  -d '{"nombre":"Prueba Kafka","email":"kafka@up.edu.mx"}'

# Lo que consumio la auditoria
curl -s http://localhost:8000/eventos

# El grupo de consumidores y su lag
docker compose exec kafka /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server kafka:9092 --describe --group auditoria

# Ver el consumo en vivo
docker compose logs -f auditoria
```

### Salida de las pruebas de Kafka

Pruebas corridas el 26 de octubre de 2026.

**1. Kafka y el consumidor arriba.**

```
$ docker compose ps
NAME                               STATUS
proyecto-distribuido-kafka-1       Up 56 seconds (healthy)
proyecto-distribuido-auditoria-1   Up 47 seconds
```

**2. Los tres topicos existen.** `__consumer_offsets` lo crea Kafka solo
para llevar el control de los grupos de consumidores.

```
$ docker compose exec kafka /opt/kafka/bin/kafka-topics.sh \
    --bootstrap-server kafka:9092 --list
__consumer_offsets
categorias.eventos
tareas.eventos
usuarios.eventos
```

**3. Publicar un evento.** Se crea un usuario por la API HTTP normal. El
servicio responde de inmediato; la publicacion en Kafka ocurre aparte.

```
$ curl -X POST http://localhost:8000/usuarios \
    -H "Content-Type: application/json" \
    -d '{"nombre":"Prueba Kafka","email":"kafka@up.edu.mx"}'
{"id":7,"nombre":"Prueba Kafka","email":"kafka@up.edu.mx"}
```

**4. El consumidor ya lo tenia.** Tres segundos despues, el evento aparece
en la auditoria, con el topico y la particion de donde salio.

```
$ curl -s http://localhost:8000/eventos
[{"servicio":"usuarios","accion":"creado","id":7,"detalle":"Prueba Kafka",
  "instancia":"usuarios-1","momento":"2026-10-26T14:04:52.338293004Z",
  "topico":"usuarios.eventos","particion":0}]
```

El campo `instancia` dice que contenedor publico el evento y el campo
`particion` a que particion del topico le toco, segun la llave del mensaje.



## Como correr la version con Docker Compose

Requisito unico: Docker Desktop instalado y corriendo.

```bash
./setup.sh
```

Si prefieres hacerlo a mano:

```bash
docker compose build
docker compose up -d
```

Luego abre <http://localhost:3000>.

## Como probar la version con Docker Compose

```bash
# Registro de servicios en Consul, con el estado de cada instancia
curl http://localhost:8000/consul/v1/health/service/usuarios

# Round robin de nginx: fijate en el header X-Instancia, va rotando
curl -i http://localhost:8000/usuarios
curl -i http://localhost:8000/usuarios
curl -i http://localhost:8000/usuarios

# Crear
curl -X POST http://localhost:8000/usuarios \
  -H "Content-Type: application/json" \
  -d '{"nombre":"Emiliano","email":"emiliano@up.edu.mx"}'

curl -X POST http://localhost:8000/tareas \
  -H "Content-Type: application/json" \
  -d '{"titulo":"Entregar proyecto","completada":false}'

curl -X POST http://localhost:8000/categorias \
  -H "Content-Type: application/json" \
  -d '{"nombre":"Escuela","color":"azul"}'

# Borrado del registro: al detener la instancia se borra sola de Consul
docker compose stop usuarios-2
curl http://localhost:8000/consul/v1/health/service/usuarios

# Y al levantarla se vuelve a registrar sola
docker compose start usuarios-2
sleep 5
curl http://localhost:8000/consul/v1/health/service/usuarios
```

## Comandos utiles

```bash
docker compose ps              # ver los contenedores
docker compose logs -f nginx   # ver el balanceo en vivo
docker compose logs -f consul  # ver los registros y bajas
docker compose down            # apagar
docker compose down -v         # apagar y borrar la base de datos
```

## Estructura

```
proyecto-distribuido/
├── docker-compose.yml
├── setup.sh
├── generar-proto.sh    regenera el codigo Go desde los .proto
├── README.md
├── proto/              contratos protobuf, uno por servicio
│   ├── usuarios.proto
│   ├── tareas.proto
│   └── categorias.proto
├── frontend/
│   ├── index.html
│   ├── estilos.css
│   ├── app.js
│   └── Dockerfile
├── nginx/
│   ├── nginx.conf      upstreams HTTP y gRPC, round robin, enrutamiento
│   └── Dockerfile
├── servicio-usuarios/
│   ├── main.go         handlers HTTP y heartbeat
│   ├── store.go        repositorio (acceso a datos)
│   ├── consul.go       registro, health check y borrado en Consul
│   ├── grpcserver.go   servidor gRPC
│   ├── eventos.go      productor de Kafka
│   ├── pb/             codigo generado desde los .proto
│   ├── go.mod
│   └── Dockerfile
├── servicio-tareas/
│   ├── clientes.go     cliente gRPC hacia usuarios y categorias
│   └── ...             igual que usuarios, mas el metodo Resumen
├── servicio-categorias/
└── servicio-auditoria/
    ├── main.go         consumidor de los tres topicos de Kafka
    ├── go.mod
    └── Dockerfile
```

## Limitaciones conocidas

La base de datos es un punto unico de falla: los tres servicios dependen de
una sola replica de PostgreSQL. Se resolveria con replicacion o con un
operador de Postgres para Kubernetes.

Las trazas se guardan en memoria en Jaeger y se pierden si se reinicia.

El cliente gRPC de `clientes.go` abre una conexion nueva en cada llamada.
Para produccion convendria mantener las conexiones abiertas y reutilizarlas,
porque gRPC esta disenado para eso.

Kafka y el servicio de auditoria no se desplegaron en el cluster por limites
de memoria de la maquina. Siguen funcionando en la version con Docker Compose.
