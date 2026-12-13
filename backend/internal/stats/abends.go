package stats

import "strings"

// Descripciones de los códigos más frecuentes en un batch Natural/Adabas sobre z/OS.
// Son orientativas: la causa exacta siempre se confirma con el listado del job.
var codes = map[string]string{
	"S001":    "Error de E/S al leer o grabar un dataset (largo de registro, archivo dañado)",
	"S013":    "Error al abrir un dataset: conflicto de DCB (RECFM, LRECL, BLKSIZE) o miembro inexistente",
	"S0C1":    "Operation exception: instrucción inválida (módulo dañado, llamada a una dirección errónea)",
	"S0C4":    "Protection exception: acceso a memoria no permitida (índice fuera de rango, puntero inválido)",
	"S0C7":    "Data exception: dato no numérico en un campo numérico (empaquetado o zoned)",
	"S0CB":    "División por cero en aritmética decimal",
	"S122":    "Job cancelado por el operador, con dump",
	"S222":    "Job cancelado por el operador o por el planificador",
	"S322":    "Se superó el tiempo de CPU (TIME= del JOB o del paso): posible loop",
	"S806":    "No se encontró el módulo del EXEC PGM= en STEPLIB/JOBLIB/LINKLIST",
	"S80A":    "Memoria virtual insuficiente (REGION)",
	"S878":    "Memoria virtual insuficiente (REGION)",
	"S913":    "Sin permisos de seguridad (RACF) sobre un dataset o recurso",
	"SB37":    "Dataset sin espacio: no se pudo extender (volumen lleno o 16 extents)",
	"SD37":    "Dataset sin espacio: no tiene asignación secundaria",
	"SE37":    "Dataset sin espacio: se alcanzó el máximo de extents o de volúmenes",
	"U4038":   "Abend de Language Environment: condición no manejada (ver CEEDUMP / SYSOUT)",
	"NAT0082": "Natural: el objeto no existe en la librería (ni en las steplibs)",
	"NAT0954": "Natural: terminación anormal durante la ejecución del programa (ver el abend del sistema)",
	"NAT3009": "Adabas (rsp 9): la transacción se anuló por timeout o por falta de espacio en el log de protección",
	"NAT3017": "Adabas (rsp 17): número de archivo inválido o archivo no cargado",
	"NAT3113": "Adabas (rsp 113): el ISN no existe en el archivo",
	"NAT3145": "Adabas (rsp 145): el registro está retenido (hold) por otro usuario",
	"NAT3148": "Adabas (rsp 148): la base de datos no está activa o no es accesible",
}

// Describe devuelve la descripción del código, o vacío si no se conoce.
func Describe(code string) string { return codes[strings.ToUpper(code)] }

// Kind clasifica el código: sistema, usuario o natural.
func Kind(code string) string {
	switch {
	case strings.HasPrefix(code, "NAT"):
		return "natural"
	case strings.HasPrefix(code, "U"):
		return "usuario"
	default:
		return "sistema"
	}
}
