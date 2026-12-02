#!/bin/bash
# Instala Linkerd en el cluster y activa el mTLS entre todos los pods.
#
# Que es Linkerd: un service mesh. Le pone a cada pod un contenedor extra
# al lado, un proxy, y hace que TODO el trafico del pod entre y salga por
# ese proxy. Los proxies se autentican entre ellos con certificados y cifran
# lo que mandan. El codigo de la aplicacion no cambia ni una linea; de hecho
# los servicios siguen creyendo que hablan en texto plano.
#
# Eso es el mTLS: TLS normal es que el cliente verifica al servidor, como en
# una pagina web. mTLS es mutuo, los dos lados presentan certificado y los
# dos verifican al otro. Nadie puede hacerse pasar por un servicio.
#
# Uso:   ./k8s/linkerd.sh
#
# Hay que haber corrido antes ./k8s/levantar.sh

set -e

NS=distribuidos
VERSION=edge-26.11.2
GATEWAY_API=v1.6.1

echo "=============================================="
echo " Linkerd: mTLS entre los microservicios"
echo "=============================================="
echo ""

# --- 1. Verificar el CLI ---

echo "[1/6] Verificando el CLI de linkerd..."

if ! command -v linkerd > /dev/null; then
  echo ""
  echo "No esta instalado. Bajalo con estos tres comandos:"
  echo ""
  echo "  curl -Lo /tmp/linkerd https://github.com/linkerd/linkerd2/releases/download/$VERSION/linkerd2-cli-$VERSION-darwin"
  echo "  chmod +x /tmp/linkerd"
  echo "  sudo mv /tmp/linkerd /usr/local/bin/linkerd"
  echo ""
  exit 1
fi

echo "      $(linkerd version --client --short 2>/dev/null || echo instalado)"
echo ""

# --- 2. Requisito previo: las CRDs de Gateway API ---
# Gateway API es el estandar nuevo de Kubernetes para describir rutas y
# politicas de trafico. Linkerd lo usa para sus propias politicas, asi que
# pide que esos tipos de objeto existan en el cluster antes de instalarse.
# Son solo definiciones, no corren ningun pod ni consumen memoria.

echo "[2/6] Instalando las CRDs de Gateway API y revisando el cluster..."

if kubectl get crd httproutes.gateway.networking.k8s.io > /dev/null 2>&1; then
  echo "      Las CRDs de Gateway API ya estaban."
else
  kubectl apply --server-side -f \
    "https://github.com/kubernetes-sigs/gateway-api/releases/download/$GATEWAY_API/standard-install.yaml"
fi
echo ""

linkerd check --pre
echo ""

# --- 3. Instalar el plano de control ---
# Se instala en dos pasos: primero los CRDs, que son tipos de objeto nuevos
# que Linkerd le agrega a Kubernetes, y luego el plano de control.
#
# El plano de control son tres piezas:
#   identity        emite los certificados de cada pod (la autoridad)
#   destination     le dice a cada proxy a que pods puede mandar trafico
#   proxy-injector  es quien mete el proxy en los pods al crearse

echo "[3/6] Instalando el plano de control de Linkerd..."

if kubectl get namespace linkerd > /dev/null 2>&1; then
  echo "      Ya estaba instalado, se reutiliza."
else
  linkerd install --crds | kubectl apply -f -
  linkerd install | kubectl apply -f -
fi

echo "      Esperando a que el plano de control este listo..."
linkerd check
echo ""

# --- 4. Instalar la extension de observabilidad ---
# linkerd viz trae Prometheus y un tablero. De aqui salen las metricas
# doradas (trafico, tasa de exito, latencia) y la vista que demuestra que
# el trafico va cifrado.

echo "[4/6] Instalando linkerd viz (metricas y tablero)..."

if kubectl get namespace linkerd-viz > /dev/null 2>&1; then
  echo "      Ya estaba instalado, se reutiliza."
else
  linkerd viz install | kubectl apply -f -
fi

linkerd viz check
echo ""

# --- 5. Inyectar los proxies ---
# El namespace ya trae la anotacion linkerd.io/inject: enabled, pero los pods
# que ya estaban corriendo nacieron antes de que Linkerd existiera. Hay que
# recrearlos para que les toque proxy.

echo "[5/6] Reiniciando los pods para que les entre el proxy..."
kubectl -n "$NS" rollout restart deployment

for d in postgres usuarios tareas categorias nginx frontend; do
  kubectl -n "$NS" rollout status deployment/$d --timeout=180s
done
echo ""

# --- 6. Comprobar el mTLS ---

echo "[6/6] Comprobando que el trafico va cifrado..."
echo ""

echo "      Pods (2/2 significa: contenedor de la app + proxy de Linkerd)"
kubectl -n "$NS" get pods -o custom-columns='POD:.metadata.name,LISTO:.status.containerStatuses[*].ready,NODO:.spec.nodeName' --no-headers \
  | awk '{printf "        %-30s %-14s %s\n", $1, $2, $3}'
echo ""

# Genera trafico para que haya algo que medir.
echo "      Generando trafico de prueba..."
for i in $(seq 1 15); do
  curl -s -o /dev/null "http://localhost:8000/usuarios"   || true
  curl -s -o /dev/null "http://localhost:8000/tareas"     || true
  curl -s -o /dev/null "http://localhost:8000/categorias" || true
done
curl -s -o /dev/null "http://localhost:8000/tareas/resumen" || true
sleep 5
echo ""

echo "      Conexiones entre servicios y si van cifradas:"
linkerd viz edges deployment -n "$NS" || true
echo ""

echo "=============================================="
echo " Listo."
echo ""
echo " Comprobar el mTLS:   linkerd viz edges deployment -n $NS"
echo " Metricas por pod:    linkerd viz stat pods -n $NS"
echo " Ver trafico en vivo: linkerd viz tap deploy/tareas -n $NS"
echo " Ver un certificado:  linkerd identity -n $NS \$(kubectl -n $NS get pod -l app=usuarios -o name | head -1 | cut -d/ -f2)"
echo " Tablero web:         linkerd viz dashboard"
echo "=============================================="
