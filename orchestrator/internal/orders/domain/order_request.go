package domain

// MinVehicleYear es el año más antiguo que acepta una solicitud.
const MinVehicleYear = 1950

// OrderRequest es la solicitud de una orden con los datos ya normalizados (placa y documento en
// mayúsculas y sin espacios). Sus reglas son las mismas que aplica el servicio de emisión
// (RequestValidator.cs): los dos leen los casos de tests/contract/validation-cases.json, así que
// una regla que cambie en uno y no en el otro hace fallar las pruebas.
type OrderRequest struct {
	Plate       string
	Document    string
	VehicleYear int
	VehicleType string
	CityCode    string
}

// Validate devuelve el primer problema de la solicitud, o "" si es válida. currentYear lo pone quien
// llama, porque el dominio no lee el reloj. Nunca repite los valores recibidos: pueden ser datos
// personales.
func (r OrderRequest) Validate(currentYear int) string {
	switch {
	case r.Plate == "" || len(r.Plate) > 10 || !isAlphanumeric(r.Plate):
		return "plate es obligatoria, de hasta 10 letras o dígitos"
	case len(r.Document) < 4 || len(r.Document) > 20 || !isAlphanumeric(r.Document):
		return "document es obligatorio, de 4 a 20 letras o dígitos"
	case r.VehicleYear < MinVehicleYear || r.VehicleYear > currentYear+1:
		return "vehicleYear está fuera de rango"
	case r.VehicleType != "CAR" && r.VehicleType != "MOTORCYCLE" && r.VehicleType != "TRUCK":
		return "vehicleType debe ser CAR, MOTORCYCLE o TRUCK"
	case r.CityCode == "" || len(r.CityCode) > 10 || !isASCIIAlphanumeric(r.CityCode):
		return "cityCode es obligatorio, de hasta 10 letras o dígitos"
	}
	return ""
}

// isASCIIAlphanumeric indica si s solo tiene letras ASCII (A-Z o a-z) y dígitos.
// Con solo ASCII, len() cuenta lo mismo que los caracteres del servicio de emisión.
func isASCIIAlphanumeric(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// isAlphanumeric indica si s solo tiene letras A-Z (mayúsculas, ya normalizadas) y dígitos.
// Al ser solo ASCII, len() cuenta lo mismo que los caracteres del servicio de emisión.
func isAlphanumeric(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
