package bounds

import (
	"io"

	table "encoding/csv"
)

func importAliased(r io.Reader) ([][]string, error) {
	return table.NewReader(r).ReadAll() // csv-readall, through an import alias
}
