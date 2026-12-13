# batch-monitor

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-React_19-3178C6?logo=typescript&logoColor=white)

**Tablero de las corridas batch del mainframe.** Lee los listados de salida de **JES2** (o un CSV del planificador) y muestra, por job: estado de la última corrida, abends, errores de Natural/Adabas, duración, **tendencia a la lentitud** y **cumplimiento de SLA**.

Responde lo que se pregunta todas las mañanas:

- ¿Qué falló anoche y por qué? (`S0C7`, `SB37`, `NAT3145`…, con la causa probable)
- ¿Qué jobs terminaron fuera de horario?
- ¿Qué job **se está volviendo más lento** y va a romper el SLA la semana que viene?
- ¿Cuáles son los abends que más se repiten, y en qué jobs?

## Pantallas

| Pantalla | Qué muestra |
|---|---|
| **Tablero** | Totales del período (7/30/90 días), jobs ordenados por lo que hay que mirar primero, y los abends más frecuentes con su descripción |
| **Detalle de job** | Duración de cada corrida contra el promedio y el SLA, historial con el RC o abend de cada paso |
| **Corridas** | Lista filtrable: con error, con advertencia, SLA incumplido, por job |
| **Cargar listados** | Pegar o subir listados de JES2 o un CSV |
| **SLA** | Hora límite y duración máxima por job, aplicativo, responsable y si es crítico |

## Qué se lee de un listado JES2

| Mensaje | Dato |
|---|---|
| `---- FRIDAY, 11 DEC 2026 ----` | Fecha. Si el job cruza la medianoche, se detecta |
| `$HASP373` / `$HASP395` | Nombre del job, inicio, fin, `RC=` o `ABEND=` |
| `//PASO EXEC PGM=` (JESJCL) | Programa de cada paso |
| `IEF142I` / `IEF472I` / `IEF450I` / `IEF272I` | RC, abend o FLUSH de cada paso |
| `NATnnnn` (cualquier parte del SYSOUT) | Errores de Natural y respuestas de Adabas (`NAT3145` = rsp 145) |
| `IEFC452I` / `$HASP396` | Error de JCL |

Se pueden cargar varios listados juntos. Si una corrida (JOBID + fecha) ya estaba cargada, se actualiza: no se duplica.

**Cómo sacar los listados:** desde SDSF con `XDC` (a un dataset) o `PRINT`, o con Zowe CLI:

```bash
zowe zos-jobs view all-spool-content JOB04711 > JOB04711.txt
```

**CSV del planificador** (coma o punto y coma):

```csv
job,jobid,inicio,fin,rc,abend
CTDIA010,JOB01234,2026-12-10 22:00:05,2026-12-10 22:31:40,0,
```

## Estados y reglas

- **OK**: RC 0. **Advertencia**: RC 1 a 7. **Error**: RC ≥ 8, abend o error de JCL.
- **SLA incumplido**: terminó después de la hora límite (la primera después del inicio: una ventana de 22:00 a 06:00 funciona) o duró más que el máximo.
- **Tendencia**: promedio de las últimas 3 corridas contra el de las anteriores del período. Desde +20 % se marca con ▲.
- Las horas son las del mainframe, tal cual figuran en el listado (no se convierten de zona horaria).

## Correr en local

Requisitos: Go 1.27+ y Node 22+.

```bash
cd frontend && npm install && npm run build && cd ..
cd backend
DEMO=true go run ./cmd/server          # con 45 días de datos ficticios
# o: go run ./cmd/server               # vacío, guarda en data/batch.json
```

Abrí http://localhost:8080. Para desarrollar el front con recarga en caliente: `cd frontend && npm run dev` (redirige `/api` al backend).

| Variable | Por defecto | Qué hace |
|---|---|---|
| `PORT` | `8080` | Puerto |
| `HOST` | `127.0.0.1` | Interfaz. **Por defecto solo local**, porque la app no tiene login |
| `DATA_FILE` | `data/batch.json` | Archivo de datos; `-` = solo en memoria (es el valor en la imagen Docker: para persistir, montá un volumen y apuntá `DATA_FILE` a él) |
| `DEMO` | — | `true`: si no hay datos, genera 45 días de corridas ficticias |
| `READ_ONLY` | — | `true`: deshabilita la carga y la edición (demo pública) |
| `STATIC_DIR` | `../frontend/dist` | Front compilado |

## Seguridad y datos

- **No tiene login.** Por eso escucha solo en `127.0.0.1`. Para compartirlo con el equipo, ponelo detrás del login corporativo (IAP, proxy con SSO) o agregá autenticación antes de exponerlo.
- Los listados pueden tener nombres de datasets y datos de negocio en el SYSOUT. **No se guarda el listado**: solo el resultado del análisis (job, horarios, RC, abends, pasos). Aun así, no subas listados de producción a una nube que no esté aprobada por seguridad informática.
- Los datos de demo son ficticios.

## Desplegar (demo de solo lectura en Cloud Run)

```bash
gcloud run deploy batch-monitor --source . --region us-central1 \
  --set-env-vars DEMO=true,READ_ONLY=true,DATA_FILE=- --allow-unauthenticated
```

## Estructura

```
backend/
  cmd/server/          arranque y configuración
  internal/jes/        parser de listados JES2 y CSV
  internal/model/      corridas, pasos, SLA
  internal/stats/      tablero, tendencias, abends (con descripciones)
  internal/store/      persistencia en JSON
  internal/demo/       datos ficticios
  internal/api/        API HTTP
frontend/              React + TypeScript (Vite)
samples/               listado JES2 de ejemplo
```

## API

| Método | Ruta | |
|---|---|---|
| GET | `/api/dashboard?days=30&app=` | Tablero |
| GET | `/api/jobs/{job}/runs?days=60` | Historial de un job |
| GET | `/api/runs?days=7&status=ERROR\|WARN\|SLA&job=` | Corridas filtradas |
| POST | `/api/ingest` | Texto plano o multipart (`archivo`) con listados JES o CSV |
| GET / PUT / DELETE | `/api/slas[/{job}]` | SLA |
