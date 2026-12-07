package domain

import (
	"encoding/json"
	"os"
	"testing"
)

type contractBase struct {
	Plate       string `json:"plate"`
	Document    string `json:"document"`
	VehicleYear int    `json:"vehicleYear"`
	VehicleType string `json:"vehicleType"`
	CityCode    string `json:"cityCode"`
}

type contractChange struct {
	Plate       *string `json:"plate"`
	Document    *string `json:"document"`
	VehicleYear *int    `json:"vehicleYear"`
	VehicleType *string `json:"vehicleType"`
	CityCode    *string `json:"cityCode"`
}

type contractCase struct {
	Name    string         `json:"name"`
	Change  contractChange `json:"change"`
	Problem string         `json:"problem"`
}

type contractFile struct {
	CurrentYear int            `json:"currentYear"`
	Base        contractBase   `json:"base"`
	Cases       []contractCase `json:"cases"`
}

// Los mismos casos los lee SharedValidationRulesTests del servicio de emisión (C#). Si cambia una
// regla, se cambia tests/contract/validation-cases.json y las dos pruebas obligan a actualizar
// los dos servicios: así uno no acepta (y cobra) lo que el otro rechaza.
func TestOrderRequest_LasReglasSonLasMismasQueElServicioDeEmision(t *testing.T) {
	raw, err := os.ReadFile("../../../../tests/contract/validation-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f contractFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("el archivo no tiene casos")
	}
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			r := OrderRequest{
				Plate: f.Base.Plate, Document: f.Base.Document, VehicleYear: f.Base.VehicleYear,
				VehicleType: f.Base.VehicleType, CityCode: f.Base.CityCode,
			}
			if c.Change.Plate != nil {
				r.Plate = *c.Change.Plate
			}
			if c.Change.Document != nil {
				r.Document = *c.Change.Document
			}
			if c.Change.VehicleYear != nil {
				r.VehicleYear = *c.Change.VehicleYear
			}
			if c.Change.VehicleType != nil {
				r.VehicleType = *c.Change.VehicleType
			}
			if c.Change.CityCode != nil {
				r.CityCode = *c.Change.CityCode
			}
			if got := r.Validate(f.CurrentYear); got != c.Problem {
				t.Fatalf("problema = %q, quiero %q", got, c.Problem)
			}
		})
	}
}
