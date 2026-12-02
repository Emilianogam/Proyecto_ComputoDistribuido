#!/usr/bin/env python3
# Genera el PDF de documentacion tecnica de la entrega final.

from reportlab.lib import colors
from reportlab.lib.enums import TA_JUSTIFY
from reportlab.lib.pagesizes import letter
from reportlab.lib.styles import ParagraphStyle, getSampleStyleSheet
from reportlab.lib.units import cm
from reportlab.platypus import (Image, PageBreak, Paragraph, SimpleDocTemplate,
                                Spacer, Table, TableStyle)
from PIL import Image as PILImage

SALIDA = "/home/claude/doc/Docs_0261310_Emiliano_Garcia_Mendez.pdf"
ANCHO_UTIL = letter[0] - 4 * cm

base = getSampleStyleSheet()

titulo = ParagraphStyle("titulo", parent=base["Title"], fontName="Helvetica-Bold",
                        fontSize=17, leading=21, spaceAfter=2)
subtitulo = ParagraphStyle("subtitulo", parent=base["Normal"], fontSize=10.5,
                           leading=14, textColor=colors.HexColor("#444444"),
                           alignment=1, spaceAfter=18)
h1 = ParagraphStyle("h1", parent=base["Heading1"], fontName="Helvetica-Bold",
                    fontSize=13, leading=16, spaceBefore=16, spaceAfter=7,
                    textColor=colors.HexColor("#1a1a1a"))
h2 = ParagraphStyle("h2", parent=base["Heading2"], fontName="Helvetica-Bold",
                    fontSize=11, leading=14, spaceBefore=11, spaceAfter=5,
                    textColor=colors.HexColor("#1a1a1a"))
cuerpo = ParagraphStyle("cuerpo", parent=base["BodyText"], fontName="Helvetica",
                        fontSize=10, leading=14.5, alignment=TA_JUSTIFY,
                        spaceAfter=8)
codigo = ParagraphStyle("codigo", parent=base["BodyText"], fontName="Courier",
                        fontSize=8.5, leading=12, spaceAfter=8,
                        leftIndent=10, textColor=colors.HexColor("#1f2937"))
pie = ParagraphStyle("pie", parent=base["Normal"], fontSize=8.5, leading=11,
                     textColor=colors.HexColor("#555555"), spaceAfter=12)


def p(texto):
    return Paragraph(texto, cuerpo)


celda = ParagraphStyle("celda", parent=base["Normal"], fontName="Helvetica",
                       fontSize=8.5, leading=11)
celda_tit = ParagraphStyle("celda_tit", parent=celda,
                           fontName="Helvetica-Bold",
                           textColor=colors.HexColor("#1e1b4b"))


def tabla(datos, anchos, encabezado=True):
    # Cada celda va como Paragraph para que el texto largo corte de renglon
    # en lugar de salirse del borde.
    envuelto = []
    for i, fila in enumerate(datos):
        estilo = celda_tit if (encabezado and i == 0) else celda
        envuelto.append([Paragraph(str(c), estilo) for c in fila])

    t = Table(envuelto, colWidths=anchos, repeatRows=1 if encabezado else 0)
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0),
         colors.HexColor("#eef2ff") if encabezado else colors.white),
        ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ("GRID", (0, 0), (-1, -1), 0.4, colors.HexColor("#c7cbd4")),
        ("TOPPADDING", (0, 0), (-1, -1), 4),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 4),
        ("LEFTPADDING", (0, 0), (-1, -1), 5),
        ("RIGHTPADDING", (0, 0), (-1, -1), 5),
    ]))
    return t


def figura(ruta, pie_texto, alto_max):
    """Escala la imagen para que quepa a lo ancho y a lo alto."""
    w, h = PILImage.open(ruta).size
    escala = min(ANCHO_UTIL / w, alto_max / h)
    return [Spacer(1, 6),
            Image(ruta, width=w * escala, height=h * escala, hAlign="CENTER"),
            Spacer(1, 4), Paragraph(pie_texto, pie)]


hist = []

# ---------------------------------------------------------------- portada
hist += [
    Paragraph("Gestor de tareas distribuido sobre Kubernetes", titulo),
    Paragraph("Documentacion tecnica y diagrama de componentes", subtitulo),
]

hist.append(tabla([
    ["Alumno", "Emiliano Garcia Mendez"],
    ["Matricula", "0261310"],
    ["Materia", "Computo distribuido"],
    ["Entrega", "Proyecto final"],
    ["Repositorio", "github.com/Emilianogam/Proyecto_ComputoDistribuido"],
], [3.2 * cm, ANCHO_UTIL - 3.2 * cm], encabezado=False))

hist.append(Spacer(1, 16))

# ---------------------------------------------------------------- 1
hist.append(Paragraph("1. Descripcion del sistema", h1))
hist.append(p(
    "El sistema es un gestor de tareas construido como un conjunto de "
    "microservicios independientes y desplegado en un cluster de Kubernetes. "
    "El dominio se reparte en tres servicios: usuarios, tareas y categorias. "
    "Cada uno es dueno de sus propios datos y expone su propia interfaz, de "
    "modo que ninguno lee las tablas de otro. Cuando un servicio necesita "
    "informacion que no le pertenece, se la pide al servicio que si la tiene."))
hist.append(p(
    "Cada servicio corre con tres replicas. El trafico que entra al sistema "
    "pasa siempre por una sola puerta, un gateway de nginx, que rutea segun "
    "la ruta de la URL. El reparto entre las replicas lo hace el propio "
    "cluster. Todo el trafico entre pods viaja cifrado y autenticado por los "
    "dos lados mediante mTLS, y el sistema reporta logs, metricas y trazas."))
hist.append(p(
    "El proyecto esta escrito en Go. Las unicas dependencias externas del "
    "codigo son el controlador de PostgreSQL, gRPC y la libreria de Kafka que "
    "quedo de una entrega anterior. La capa de observabilidad esta "
    "implementada con la libreria estandar del lenguaje."))

# ---------------------------------------------------------------- 2
hist.append(Paragraph("2. Arquitectura general", h1))
hist.append(p(
    "El cluster se crea con kind, que levanta cada nodo de Kubernetes como un "
    "contenedor de Docker. Son tres nodos: uno de control y dos trabajadores. "
    "Los pods de un mismo servicio se reparten entre nodos distintos, de "
    "manera que la caida de un nodo no se lleva las tres replicas."))
hist.append(p(
    "El navegador solo conoce dos direcciones: el frontend y el gateway. No "
    "sabe cuantas replicas hay ni donde estan. nginx tampoco conoce pods "
    "individuales: reenvia al nombre del Service, y la replica concreta que "
    "atiende cada peticion se decide dentro del cluster."))
hist.append(PageBreak())
hist += figura("/home/claude/doc/d1.png",
               "Figura 1. Diagrama de componentes de la aplicacion y camino "
               "que siguen las peticiones.", 19.5 * cm)
hist.append(PageBreak())

# ---------------------------------------------------------------- 3
hist.append(Paragraph("3. Componentes", h1))
hist.append(tabla([
    ["Componente", "Tipo", "Replicas", "Funcion"],
    ["frontend", "Deployment", "1",
     "Interfaz web estatica servida por nginx. Llama unicamente al gateway."],
    ["nginx", "Deployment", "1",
     "Reverse proxy y gateway. Unica entrada al backend. Rutea por el primer "
     "segmento de la URL y publica tambien Grafana y Jaeger."],
    ["usuarios", "Deployment", "3",
     "CRUD de usuarios por HTTP y servidor gRPC con los metodos Listar, "
     "Obtener y Contar."],
    ["tareas", "Deployment", "3",
     "CRUD de tareas. Es el unico que llama a otros servicios, para armar el "
     "resumen."],
    ["categorias", "Deployment", "3",
     "CRUD de categorias, con la misma estructura que usuarios."],
    ["postgres", "Deployment", "1",
     "Base de datos compartida, con un volumen persistente. Una tabla por "
     "servicio."],
    ["linkerd", "Service mesh", "3 pods",
     "Plano de control del mesh. Emite los certificados e inyecta el proxy en "
     "cada pod."],
    ["prometheus", "Deployment", "1",
     "Recoge las metricas de los nueve pods de la aplicacion."],
    ["loki", "Deployment", "1", "Almacena y permite consultar los logs."],
    ["promtail", "DaemonSet", "1 por nodo",
     "Lee los archivos de log del nodo y los manda a Loki."],
    ["jaeger", "Deployment", "1", "Recibe las trazas y reconstruye el "
     "recorrido de cada peticion."],
    ["grafana", "Deployment", "1",
     "Muestra metricas, logs y trazas en un mismo tablero."],
], [2.5 * cm, 2.3 * cm, 1.9 * cm, ANCHO_UTIL - 6.7 * cm]))

hist.append(Spacer(1, 10))
hist.append(Paragraph("Puertos publicados hacia la maquina anfitriona", h2))
hist.append(tabla([
    ["Puerto", "Destino", "Uso"],
    ["3000", "frontend", "Interfaz web del gestor de tareas."],
    ["8000", "nginx", "API HTTP, y tambien Grafana en /grafana/ y Jaeger en /jaeger/."],
    ["9001", "nginx", "gRPC de usuarios, para pruebas con grpcurl."],
    ["9002", "nginx", "gRPC de tareas."],
    ["9003", "nginx", "gRPC de categorias."],
], [2 * cm, 2.4 * cm, ANCHO_UTIL - 4.4 * cm]))
hist.append(Spacer(1, 6))
hist.append(p(
    "Ningun otro componente queda expuesto. Los nueve pods de servicio, la "
    "base de datos y las herramientas de observabilidad solo son alcanzables "
    "desde dentro de la red del cluster."))

hist.append(PageBreak())

# ---------------------------------------------------------------- 4
hist.append(Paragraph("4. Comunicacion", h1))
hist.append(Paragraph("4.1 Del navegador al backend", h2))
hist.append(p(
    "El frontend hace peticiones HTTP con JSON al gateway. nginx decide el "
    "servicio por el primer segmento de la ruta y reenvia al Service "
    "correspondiente. Cada respuesta lleva una cabecera con el nombre del pod "
    "y el nodo que la atendio, lo que permite comprobar en vivo que el reparto "
    "entre replicas esta ocurriendo."))

hist.append(Paragraph("4.2 Entre servicios", h2))
hist.append(p(
    "Entre servicios no se usa HTTP con JSON sino gRPC con Protocol Buffers. "
    "El contrato de cada servicio esta declarado en un archivo .proto del que "
    "se genera el codigo del cliente y el del servidor, de modo que los dos "
    "lados no se pueden desincronizar sin que el compilador avise. Los "
    "mensajes viajan en binario, con numeros de campo en lugar de nombres."))
hist.append(p(
    "La unica operacion que cruza servicios es el resumen. El servicio de "
    "tareas conoce cuantas tareas hay, pero no cuantos usuarios ni cuantas "
    "categorias, asi que llama por gRPC a los otros dos, junta las tres cifras "
    "y devuelve una sola respuesta. Esas llamadas van dirigidas al Service de "
    "Kubernetes, no a un pod concreto, por lo que tambien quedan repartidas "
    "entre las tres replicas del servicio destino."))
hist.append(p(
    "Cada pod levanta dos servidores dentro del mismo proceso: el HTTP en el "
    "puerto 8080 y el gRPC en el 9090."))

# ---------------------------------------------------------------- 5
hist.append(Paragraph("5. Seguridad: comunicacion con mTLS", h1))
hist.append(p(
    "El cifrado lo aporta Linkerd, un service mesh. Al crearse un pod en un "
    "namespace marcado para ello, Linkerd le agrega un contenedor adicional "
    "que actua como proxy, y redirige todo el trafico de entrada y de salida "
    "del pod a traves de ese proxy. Los proxies se autentican entre ellos con "
    "certificados que emite y rota el componente identity del mesh."))
hist.append(p(
    "TLS normal autentica solo al servidor, como ocurre al abrir una pagina "
    "web. En mTLS la autenticacion es mutua: los dos extremos presentan "
    "certificado y los dos verifican al otro. La identidad no depende de la "
    "direccion IP del pod, que cambia cada vez que se recrea, sino de la "
    "cuenta de servicio con la que corre."))
hist += figura("/home/claude/doc/d2.png",
               "Figura 2. Como un servicio habla con otro a traves de los "
               "proxies del mesh.", 15.5 * cm)
hist.append(p(
    "El codigo de la aplicacion no cambio para esto. Los servicios siguen "
    "abriendo conexiones sin cifrar hacia localhost, y es el proxy el que las "
    "cifra antes de que salgan del pod. El caso de PostgreSQL necesita una "
    "marca adicional, porque es un protocolo donde el servidor habla primero y "
    "el proxy no puede identificarlo por inspeccion: el puerto se declara como "
    "opaco, con lo que se cifra igual pero sin intentar interpretarlo."))

hist.append(PageBreak())

# ---------------------------------------------------------------- 6
hist.append(Paragraph("6. Observabilidad", h1))
hist.append(p(
    "Los tres pilares responden a preguntas distintas. Las metricas dicen "
    "cuanto esta pasando, los logs dicen que paso en un punto concreto, y las "
    "trazas dicen por donde paso una peticion a lo largo de varios servicios. "
    "Los tres estan implementados en un solo archivo compartido por los tres "
    "servicios, usando unicamente la libreria estandar de Go, y se activan "
    "mediante un middleware HTTP y dos interceptores de gRPC."))
hist += figura("/home/claude/doc/d3.png",
               "Figura 3. Recorrido de los datos de observabilidad.", 12.5 * cm)

hist.append(Paragraph("6.1 Metricas", h2))
hist.append(p(
    "Cada pod expone un endpoint /metrics en el formato de texto de "
    "Prometheus. Se publican el numero de peticiones HTTP y gRPC atendidas, "
    "los segundos acumulados en atenderlas y las peticiones en curso, "
    "etiquetadas por servicio, pod, nodo, metodo, ruta y codigo de respuesta. "
    "Prometheus descubre a quien leerle consultando la API de Kubernetes y "
    "quedandose con los pods que llevan la anotacion correspondiente, de modo "
    "que una replica nueva entra en la medicion sin configurar nada."))

hist.append(Paragraph("6.2 Logs", h2))
hist.append(p(
    "Los servicios no escriben archivos: imprimen JSON a la salida estandar, "
    "que es lo que corresponde en un contenedor. Cada linea lleva el servicio, "
    "el pod, el nodo y el identificador de la traza en curso. Promtail corre "
    "como DaemonSet, es decir una copia en cada nodo, lee los archivos que el "
    "nodo genera con esa salida y se los manda a Loki ya etiquetados."))

hist.append(Paragraph("6.3 Trazas", h2))
hist.append(p(
    "Una traza es el recorrido completo de una peticion. Se compone de spans, "
    "cada uno con un nombre, un inicio y un fin. Todos los spans de una misma "
    "peticion comparten un identificador de traza y apuntan a su span padre, "
    "con lo que se puede reconstruir el arbol."))
hist.append(p(
    "Lo que hace util a una traza en un sistema distribuido es que ese "
    "identificador cruce de un servicio a otro. Eso se resuelve con la "
    "cabecera traceparent del estandar W3C, que el servicio que llama incluye "
    "y el que recibe lee. En las llamadas HTTP viaja como cabecera y en las "
    "llamadas gRPC viaja en los metadatos. Los spans se acumulan y se mandan a "
    "Jaeger en lotes cada dos segundos, por el protocolo OTLP sobre HTTP, de "
    "modo que el envio no retrasa la respuesta al usuario."))
hist.append(p(
    "El exportador y la propagacion de contexto estan escritos a mano. Se "
    "siguieron los formatos estandar pero sin incorporar el SDK de "
    "OpenTelemetry, para no agregar un arbol grande de dependencias y para "
    "que el mecanismo quede visible en el codigo."))

hist.append(Paragraph("6.4 Los tres juntos", h2))
hist.append(p(
    "Grafana lee de las tres fuentes y las presenta en un mismo tablero. Como "
    "los logs llevan el identificador de traza, Grafana convierte ese campo en "
    "un enlace que abre la traza correspondiente en Jaeger. Ese salto, de una "
    "linea de log al recorrido completo de esa peticion, es la razon practica "
    "de tener los tres pilares y no solo uno."))

hist.append(PageBreak())

# ---------------------------------------------------------------- 7
hist.append(Paragraph("7. Despliegue", h1))
hist.append(p(
    "El despliegue esta automatizado en tres scripts que se corren en orden y "
    "que se pueden repetir sin romper nada."))
hist.append(tabla([
    ["Script", "Que hace"],
    ["k8s/levantar.sh",
     "Verifica las herramientas, crea el cluster de kind, construye las "
     "imagenes, las carga en los nodos, aplica los manifiestos y comprueba que "
     "los servicios respondan."],
    ["k8s/linkerd.sh",
     "Instala los requisitos previos y el plano de control de Linkerd, "
     "reinicia los Deployments para que se les inyecte el proxy y comprueba "
     "que el trafico entre servicios quede cifrado."],
    ["k8s/observabilidad.sh",
     "Despliega Jaeger, Prometheus, Loki, Promtail y Grafana, reconstruye las "
     "imagenes de los servicios, genera trafico y comprueba que lleguen "
     "metricas y trazas."],
], [3.6 * cm, ANCHO_UTIL - 3.6 * cm]))
hist.append(Spacer(1, 8))
hist.append(p(
    "La configuracion no vive dentro de las imagenes. Las direcciones y los "
    "parametros estan en un ConfigMap y las credenciales en un Secret, con lo "
    "que la misma imagen sirve en cualquier entorno. El identificador de "
    "instancia de cada pod no esta escrito a mano: se obtiene con la Downward "
    "API, que permite al contenedor conocer su propio nombre y el nodo donde "
    "quedo colocado."))

hist.append(Paragraph("8. Verificacion", h1))
hist.append(tabla([
    ["Que se comprueba", "Como"],
    ["Replicas y reparto entre nodos",
     "kubectl -n distribuidos get pods -o wide"],
    ["Reparto entre replicas",
     "Peticiones repetidas a /usuarios, observando la cabecera X-Instancia"],
    ["Cifrado entre servicios",
     "linkerd viz edges deployment -n distribuidos"],
    ["Trafico, exito y latencia medidos por el mesh",
     "linkerd viz stat deploy -n distribuidos"],
    ["El cluster repone pods caidos",
     "kubectl -n distribuidos delete pod -l app=usuarios"],
    ["Comunicacion entre servicios por gRPC",
     "grpcurl -plaintext localhost:9002 tareas.Tareas/Resumen"],
    ["Metricas", "Tablero de Grafana, o el endpoint /metrics de un pod"],
    ["Logs", "Panel de logs del tablero, consultando Loki"],
    ["Trazas", "Jaeger, buscando una peticion a /tareas/resumen"],
], [5.2 * cm, ANCHO_UTIL - 5.2 * cm]))

hist.append(Spacer(1, 10))
hist.append(p(
    "La comprobacion mas clara de que el sistema es realmente distribuido y "
    "observable es la del resumen. Una sola peticion produce tres lineas de "
    "log, en tres servicios distintos y en tres pods distintos, y las tres "
    "llevan el mismo identificador de traza."))

hist.append(Paragraph("9. Decisiones y limitaciones", h1))
hist.append(p(
    "Consul se retiro al pasar a Kubernetes. En las entregas anteriores "
    "resolvia el registro de servicios, pero el cluster ya trae esa funcion: "
    "un Service tiene un nombre de DNS estable y el cluster sabe en todo "
    "momento que pods estan detras y cuales estan sanos. Mantener los dos "
    "registros habria sido duplicar el mismo mecanismo. El codigo quedo "
    "preparado para ambos casos: si no se le configura una direccion de "
    "Consul, el servicio arranca sin registrarse."))
hist.append(p(
    "El balanceo tambien cambio de dueno. En la version con Docker Compose lo "
    "hacia nginx, con las tres instancias escritas en su configuracion y un "
    "reparto por turnos. Ahora el Service define que pods forman el grupo, "
    "y el proxy de Linkerd del pod que llama elige a cual mandar cada "
    "peticion. No reparte por turnos: manda mas trafico al pod que esta "
    "contestando mas rapido, lo que evita cargar a una replica lenta. nginx "
    "conserva el papel de gateway."))
hist.append(p(
    "Quedan limitaciones conocidas. PostgreSQL corre con una sola replica y "
    "sigue siendo un punto unico de falla, lo que se resolveria con una "
    "configuracion de replicacion o con un operador. Las trazas se guardan en "
    "memoria y se pierden al reiniciar Jaeger. El cliente gRPC abre una "
    "conexion nueva en cada llamada en lugar de reutilizarla. Y la cola de "
    "mensajeria con Kafka, que formaba parte de una entrega anterior, no se "
    "desplego en el cluster por limites de memoria de la maquina, aunque el "
    "codigo que publica los eventos sigue presente y tolera su ausencia."))

doc = SimpleDocTemplate(
    SALIDA, pagesize=letter,
    leftMargin=2 * cm, rightMargin=2 * cm,
    topMargin=2 * cm, bottomMargin=2 * cm,
    title="Documentacion tecnica - Gestor de tareas distribuido",
    author="Emiliano Garcia Mendez",
)


def pie_pagina(canvas, documento):
    canvas.saveState()
    canvas.setFont("Helvetica", 8)
    canvas.setFillColor(colors.HexColor("#666666"))
    canvas.drawRightString(letter[0] - 2 * cm, 1.2 * cm, str(documento.page))
    canvas.drawString(2 * cm, 1.2 * cm,
                      "Emiliano Garcia Mendez  0261310  Computo distribuido")
    canvas.restoreState()


doc.build(hist, onFirstPage=pie_pagina, onLaterPages=pie_pagina)
print("generado:", SALIDA)
