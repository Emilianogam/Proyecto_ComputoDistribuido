#!/bin/bash
# Instala los tres pilares de la observabilidad en el cluster.
#
#   METRICAS  Prometheus lee el /metrics de cada pod cada 10 segundos.
#   LOGS      Promtail recoge la salida JSON de los pods y la manda a Loki.
#   TRAZAS    los servicios mandan spans por OTLP a Jaeger.
#
# Grafana los junta en una sola pantalla.
#
# Uso:   ./k8s/observabilidad.sh
#
# Hay que haber corrido antes ./k8s/levantar.sh

set -e

NS=distribuidos
NSOBS=observabilidad
RAIZ="$(cd "$(dirname "$0")/.." && pwd)"

echo "=============================================="
echo " Observabilidad: logs, metricas y trazas"
echo "=============================================="
echo ""

# --- 1. Comprobar que las imagenes existan ---
# docker manifest inspect pregunta al registro si el tag existe, sin bajar
# la imagen. Mejor enterarse aqui que con un pod en ImagePullBackOff.

echo "[1/5] Comprobando que las imagenes existan..."

falta=0
for img in \
  jaegertracing/all-in-one:1.62.0 \
  prom/prometheus:v3.0.1 \
  grafana/loki:3.3.0 \
  grafana/promtail:3.3.0 \
  grafana/grafana:11.4.0
do
  if docker manifest inspect "$img" > /dev/null 2>&1; then
    echo "      $img  OK"
  else
    echo "      $img  NO EXISTE"
    falta=1
  fi
done

if [ "$falta" = "1" ]; then
  echo ""
  echo "Alguna imagen no existe con ese tag. Pasale esta salida a Claude."
  exit 1
fi
echo ""

# --- 2. Reconstruir los servicios con la observabilidad dentro ---

echo "[2/5] Reconstruyendo las imagenes de los servicios..."

docker build -q -t proyecto/usuarios:v1   "$RAIZ/servicio-usuarios"   > /dev/null
docker build -q -t proyecto/tareas:v1     "$RAIZ/servicio-tareas"     > /dev/null
docker build -q -t proyecto/categorias:v1 "$RAIZ/servicio-categorias" > /dev/null
echo "      imagenes construidas"

kind load docker-image --name "$NS" \
  proyecto/usuarios:v1 proyecto/tareas:v1 proyecto/categorias:v1 > /dev/null
echo "      cargadas al cluster"
echo ""

# --- 3. Desplegar las herramientas ---

echo "[3/5] Desplegando Jaeger, Prometheus, Loki, Promtail y Grafana..."
kubectl apply -f "$RAIZ/k8s/observabilidad/"
echo ""

echo "      Esperando a que esten listas (la primera vez baja las imagenes)..."
for d in jaeger prometheus loki grafana; do
  kubectl -n "$NSOBS" rollout status deployment/$d --timeout=300s
done
kubectl -n "$NSOBS" rollout status daemonset/promtail --timeout=300s
echo ""

# --- 4. Reaplicar la aplicacion y reiniciarla ---
# Los manifiestos cambiaron (anotaciones de Prometheus, rutas nuevas en
# nginx) y las imagenes de los servicios son nuevas.

echo "[4/5] Actualizando la aplicacion..."
kubectl apply -f "$RAIZ/k8s/manifiestos/"
kubectl -n "$NS" rollout restart deployment/usuarios deployment/tareas deployment/categorias deployment/nginx

for d in usuarios tareas categorias nginx; do
  kubectl -n "$NS" rollout status deployment/$d --timeout=240s
done
echo ""

# --- 5. Generar trafico y comprobar ---

echo "[5/5] Generando trafico para que haya algo que ver..."
for i in $(seq 1 20); do
  curl -s -o /dev/null "http://localhost:8000/usuarios"       || true
  curl -s -o /dev/null "http://localhost:8000/tareas"         || true
  curl -s -o /dev/null "http://localhost:8000/categorias"     || true
done
for i in $(seq 1 5); do
  curl -s -o /dev/null "http://localhost:8000/tareas/resumen" || true
done
echo "      trafico generado, esperando a que se propague..."
sleep 20
echo ""

echo "      METRICAS: series que esta guardando Prometheus"
kubectl -n "$NSOBS" exec deploy/prometheus -c prometheus -- \
  wget -qO- 'http://localhost:9090/api/v1/query?query=sum%20by%20(servicio)%20(peticiones_http_total)' 2>/dev/null \
  | head -c 400
echo ""
echo ""

echo "      TRAZAS: servicios que ya reportaron spans a Jaeger"
kubectl -n "$NSOBS" exec deploy/jaeger -- \
  wget -qO- 'http://localhost:16686/jaeger/api/services' 2>/dev/null | head -c 300
echo ""
echo ""

echo "=============================================="
echo " Listo."
echo ""
echo " Grafana (todo junto):  http://localhost:8000/grafana/"
echo " Jaeger (trazas):       http://localhost:8000/jaeger/"
echo " Frontend:              http://localhost:3000"
echo ""
echo " Metricas de un pod:    kubectl -n $NS exec deploy/usuarios -c usuarios -- wget -qO- localhost:8080/metrics"
echo " Logs en JSON:          kubectl -n $NS logs -l app=usuarios -c usuarios --tail=5"
echo "=============================================="
