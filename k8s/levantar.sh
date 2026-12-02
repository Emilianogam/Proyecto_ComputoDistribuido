#!/bin/bash
# Script de automatizacion del despliegue en Kubernetes.
#
# Hace todo de principio a fin: verifica las herramientas, crea el cluster
# de kind, construye las imagenes, las carga al cluster, aplica los
# manifiestos, espera a que todo este listo y hace una prueba.
#
# Uso:   ./k8s/levantar.sh
#
# Se puede volver a correr las veces que haga falta. Si el cluster ya existe
# no lo vuelve a crear, solo reconstruye y reaplica.

set -e

CLUSTER=distribuidos
NS=distribuidos
RAIZ="$(cd "$(dirname "$0")/.." && pwd)"

echo "=============================================="
echo " Gestor de tareas - despliegue en Kubernetes"
echo "=============================================="
echo ""

# --- 1. Verificar herramientas ---

echo "[1/6] Verificando herramientas..."

falta=0
for h in docker kind kubectl; do
  if ! command -v $h > /dev/null; then
    echo "      FALTA: $h"
    falta=1
  else
    echo "      $h OK"
  fi
done

if [ "$falta" = "1" ]; then
  echo ""
  echo "Instala lo que falte con:  brew install kind kubernetes-cli"
  echo "Docker se instala desde:   https://www.docker.com/products/docker-desktop"
  exit 1
fi

if ! docker info > /dev/null 2>&1; then
  echo "ERROR: Docker esta instalado pero el demonio no esta corriendo."
  echo "Abre Docker Desktop y vuelve a correr este script."
  exit 1
fi
echo ""

# --- 2. Crear el cluster ---

echo "[2/6] Cluster de kind..."

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  echo "      El cluster '$CLUSTER' ya existe, se reutiliza."
else
  echo "      Creando el cluster (tarda 1-2 minutos la primera vez)..."
  kind create cluster --config "$RAIZ/k8s/kind-cluster.yaml"
fi

kubectl cluster-info --context "kind-$CLUSTER" > /dev/null
echo "      Nodos:"
kubectl get nodes --no-headers | awk '{print "        " $1 "  " $2 "  " $3}'
echo ""

# --- 3. Construir las imagenes ---
# Se construyen en la Mac, con el Docker de siempre. Cada servicio baja sus
# dependencias de Go dentro de su propia imagen.

echo "[3/6] Construyendo las imagenes (la primera vez tarda varios minutos)..."

docker build -q -t proyecto/usuarios:v1    "$RAIZ/servicio-usuarios"   > /dev/null
echo "      proyecto/usuarios:v1    listo"
docker build -q -t proyecto/tareas:v1      "$RAIZ/servicio-tareas"     > /dev/null
echo "      proyecto/tareas:v1      listo"
docker build -q -t proyecto/categorias:v1  "$RAIZ/servicio-categorias" > /dev/null
echo "      proyecto/categorias:v1  listo"
docker build -q -t proyecto/frontend:v1    "$RAIZ/frontend"            > /dev/null
echo "      proyecto/frontend:v1    listo"
echo ""

# --- 4. Cargar las imagenes al cluster ---
# Los nodos de kind son contenedores con su propio almacen de imagenes. No
# ven las imagenes de la Mac, hay que metérselas.

echo "[4/6] Cargando las imagenes a los nodos del cluster..."
kind load docker-image --name "$CLUSTER" \
  proyecto/usuarios:v1 \
  proyecto/tareas:v1 \
  proyecto/categorias:v1 \
  proyecto/frontend:v1 > /dev/null
echo "      imagenes de la aplicacion cargadas"

# Las imagenes de terceros (postgres y nginx) no se precargan. "kind load"
# falla con imagenes multiplataforma, y de todas formas el cluster las baja
# solo de Docker Hub la primera vez que las necesita.
echo "      postgres y nginx las baja el cluster por su cuenta"
echo ""

# --- 5. Aplicar los manifiestos ---

echo "[5/6] Aplicando los manifiestos..."
kubectl apply -f "$RAIZ/k8s/manifiestos/"
echo ""

echo "      Esperando a que los pods esten listos..."
kubectl -n "$NS" rollout status deployment/postgres   --timeout=180s
kubectl -n "$NS" rollout status deployment/usuarios   --timeout=180s
kubectl -n "$NS" rollout status deployment/tareas     --timeout=180s
kubectl -n "$NS" rollout status deployment/categorias --timeout=180s
kubectl -n "$NS" rollout status deployment/nginx      --timeout=120s
kubectl -n "$NS" rollout status deployment/frontend   --timeout=120s
echo ""

# --- 6. Prueba ---

echo "[6/6] Probando el sistema..."
echo ""

kubectl -n "$NS" get pods --no-headers \
  -o custom-columns='POD:.metadata.name,ESTADO:.status.phase,NODO:.spec.nodeName' \
  | awk '{printf "      %-30s %-10s %s\n", $1, $2, $3}'
echo ""

for servicio in usuarios tareas categorias; do
  codigo=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:8000/$servicio" || echo "000")
  if [ "$codigo" = "200" ]; then
    echo "      /$servicio   OK ($codigo)"
  else
    echo "      /$servicio   FALLO ($codigo)"
  fi
done

echo ""
echo "      Reparto del cluster sobre /usuarios:"
for i in 1 2 3 4 5 6; do
  pod=$(curl -s -D - -o /dev/null "http://localhost:8000/usuarios" | grep -i "^X-Instancia" | tr -d '\r' | awk '{print $2}')
  echo "        peticion $i -> $pod"
done

echo ""
echo "=============================================="
echo " Listo."
echo ""
echo " Frontend:          http://localhost:3000"
echo " Gateway (nginx):   http://localhost:8000"
echo " gRPC usuarios:     localhost:9001"
echo " gRPC tareas:       localhost:9002"
echo " gRPC categorias:   localhost:9003"
echo ""
echo " Ver los pods:      kubectl -n $NS get pods -o wide"
echo " Ver un log:        kubectl -n $NS logs -l app=usuarios --tail=20"
echo " Escalar:           kubectl -n $NS scale deployment/usuarios --replicas=5"
echo " Borrar el cluster: kind delete cluster --name $CLUSTER"
echo "=============================================="
