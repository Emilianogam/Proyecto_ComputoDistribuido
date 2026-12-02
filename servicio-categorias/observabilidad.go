package main

// observabilidad.go implementa los tres pilares de la observabilidad:
// logs, metricas y trazas.
//
// Todo esta escrito con la libreria estandar de Go. No se usa el SDK de
// OpenTelemetry ni el cliente de Prometheus, pero si sus formatos y sus
// protocolos, que son los estandares de la industria:
//
//   LOGS      log/slog en formato JSON. Cada linea lleva el servicio, el
//             pod y el id de la traza, para poder cruzar un log con su traza.
//
//   METRICAS  un endpoint /metrics en el formato de texto de Prometheus.
//             Prometheus lo lee cada pocos segundos y guarda la serie.
//
//   TRAZAS    se arma un span por operacion y se mandan por OTLP sobre
//             HTTP/JSON a Jaeger. El contexto de la traza viaja entre
//             servicios en la cabecera traceparent del estandar W3C, tanto
//             en HTTP como en los metadatos de gRPC.
//
// La diferencia entre los tres: las metricas dicen CUANTO pasa, los logs
// dicen QUE paso en un punto, y las trazas dicen POR DONDE paso una sola
// peticion a lo largo de varios servicios.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// nombreServicio es el nombre logico del servicio, el mismo para sus tres
// replicas. instanciaID, en cambio, identifica al pod concreto.
var nombreServicio = "servicio"

// ---------------------------------------------------------------------------
// PILAR 1: LOGS
// ---------------------------------------------------------------------------
// slog escribe JSON a la salida estandar. En Kubernetes eso es lo correcto:
// el contenedor no escribe archivos de log, solo imprime, y el cluster se
// encarga de recogerlo. Asi el recolector de logs puede parsear los campos
// en lugar de adivinar con expresiones regulares.

var registro *slog.Logger

func arrancarLogs(servicio string) {
	nombreServicio = servicio

	registro = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})).With(
		slog.String("servicio", servicio),
		slog.String("instancia", instanciaID),
		slog.String("nodo", nodo),
	)

	// Hace que tambien las llamadas al paquete log de siempre
	// (log.Printf, repartido por todo el proyecto) salgan en JSON por
	// aqui. Sin esto quedarian como texto suelto y el recolector no les
	// podria sacar los campos.
	slog.SetDefault(registro)
}

// registrar escribe una linea de log atada a la traza en curso. El trace_id
// es lo que permite, viendo un log, saltar a la traza completa y al reves.
func registrar(ctx context.Context, mensaje string, args ...any) {
	if registro == nil {
		return
	}
	if s := spanDe(ctx); s != nil {
		args = append(args, slog.String("trace_id", s.TraceID))
	}
	registro.Info(mensaje, args...)
}

// ---------------------------------------------------------------------------
// PILAR 2: METRICAS
// ---------------------------------------------------------------------------
// Una metrica es un numero que solo sube (un contador) o que sube y baja
// (un medidor). No se guarda cada peticion, solo el acumulado, y por eso
// las metricas son baratas aunque haya mucho trafico.
//
// El formato de Prometheus es texto plano: una linea por serie, con sus
// etiquetas entre llaves y el valor al final.

var (
	candadoMetricas sync.Mutex

	// Clave de cada serie: "metodo|ruta|codigo". El valor es el acumulado.
	peticionesHTTP map[string]int64   = map[string]int64{}
	segundosHTTP   map[string]float64 = map[string]float64{}

	// Clave: nombre del metodo gRPC.
	peticionesGRPC map[string]int64   = map[string]int64{}
	segundosGRPC   map[string]float64 = map[string]float64{}

	// Medidor: peticiones que se estan atendiendo en este momento.
	enCurso int64
)

func anotarHTTP(metodo, ruta string, codigo int, duracion time.Duration) {
	clave := fmt.Sprintf("%s|%s|%d", metodo, ruta, codigo)

	candadoMetricas.Lock()
	defer candadoMetricas.Unlock()

	peticionesHTTP[clave]++
	segundosHTTP[clave] += duracion.Seconds()
}

func anotarGRPC(metodo string, duracion time.Duration) {
	candadoMetricas.Lock()
	defer candadoMetricas.Unlock()

	peticionesGRPC[metodo]++
	segundosGRPC[metodo] += duracion.Seconds()
}

// metricasHandler escribe el estado actual de los contadores en el formato
// que Prometheus sabe leer. Prometheus llama a este endpoint cada 10
// segundos y guarda el valor con su marca de tiempo; la diferencia entre
// dos lecturas es el trafico de ese periodo.
func metricasHandler(w http.ResponseWriter, r *http.Request) {
	candadoMetricas.Lock()
	defer candadoMetricas.Unlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	base := fmt.Sprintf(`servicio=%q,instancia=%q,nodo=%q`, nombreServicio, instanciaID, nodo)

	fmt.Fprintln(w, "# HELP peticiones_http_total Peticiones HTTP atendidas por este pod.")
	fmt.Fprintln(w, "# TYPE peticiones_http_total counter")
	for _, clave := range ordenadas(peticionesHTTP) {
		p := strings.Split(clave, "|")
		fmt.Fprintf(w, "peticiones_http_total{%s,metodo=%q,ruta=%q,codigo=%q} %d\n",
			base, p[0], p[1], p[2], peticionesHTTP[clave])
	}

	fmt.Fprintln(w, "# HELP duracion_http_segundos_total Segundos acumulados atendiendo peticiones HTTP.")
	fmt.Fprintln(w, "# TYPE duracion_http_segundos_total counter")
	for _, clave := range ordenadas(peticionesHTTP) {
		p := strings.Split(clave, "|")
		fmt.Fprintf(w, "duracion_http_segundos_total{%s,metodo=%q,ruta=%q,codigo=%q} %f\n",
			base, p[0], p[1], p[2], segundosHTTP[clave])
	}

	fmt.Fprintln(w, "# HELP peticiones_grpc_total Llamadas gRPC atendidas por este pod.")
	fmt.Fprintln(w, "# TYPE peticiones_grpc_total counter")
	for _, clave := range ordenadas(peticionesGRPC) {
		fmt.Fprintf(w, "peticiones_grpc_total{%s,metodo=%q} %d\n", base, clave, peticionesGRPC[clave])
	}

	fmt.Fprintln(w, "# HELP duracion_grpc_segundos_total Segundos acumulados atendiendo llamadas gRPC.")
	fmt.Fprintln(w, "# TYPE duracion_grpc_segundos_total counter")
	for _, clave := range ordenadas(peticionesGRPC) {
		fmt.Fprintf(w, "duracion_grpc_segundos_total{%s,metodo=%q} %f\n", base, clave, segundosGRPC[clave])
	}

	fmt.Fprintln(w, "# HELP peticiones_en_curso Peticiones que este pod esta atendiendo ahora mismo.")
	fmt.Fprintln(w, "# TYPE peticiones_en_curso gauge")
	fmt.Fprintf(w, "peticiones_en_curso{%s} %d\n", base, enCurso)
}

// ordenadas devuelve las claves en orden alfabetico, para que la salida de
// /metrics sea estable entre una lectura y la siguiente.
func ordenadas(m map[string]int64) []string {
	claves := make([]string, 0, len(m))
	for k := range m {
		claves = append(claves, k)
	}
	sort.Strings(claves)
	return claves
}

// ---------------------------------------------------------------------------
// PILAR 3: TRAZAS
// ---------------------------------------------------------------------------
// Una traza es el recorrido completo de una peticion por el sistema. Se
// compone de spans: cada span es un tramo con un nombre, un inicio y un fin.
// Todos los spans de una misma peticion comparten el trace_id, y cada uno
// apunta a su padre con parent_span_id. Con eso Jaeger dibuja el arbol.
//
// Lo importante en un sistema distribuido es que el trace_id cruce de un
// servicio a otro. Eso se hace con la cabecera traceparent del estandar W3C:
//
//   traceparent: 00-<trace_id 32 hex>-<span_id 16 hex>-01
//
// El que llama la manda, el que recibe la lee y cuelga sus spans de ahi.

type Span struct {
	TraceID   string
	SpanID    string
	PadreID   string
	Nombre    string
	Tipo      int // 1 interno, 2 servidor (recibe), 3 cliente (llama)
	Inicio    time.Time
	Fin       time.Time
	Atributos map[string]string
}

type claveSpan struct{}

// spanDe saca el span que va viajando dentro del context.
func spanDe(ctx context.Context) *Span {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(claveSpan{}).(*Span)
	return s
}

func idAleatorio(bytesLargo int) string {
	b := make([]byte, bytesLargo)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// iniciarSpan abre un tramo nuevo. Si el context ya trae un span, el nuevo
// se cuelga de el y hereda el trace_id; si no, empieza una traza nueva.
func iniciarSpan(ctx context.Context, nombre string, tipo int) (context.Context, *Span) {
	s := &Span{
		SpanID:    idAleatorio(8),
		Nombre:    nombre,
		Tipo:      tipo,
		Inicio:    time.Now(),
		Atributos: map[string]string{},
	}

	if padre := spanDe(ctx); padre != nil {
		s.TraceID = padre.TraceID
		s.PadreID = padre.SpanID
	} else {
		s.TraceID = idAleatorio(16)
	}

	return context.WithValue(ctx, claveSpan{}, s), s
}

// cerrarSpan marca el fin y lo deja en la cola de envio.
func cerrarSpan(s *Span) {
	if s == nil {
		return
	}
	s.Fin = time.Now()
	encolarSpan(s)
}

// formatoTraceparent arma la cabecera que se le manda al siguiente servicio.
func formatoTraceparent(s *Span) string {
	return "00-" + s.TraceID + "-" + s.SpanID + "-01"
}

// leerTraceparent interpreta la cabecera que llego. Si viene bien formada,
// devuelve un span padre falso del que colgar los spans de este servicio.
func leerTraceparent(valor string) *Span {
	partes := strings.Split(valor, "-")
	if len(partes) != 4 || len(partes[1]) != 32 || len(partes[2]) != 16 {
		return nil
	}
	return &Span{TraceID: partes[1], SpanID: partes[2]}
}

// --- Exportador OTLP ---
// Los spans no se mandan de uno en uno: se acumulan y se envian en lote cada
// dos segundos. Asi el envio no retrasa la respuesta al usuario y se gastan
// muchas menos conexiones.

var (
	candadoSpans sync.Mutex
	cola         []*Span
	destinoOTLP  string
)

func encolarSpan(s *Span) {
	candadoSpans.Lock()
	defer candadoSpans.Unlock()

	// Tope de seguridad: si Jaeger esta caido, no crecemos sin limite.
	if len(cola) >= 2000 {
		return
	}
	cola = append(cola, s)
}

func arrancarTrazas() {
	destinoOTLP = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if destinoOTLP == "" {
		return // sin destino configurado, no se exporta nada
	}

	go func() {
		for {
			time.Sleep(2 * time.Second)
			enviarLote()
		}
	}()
}

func enviarLote() {
	candadoSpans.Lock()
	lote := cola
	cola = nil
	candadoSpans.Unlock()

	if len(lote) == 0 {
		return
	}

	cuerpo, err := json.Marshal(armarOTLP(lote))
	if err != nil {
		return
	}

	cliente := &http.Client{Timeout: 5 * time.Second}
	resp, err := cliente.Post(destinoOTLP+"/v1/traces", "application/json", bytes.NewReader(cuerpo))
	if err != nil {
		return // Jaeger caido: se pierden las trazas, la aplicacion no se entera
	}
	resp.Body.Close()
}

// armarOTLP convierte los spans al JSON que define el protocolo OTLP.
// La estructura es: recurso (quien lo manda) -> ambito -> lista de spans.
func armarOTLP(lote []*Span) map[string]any {
	spans := make([]map[string]any, 0, len(lote))

	for _, s := range lote {
		atributos := make([]map[string]any, 0, len(s.Atributos))
		for k, v := range s.Atributos {
			atributos = append(atributos, atributo(k, v))
		}

		span := map[string]any{
			"traceId":           s.TraceID,
			"spanId":            s.SpanID,
			"name":              s.Nombre,
			"kind":              s.Tipo,
			"startTimeUnixNano": fmt.Sprintf("%d", s.Inicio.UnixNano()),
			"endTimeUnixNano":   fmt.Sprintf("%d", s.Fin.UnixNano()),
			"attributes":        atributos,
		}
		if s.PadreID != "" {
			span["parentSpanId"] = s.PadreID
		}

		spans = append(spans, span)
	}

	return map[string]any{
		"resourceSpans": []map[string]any{{
			"resource": map[string]any{
				"attributes": []map[string]any{
					atributo("service.name", nombreServicio),
					atributo("service.instance.id", instanciaID),
					atributo("k8s.node.name", nodo),
				},
			},
			"scopeSpans": []map[string]any{{
				"scope": map[string]any{"name": "observabilidad.go"},
				"spans": spans,
			}},
		}},
	}
}

func atributo(clave, valor string) map[string]any {
	return map[string]any{
		"key":   clave,
		"value": map[string]any{"stringValue": valor},
	}
}

// ---------------------------------------------------------------------------
// ENGANCHES: donde se activan los tres pilares a la vez
// ---------------------------------------------------------------------------

// capturaCodigo envuelve al ResponseWriter para enterarse de que codigo de
// estado se acabo escribiendo, porque net/http no lo expone.
type capturaCodigo struct {
	http.ResponseWriter
	codigo int
}

func (c *capturaCodigo) WriteHeader(codigo int) {
	c.codigo = codigo
	c.ResponseWriter.WriteHeader(codigo)
}

// observar envuelve un handler HTTP. En una sola pasada: continua la traza
// que venga de fuera, abre un span, cuenta la metrica y escribe el log.
func observar(ruta string, siguiente http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// Si la peticion trae traceparent, esta traza ya venia empezada.
		if padre := leerTraceparent(r.Header.Get("traceparent")); padre != nil {
			ctx = context.WithValue(ctx, claveSpan{}, padre)
		}

		ctx, span := iniciarSpan(ctx, r.Method+" "+ruta, 2)
		span.Atributos["http.method"] = r.Method
		span.Atributos["http.route"] = ruta
		span.Atributos["instancia"] = instanciaID

		candadoMetricas.Lock()
		enCurso++
		candadoMetricas.Unlock()

		captura := &capturaCodigo{ResponseWriter: w, codigo: 200}
		inicio := time.Now()

		siguiente(captura, r.WithContext(ctx))

		duracion := time.Since(inicio)

		candadoMetricas.Lock()
		enCurso--
		candadoMetricas.Unlock()

		span.Atributos["http.status_code"] = fmt.Sprintf("%d", captura.codigo)
		cerrarSpan(span)

		anotarHTTP(r.Method, ruta, captura.codigo, duracion)

		registrar(ctx, "peticion http",
			slog.String("metodo", r.Method),
			slog.String("ruta", ruta),
			slog.Int("codigo", captura.codigo),
			slog.Float64("ms", float64(duracion.Microseconds())/1000),
		)
	}
}

// interceptorGRPCServidor hace lo mismo del lado gRPC. Un interceptor es a
// gRPC lo que un middleware es a HTTP: una funcion que envuelve a todas las
// llamadas sin tener que tocar cada metodo.
func interceptorGRPCServidor(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	// En gRPC el traceparent no viaja en cabeceras HTTP sino en los
	// metadatos de la llamada.
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if valores := md.Get("traceparent"); len(valores) > 0 {
			if padre := leerTraceparent(valores[0]); padre != nil {
				ctx = context.WithValue(ctx, claveSpan{}, padre)
			}
		}
	}

	ctx, span := iniciarSpan(ctx, info.FullMethod, 2)
	span.Atributos["rpc.system"] = "grpc"
	span.Atributos["rpc.method"] = info.FullMethod
	span.Atributos["instancia"] = instanciaID

	inicio := time.Now()
	resp, err := handler(ctx, req)
	duracion := time.Since(inicio)

	if err != nil {
		span.Atributos["error"] = err.Error()
	}
	cerrarSpan(span)
	anotarGRPC(info.FullMethod, duracion)

	registrar(ctx, "llamada grpc recibida",
		slog.String("metodo", info.FullMethod),
		slog.Float64("ms", float64(duracion.Microseconds())/1000),
	)

	return resp, err
}

// interceptorGRPCCliente es el otro lado: cuando este servicio llama a otro,
// mete el traceparent en los metadatos para que la traza siga del otro lado.
// Sin esto, cada servicio generaria su propia traza suelta y no se veria el
// recorrido completo.
func interceptorGRPCCliente(
	ctx context.Context,
	metodo string,
	req, resp any,
	conexion *grpc.ClientConn,
	invocar grpc.UnaryInvoker,
	opciones ...grpc.CallOption,
) error {
	ctx, span := iniciarSpan(ctx, metodo, 3)
	span.Atributos["rpc.system"] = "grpc"
	span.Atributos["rpc.method"] = metodo

	ctx = metadata.AppendToOutgoingContext(ctx, "traceparent", formatoTraceparent(span))

	err := invocar(ctx, metodo, req, resp, conexion, opciones...)

	if err != nil {
		span.Atributos["error"] = err.Error()
	}
	cerrarSpan(span)

	return err
}

// arrancarObservabilidad enciende los tres pilares. Se llama una vez al
// arrancar el servicio.
func arrancarObservabilidad(servicio string) {
	arrancarLogs(servicio)
	arrancarTrazas()
	registro.Info("observabilidad lista",
		slog.String("otlp", destinoOTLP),
		slog.String("metricas", "/metrics"),
	)
}
