import os
import re
import sqlite3
from datetime import datetime, timedelta, timezone
from decimal import Decimal, InvalidOperation
from pathlib import Path

from dotenv import load_dotenv
from flask import Flask, g, jsonify, render_template, request

BASE_DIR = Path(__file__).resolve().parent
load_dotenv(BASE_DIR / ".env")

app = Flask(__name__)
app.config["MAX_CONTENT_LENGTH"] = int(os.getenv("MAX_BODY_MB", "1")) * 1024 * 1024

CATEGORIAS = {
    "Alimentación",
    "Transporte",
    "Vivienda",
    "Ocio",
    "Salud",
    "Otros",
}
CAMPOS = ("id", "descripcion", "monto", "categoria", "fecha", "actualizado_en")


def ruta_base_datos():
    if os.getenv("VERCEL"):
        return os.getenv("DATABASE_PATH", "/tmp/gastos.db")
    ruta = Path(os.getenv("DATABASE_PATH", "data/gastos.db"))
    if not ruta.is_absolute():
        ruta = BASE_DIR / ruta
    ruta.parent.mkdir(parents=True, exist_ok=True)
    return str(ruta)


DATABASE = ruta_base_datos()

ESQUEMA = """
CREATE TABLE IF NOT EXISTS gastos (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    descripcion TEXT NOT NULL,
    monto NUMERIC(12, 2) NOT NULL CHECK (monto >= 0),
    categoria TEXT NOT NULL,
    fecha TEXT NOT NULL,
    actualizado_en TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_gastos_fecha ON gastos(fecha DESC, id DESC);
"""

DATOS_EJEMPLO = [
    ("Compra en la pulpería", 12500, "Alimentación"),
    ("Micro de ida al centro", 3200, "Transporte"),
    ("Arriendo de la pieza", 180000, "Vivienda"),
    ("Entrada al cine", 9500, "Ocio"),
    ("Farmacia", 7400, "Salud"),
]


def get_db():
    if "db" not in g:
        conexion = sqlite3.connect(DATABASE, timeout=10)
        conexion.row_factory = sqlite3.Row
        conexion.execute("PRAGMA busy_timeout = 5000")
        g.db = conexion
    return g.db


@app.teardown_appcontext
def cerrar_db(error=None):
    conexion = g.pop("db", None)
    if conexion is not None:
        conexion.close()


def iniciar_db():
    conexion = sqlite3.connect(DATABASE, timeout=10)
    try:
        conexion.executescript(ESQUEMA)
        total = conexion.execute("SELECT COUNT(*) FROM gastos").fetchone()[0]
        if total == 0 and os.getenv("SEED_DEMO", "false").lower() in {"1", "true", "yes"}:
            hoy = datetime.now(timezone.utc).date()
            ahora = datetime.now(timezone.utc).isoformat()
            filas = [
                (descripcion, monto, categoria, (hoy - timedelta(days=indice)).isoformat(), ahora)
                for indice, (descripcion, monto, categoria) in enumerate(DATOS_EJEMPLO)
            ]
            conexion.executemany(
                "INSERT INTO gastos (descripcion, monto, categoria, fecha, actualizado_en) "
                "VALUES (?, ?, ?, ?, ?)",
                filas,
            )
            conexion.commit()
    finally:
        conexion.close()


iniciar_db()


def host_permitido():
    permitidos = [
        elemento.strip().lower()
        for elemento in os.getenv("ALLOWED_HOSTS", "").split(",")
        if elemento.strip()
    ]
    if not permitidos:
        return True
    host = request.host.lower().strip()
    if host.startswith("["):
        host = host.split("]", 1)[0] + "]"
    elif ":" in host:
        host = host.rsplit(":", 1)[0]
    return host in permitidos


@app.before_request
def verificar_host():
    if not host_permitido():
        return jsonify(error="Host no permitido."), 400
    return None


@app.errorhandler(413)
def cuerpo_demasiado_grande(error):
    return jsonify(error="El cuerpo de la solicitud es demasiado grande."), 413


@app.errorhandler(404)
def recurso_no_encontrado(error):
    if request.path.startswith("/api/"):
        return jsonify(error="Recurso no encontrado."), 404
    return error


@app.errorhandler(405)
def metodo_no_permitido(error):
    if request.path.startswith("/api/"):
        return jsonify(error="Método no permitido."), 405
    return error


@app.errorhandler(500)
def error_interno(error):
    app.logger.exception("Error interno: %s", error)
    return jsonify(error="Error interno del servidor. Inténtalo de nuevo."), 500


def validar_gasto(datos):
    errores = {}
    if not isinstance(datos, dict):
        return None, {"body": "Se esperaba un objeto JSON válido."}

    descripcion = datos.get("descripcion")
    if not isinstance(descripcion, str):
        errores["descripcion"] = "La descripción debe ser texto."
    else:
        descripcion = " ".join(descripcion.split())
        if not 3 <= len(descripcion) <= 80:
            errores["descripcion"] = "La descripción debe tener entre 3 y 80 caracteres."

    valor_monto = datos.get("monto")
    monto = None
    if isinstance(valor_monto, bool) or not isinstance(valor_monto, (int, float, str)):
        errores["monto"] = "El monto debe ser un número."
    else:
        try:
            decimal = Decimal(str(valor_monto).strip())
        except (InvalidOperation, ValueError):
            decimal = None
        if decimal is None or not decimal.is_finite():
            errores["monto"] = "El monto debe ser un número finito."
        elif decimal <= 0 or decimal > Decimal("1000000000"):
            errores["monto"] = "El monto debe estar entre 0,01 y 1.000.000.000."
        elif decimal != decimal.quantize(Decimal("0.01")):
            errores["monto"] = "El monto admite máximo dos decimales."
        else:
            monto = float(decimal.quantize(Decimal("0.01")))

    categoria = datos.get("categoria")
    if not isinstance(categoria, str) or categoria not in CATEGORIAS:
        errores["categoria"] = "Selecciona una categoría válida."

    fecha = datos.get("fecha")
    if not isinstance(fecha, str) or not re.fullmatch(r"\d{4}-\d{2}-\d{2}", fecha.strip()):
        errores["fecha"] = "La fecha debe tener el formato AAAA-MM-DD."
    else:
        fecha = fecha.strip()
        try:
            fecha_date = datetime.strptime(fecha, "%Y-%m-%d").date()
        except ValueError:
            fecha_date = None
        if fecha_date is None:
            errores["fecha"] = "La fecha debe tener el formato AAAA-MM-DD."
        elif fecha_date > datetime.now(timezone.utc).date():
            errores["fecha"] = "La fecha no puede ser futura."

    if errores:
        return None, errores
    return {
        "descripcion": descripcion,
        "monto": monto,
        "categoria": categoria,
        "fecha": fecha,
    }, {}


def fila_a_dict(fila):
    return {campo: fila[campo] for campo in CAMPOS}


def error_respuesta(mensaje, estado, campos=None):
    cuerpo = {"error": mensaje}
    if campos:
        cuerpo["campos"] = campos
    return jsonify(cuerpo), estado


def buscar_gasto(identificador):
    return get_db().execute(
        "SELECT id, descripcion, monto, categoria, fecha, actualizado_en "
        "FROM gastos WHERE id = ?",
        (identificador,),
    ).fetchone()


def cuerpo_solicitud():
    datos = request.get_json(silent=True)
    if datos is None:
        return None, {"body": "Se esperaba un objeto JSON válido."}
    return validar_gasto(datos)


@app.get("/")
def indice():
    return render_template("index.html")


@app.get("/api/health")
def salud():
    return jsonify(status="ok")


@app.get("/api/gastos")
def listar_gastos():
    consulta = (
        "SELECT id, descripcion, monto, categoria, fecha, actualizado_en "
        "FROM gastos"
    )
    condiciones = []
    parametros = []

    texto = request.args.get("q", "").strip().lower()
    categoria = request.args.get("categoria", "").strip()
    if categoria and categoria not in CATEGORIAS:
        return error_respuesta("Categoría no reconocida.", 400, {"categoria": "Categoría no reconocida."})
    if texto:
        condiciones.append("(LOWER(descripcion) LIKE ? OR LOWER(categoria) LIKE ?)")
        comodin = f"%{texto}%"
        parametros.extend([comodin, comodin])
    if categoria:
        condiciones.append("categoria = ?")
        parametros.append(categoria)
    if condiciones:
        consulta += " WHERE " + " AND ".join(condiciones)
    consulta += " ORDER BY fecha DESC, id DESC"

    filas = get_db().execute(consulta, parametros).fetchall()
    return jsonify(gastos=[fila_a_dict(fila) for fila in filas])


@app.get("/api/gastos/<int:identificador>")
def obtener_gasto(identificador):
    fila = buscar_gasto(identificador)
    if fila is None:
        return error_respuesta("No se encontró el gasto solicitado.", 404)
    return jsonify(gasto=fila_a_dict(fila))


@app.post("/api/gastos")
def crear_gasto():
    datos, errores = cuerpo_solicitud()
    if errores:
        return error_respuesta("Revisa los campos del formulario.", 400, errores)

    cursor = get_db().execute(
        "INSERT INTO gastos (descripcion, monto, categoria, fecha, actualizado_en) "
        "VALUES (?, ?, ?, ?, datetime('now'))",
        (datos["descripcion"], datos["monto"], datos["categoria"], datos["fecha"]),
    )
    get_db().commit()
    creado = fila_a_dict(buscar_gasto(cursor.lastrowid))
    respuesta = jsonify(gasto=creado)
    respuesta.headers["Location"] = f"/api/gastos/{creado['id']}"
    return respuesta, 201


@app.put("/api/gastos/<int:identificador>")
def actualizar_gasto(identificador):
    datos, errores = cuerpo_solicitud()
    if errores:
        return error_respuesta("Revisa los campos del formulario.", 400, errores)

    cursor = get_db().execute(
        "UPDATE gastos SET descripcion = ?, monto = ?, categoria = ?, fecha = ?, "
        "actualizado_en = datetime('now') WHERE id = ?",
        (datos["descripcion"], datos["monto"], datos["categoria"], datos["fecha"], identificador),
    )
    get_db().commit()
    if cursor.rowcount == 0:
        return error_respuesta("No se encontró el gasto solicitado.", 404)
    return jsonify(gasto=fila_a_dict(buscar_gasto(identificador)))


@app.delete("/api/gastos/<int:identificador>")
def eliminar_gasto(identificador):
    cursor = get_db().execute("DELETE FROM gastos WHERE id = ?", (identificador,))
    get_db().commit()
    if cursor.rowcount == 0:
        return error_respuesta("No se encontró el gasto solicitado.", 404)
    return jsonify(ok=True)


if __name__ == "__main__":
    app.run(
        host=os.getenv("HOST", "0.0.0.0"),
        port=int(os.getenv("PORT", "5000")),
        debug=os.getenv("FLASK_DEBUG", "false").lower() in {"1", "true", "yes"},
    )
