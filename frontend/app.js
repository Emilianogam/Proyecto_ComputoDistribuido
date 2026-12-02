// El frontend solo conoce al proxy de nginx. Nunca llama a un servicio directo,
// ni sabe cuantas replicas hay ni donde estan.
const PROXY = "http://localhost:8000";

// Los tres servicios que estan registrados en Consul.
const SERVICIOS = ["categorias", "tareas", "usuarios"];

// peticion hace el fetch y regresa los datos junto con la instancia
// que respondio, que viene en el header X-Instancia.
async function peticion(ruta, opciones = {}) {
  const resp = await fetch(PROXY + ruta, {
    headers: { "Content-Type": "application/json" },
    ...opciones,
  });

  const instancia = resp.headers.get("X-Instancia") || "?";
  const nodo = resp.headers.get("X-Nodo") || "";

  if (resp.status === 204) {
    return { datos: null, instancia, nodo };
  }
  if (!resp.ok) {
    throw new Error("nginx respondio " + resp.status);
  }
  return { datos: await resp.json(), instancia, nodo };
}

function mostrarInstancia(servicio, instancia, nodo) {
  document.getElementById(servicio + "-instancia").textContent =
    "Respondio: " + instancia + (nodo ? "  (nodo " + nodo + ")" : "");
}

function escribirBitacora(texto) {
  const b = document.getElementById("bitacora");
  b.textContent = texto + "\n" + b.textContent;
}

// ---------- Replicas del cluster ----------
// Ya no hay un registro externo al que preguntarle. En Kubernetes el
// registro es el propio cluster, y desde el navegador no se consulta la API
// del cluster. Lo que si se puede hacer es preguntarle varias veces a cada
// servicio y juntar los pods distintos que van contestando: cada respuesta
// trae el nombre del pod y el nodo en el header.
//
// Son las mismas replicas que se ven con: kubectl get pods -n distribuidos -o wide

async function descubrirReplicas() {
  const contenedor = document.getElementById("servicios");
  contenedor.textContent = "descubriendo...";

  const encontrados = {};

  for (const servicio of SERVICIOS) {
    encontrados[servicio] = {};
    // Veinte vueltas por servicio. El reparto no va en orden: Linkerd manda
    // mas trafico al pod que conteste mas rapido. Con pocas vueltas, a veces
    // a una replica no le toca y no aparece en la lista aunque exista.
    for (let i = 0; i < 20; i++) {
      try {
        const { instancia, nodo } = await peticion("/" + servicio);
        encontrados[servicio][instancia] = nodo;
      } catch (e) {
        // una replica caida no detiene el descubrimiento
      }
    }
  }

  contenedor.innerHTML = "";

  for (const servicio of SERVICIOS) {
    const div = document.createElement("div");
    const titulo = document.createElement("strong");
    const pods = Object.keys(encontrados[servicio]).sort();
    titulo.textContent = servicio + " (" + pods.length + " replicas)";
    div.appendChild(titulo);

    const ul = document.createElement("ul");

    if (pods.length === 0) {
      const li = document.createElement("li");
      li.className = "caida";
      li.textContent = "ninguna replica respondio";
      ul.appendChild(li);
    }

    for (const pod of pods) {
      const li = document.createElement("li");
      li.className = "viva";
      const nodo = encontrados[servicio][pod];
      li.textContent = pod + (nodo ? "  en " + nodo : "");
      ul.appendChild(li);
    }

    div.appendChild(ul);
    contenedor.appendChild(div);
  }
}

// probarBalanceo manda 9 GET seguidos a /usuarios para que se vea
// como el round robin va rotando entre las tres instancias.
async function probarBalanceo() {
  document.getElementById("bitacora").textContent = "";
  for (let i = 1; i <= 9; i++) {
    const { instancia } = await peticion("/usuarios");
    escribirBitacora("peticion " + i + " -> " + instancia);
  }
}

// cargarResumen le pide el resumen al servicio de tareas. Para contestarlo,
// tareas llama por gRPC a usuarios y a categorias pasando por el balanceador.
// Por eso el resultado dice que instancia de cada servicio contesto.
async function cargarResumen() {
  const resp = await fetch(PROXY + "/tareas/resumen");
  const r = await resp.json();

  document.getElementById("bitacora").textContent =
    "resumen armado con llamadas gRPC entre servicios\n" +
    "usuarios:   " + r.usuarios + "   (respondio " + r.instancia_usuarios + ")\n" +
    "tareas:     " + r.tareas + "   (lo armo " + r.instancia + ")\n" +
    "categorias: " + r.categorias + "   (respondio " + r.instancia_categorias + ")";
}

// ---------- Usuarios ----------

async function cargarUsuarios() {
  const { datos, instancia, nodo } = await peticion("/usuarios");
  mostrarInstancia("usuarios", instancia, nodo);

  const ul = document.getElementById("usuarios-lista");
  ul.innerHTML = "";
  for (const u of datos) {
    const li = document.createElement("li");
    li.textContent = u.nombre + (u.email ? " (" + u.email + ")" : "");
    const btn = document.createElement("button");
    btn.textContent = "Borrar";
    btn.onclick = () => borrarUsuario(u.id);
    li.appendChild(btn);
    ul.appendChild(li);
  }
}

async function crearUsuario(evento) {
  evento.preventDefault();
  const nombre = document.getElementById("usuario-nombre");
  const email = document.getElementById("usuario-email");

  const { instancia } = await peticion("/usuarios", {
    method: "POST",
    body: JSON.stringify({ nombre: nombre.value, email: email.value }),
  });

  escribirBitacora("POST /usuarios -> " + instancia);
  nombre.value = "";
  email.value = "";
  cargarUsuarios();
}

async function borrarUsuario(id) {
  const { instancia } = await peticion("/usuarios/" + id, { method: "DELETE" });
  escribirBitacora("DELETE /usuarios/" + id + " -> " + instancia);
  cargarUsuarios();
}

// ---------- Tareas ----------

async function cargarTareas() {
  const { datos, instancia, nodo } = await peticion("/tareas");
  mostrarInstancia("tareas", instancia, nodo);

  const ul = document.getElementById("tareas-lista");
  ul.innerHTML = "";
  for (const t of datos) {
    const li = document.createElement("li");
    li.textContent = t.titulo + (t.completada ? " [hecha]" : "");

    const acciones = document.createElement("span");

    const btnCompletar = document.createElement("button");
    btnCompletar.textContent = t.completada ? "Reabrir" : "Completar";
    btnCompletar.onclick = () => completarTarea(t);
    acciones.appendChild(btnCompletar);

    const btnBorrar = document.createElement("button");
    btnBorrar.textContent = "Borrar";
    btnBorrar.onclick = () => borrarTarea(t.id);
    acciones.appendChild(btnBorrar);

    li.appendChild(acciones);
    ul.appendChild(li);
  }
}

async function crearTarea(evento) {
  evento.preventDefault();
  const titulo = document.getElementById("tarea-titulo");

  const { instancia } = await peticion("/tareas", {
    method: "POST",
    body: JSON.stringify({ titulo: titulo.value, completada: false }),
  });

  escribirBitacora("POST /tareas -> " + instancia);
  titulo.value = "";
  cargarTareas();
}

async function completarTarea(tarea) {
  const { instancia } = await peticion("/tareas/" + tarea.id, {
    method: "PUT",
    body: JSON.stringify({ titulo: tarea.titulo, completada: !tarea.completada }),
  });
  escribirBitacora("PUT /tareas/" + tarea.id + " -> " + instancia);
  cargarTareas();
}

async function borrarTarea(id) {
  const { instancia } = await peticion("/tareas/" + id, { method: "DELETE" });
  escribirBitacora("DELETE /tareas/" + id + " -> " + instancia);
  cargarTareas();
}

// ---------- Categorias ----------

async function cargarCategorias() {
  const { datos, instancia, nodo } = await peticion("/categorias");
  mostrarInstancia("categorias", instancia, nodo);

  const ul = document.getElementById("categorias-lista");
  ul.innerHTML = "";
  for (const c of datos) {
    const li = document.createElement("li");
    li.textContent = c.nombre + (c.color ? " (" + c.color + ")" : "");
    const btn = document.createElement("button");
    btn.textContent = "Borrar";
    btn.onclick = () => borrarCategoria(c.id);
    li.appendChild(btn);
    ul.appendChild(li);
  }
}

async function crearCategoria(evento) {
  evento.preventDefault();
  const nombre = document.getElementById("categoria-nombre");
  const color = document.getElementById("categoria-color");

  const { instancia } = await peticion("/categorias", {
    method: "POST",
    body: JSON.stringify({ nombre: nombre.value, color: color.value }),
  });

  escribirBitacora("POST /categorias -> " + instancia);
  nombre.value = "";
  color.value = "";
  cargarCategorias();
}

async function borrarCategoria(id) {
  const { instancia } = await peticion("/categorias/" + id, { method: "DELETE" });
  escribirBitacora("DELETE /categorias/" + id + " -> " + instancia);
  cargarCategorias();
}

// ---------- Arranque ----------

descubrirReplicas();
cargarUsuarios();
cargarTareas();
cargarCategorias();
