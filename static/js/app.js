'use strict';

const API = '/api';
const CATEGORIAS = ['Alimentación', 'Transporte', 'Vivienda', 'Ocio', 'Salud', 'Otros'];
const MONTO_MAXIMO = 1000000000;

const estado = { gastos: [], cargando: true, q: '', categoria: '', editando: null };

const ui = {
  lista: document.getElementById('contenedor-lista'),
  error: document.getElementById('mensaje-error'),
  exito: document.getElementById('mensaje-exito'),
  totalMonto: document.getElementById('total-monto'),
  totalCantidad: document.getElementById('total-cantidad'),
  buscar: document.getElementById('buscar'),
  filtroCategoria: document.getElementById('filtro-categoria'),
  btnNuevo: document.getElementById('btn-nuevo'),
  modal: document.getElementById('modal-gas'),
  form: document.getElementById('form-gas'),
  tituloModal: document.getElementById('titulo-modal'),
  errorFormulario: document.getElementById('error-formulario'),
  descripcion: document.getElementById('descripcion'),
  monto: document.getElementById('monto'),
  fecha: document.getElementById('fecha'),
  categoria: document.getElementById('categoria'),
  btnCerrar: document.getElementById('btn-cerrar'),
  btnCancelar: document.getElementById('btn-cancelar'),
  btnGuardar: document.getElementById('btn-guardar'),
};

let temporizadorBusqueda;
let temporizadorExito;

function crearElemento(etiqueta, clase, texto) {
  const nodo = document.createElement(etiqueta);
  if (clase) nodo.className = clase;
  if (texto !== undefined) nodo.textContent = texto;
  return nodo;
}

function crearBoton(texto, clase, alClic) {
  const boton = crearElemento('button', clase, texto);
  boton.type = 'button';
  boton.addEventListener('click', alClic);
  return boton;
}

function formatearMonto(valor) {
  return new Intl.NumberFormat('es-ES', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(valor);
}

function mostrarAviso(nodo, mensaje) {
  nodo.textContent = mensaje;
  nodo.hidden = !mensaje;
}

function mostrarExito(mensaje) {
  mostrarAviso(ui.exito, mensaje);
  clearTimeout(temporizadorExito);
  temporizadorExito = setTimeout(() => mostrarAviso(ui.exito, ''), 4000);
}

async function peticion(ruta, opciones = {}) {
  let respuesta;
  try {
    respuesta = await fetch(API + ruta, {
      ...opciones,
      headers: { 'Content-Type': 'application/json', ...(opciones.headers || {}) },
    });
  } catch (error) {
    throw new Error('No se pudo conectar con el servidor. Revisa tu conexión.');
  }

  let datos = {};
  try { datos = await respuesta.json(); } catch (error) { datos = {}; }

  if (!respuesta.ok) {
    const error = new Error(datos.error || 'La solicitud no se pudo completar.');
    error.campos = datos.campos || null;
    throw error;
  }
  return datos;
}

function filaGasto(gasto) {
  const fila = crearElemento('article', 'fila');
  const info = crearElemento('div', 'fila__info');
  info.appendChild(crearElemento('h3', 'fila__nombre', gasto.descripcion));

  const meta = crearElemento('p', 'fila__meta');
  meta.appendChild(crearElemento('span', 'chip', gasto.categoria));
  meta.appendChild(document.createTextNode(gasto.fecha));
  info.appendChild(meta);

  const monto = crearElemento('strong', 'fila__monto', formatearMonto(gasto.monto));
  const acciones = crearElemento('div', 'fila__acciones');
  acciones.appendChild(crearBoton('Editar', 'btn btn--texto', () => abrirFormulario(gasto)));
  acciones.appendChild(crearBoton('Eliminar', 'btn btn--peligro', () => eliminarGasto(gasto)));

  fila.append(info, monto, acciones);
  return fila;
}

function renderLista() {
  ui.lista.replaceChildren();

  if (estado.cargando) {
    const contenedor = crearElemento('div', 'estado');
    contenedor.appendChild(crearElemento('span', 'spinner'));
    contenedor.appendChild(crearElemento('p', '', 'Cargando gastos…'));
    ui.lista.appendChild(contenedor);
    return;
  }

  if (!estado.gastos.length) {
    ui.lista.appendChild(crearElemento('p', 'estado__texto', 'No hay gastos que coincidan con los filtros.'));
    return;
  }

  estado.gastos.forEach((gasto) => ui.lista.appendChild(filaGasto(gasto)));
}

function actualizarResumen() {
  const total = estado.gastos.reduce((suma, gasto) => suma + Number(gasto.monto), 0);
  ui.totalMonto.textContent = formatearMonto(total);
  ui.totalCantidad.textContent = String(estado.gastos.length);
}

async function cargarGastos() {
  estado.cargando = true;
  mostrarAviso(ui.error, '');
  renderLista();

  const parametros = new URLSearchParams();
  if (estado.q) parametros.set('q', estado.q);
  if (estado.categoria) parametros.set('categoria', estado.categoria);
  const consulta = parametros.toString();

  try {
    const datos = await peticion('/gastos' + (consulta ? '?' + consulta : ''));
    estado.gastos = datos.gastos;
    actualizarResumen();
  } catch (error) {
    estado.gastos = [];
    actualizarResumen();
    mostrarAviso(ui.error, error.message);
  } finally {
    estado.cargando = false;
    renderLista();
  }
}

function limpiarErroresFormulario() {
  document.querySelectorAll('.error-campo').forEach((nodo) => {
    nodo.hidden = true;
    nodo.textContent = '';
  });
  mostrarAviso(ui.errorFormulario, '');
}

function mostrarErroresFormulario(campos) {
  Object.entries(campos).forEach(([campo, mensaje]) => {
    const nodo = document.querySelector('[data-error="' + campo + '"]');
    if (nodo) { nodo.textContent = mensaje; nodo.hidden = false; }
  });
  if (Object.keys(campos).length) {
    mostrarAviso(ui.errorFormulario, 'Revisa los campos marcados.');
  }
}

function validarFormulario() {
  const errores = {};
  const descripcion = ui.descripcion.value.trim().replace(/\s+/g, ' ');
  if (descripcion.length < 3 || descripcion.length > 80) {
    errores.descripcion = 'La descripción debe tener entre 3 y 80 caracteres.';
  }

  const textoMonto = ui.monto.value.trim();
  const monto = Number(textoMonto);
  if (!textoMonto || !Number.isFinite(monto) || monto <= 0 || monto > MONTO_MAXIMO) {
    errores.monto = 'Ingresa un monto entre 0,01 y 1.000.000.000.';
  } else if (Math.round(monto * 100) / 100 !== monto) {
    errores.monto = 'El monto admite máximo dos decimales.';
  }

  const categoria = ui.categoria.value;
  if (!CATEGORIAS.includes(categoria)) errores.categoria = 'Selecciona una categoría válida.';

  const fecha = ui.fecha.value;
  const hoy = new Date().toISOString().slice(0, 10);
  const fechaValida = /^\d{4}-\d{2}-\d{2}$/.test(fecha) &&
    new Date(fecha + 'T00:00:00Z').toISOString().slice(0, 10) === fecha;
  if (!fechaValida || fecha > hoy) errores.fecha = 'Usa una fecha válida que no sea futura.';

  return { errores, datos: { descripcion, monto, categoria, fecha } };
}

function abrirFormulario(gasto = null) {
  limpiarErroresFormulario();
  estado.editando = gasto;
  ui.form.reset();
  ui.tituloModal.textContent = gasto ? 'Editar gasto' : 'Nuevo gasto';
  ui.btnGuardar.textContent = gasto ? 'Guardar cambios' : 'Guardar gasto';

  if (gasto) {
    ui.descripcion.value = gasto.descripcion;
    ui.monto.value = Number(gasto.monto).toFixed(2);
    ui.categoria.value = gasto.categoria;
    ui.fecha.value = gasto.fecha;
  } else {
    ui.categoria.value = 'Alimentación';
    ui.fecha.value = new Date().toISOString().slice(0, 10);
  }

  ui.modal.showModal();
  ui.descripcion.focus();
}

async function eliminarGasto(gasto) {
  const confirmado = window.confirm('¿Eliminar "' + gasto.descripcion + '"? Esta acción no se puede deshacer.');
  if (!confirmado) return;

  try {
    await peticion('/gastos/' + gasto.id, { method: 'DELETE' });
    mostrarExito('Gasto eliminado correctamente.');
    await cargarGastos();
  } catch (error) {
    mostrarAviso(ui.error, error.message);
  }
}

ui.btnNuevo.addEventListener('click', () => abrirFormulario());
ui.btnCerrar.addEventListener('click', () => ui.modal.close());
ui.btnCancelar.addEventListener('click', () => ui.modal.close());
ui.modal.addEventListener('click', (evento) => {
  if (evento.target === ui.modal) ui.modal.close();
});

ui.buscar.addEventListener('input', () => {
  clearTimeout(temporizadorBusqueda);
  temporizadorBusqueda = setTimeout(() => {
    estado.q = ui.buscar.value.trim();
    cargarGastos();
  }, 300);
});

ui.filtroCategoria.addEventListener('change', () => {
  estado.categoria = ui.filtroCategoria.value;
  cargarGastos();
});

ui.form.addEventListener('submit', async (evento) => {
  evento.preventDefault();
  limpiarErroresFormulario();

  const { errores, datos } = validarFormulario();
  if (Object.keys(errores).length) {
    mostrarErroresFormulario(errores);
    return;
  }

  const id = estado.editando ? estado.editando.id : null;
  ui.btnGuardar.disabled = true;
  ui.btnGuardar.textContent = 'Guardando…';

  try {
    await peticion(id ? '/gastos/' + id : '/gastos', {
      method: id ? 'PUT' : 'POST',
      body: JSON.stringify(datos),
    });
    ui.modal.close();
    mostrarExito(id ? 'Gasto actualizado correctamente.' : 'Gasto registrado correctamente.');
    await cargarGastos();
  } catch (error) {
    if (error.campos) mostrarErroresFormulario(error.campos);
    else mostrarAviso(ui.errorFormulario, error.message);
  } finally {
    ui.btnGuardar.disabled = false;
    ui.btnGuardar.textContent = id ? 'Guardar cambios' : 'Guardar gasto';
  }
});

cargarGastos();
