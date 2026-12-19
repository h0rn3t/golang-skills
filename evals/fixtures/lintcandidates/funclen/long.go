// Package funclen holds a long function that does one simple thing, and two
// copies of the same loop.
package funclen

// Codes maps a country to its dialling code.
func Codes() map[string]string {
	m := make(map[string]string)
	m["AA"] = "+100"
	m["AB"] = "+101"
	m["AC"] = "+102"
	m["AD"] = "+103"
	m["AE"] = "+104"
	m["AF"] = "+105"
	m["AG"] = "+106"
	m["AH"] = "+107"
	m["AI"] = "+108"
	m["AJ"] = "+109"
	m["AK"] = "+110"
	m["AL"] = "+111"
	m["AM"] = "+112"
	m["AN"] = "+113"
	m["AO"] = "+114"
	m["AP"] = "+115"
	m["AQ"] = "+116"
	m["AR"] = "+117"
	m["AS"] = "+118"
	m["AT"] = "+119"
	m["AU"] = "+120"
	m["AV"] = "+121"
	m["AW"] = "+122"
	m["AX"] = "+123"
	m["AY"] = "+124"
	m["AZ"] = "+125"
	m["BA"] = "+126"
	m["BB"] = "+127"
	m["BC"] = "+128"
	m["BD"] = "+129"
	m["BE"] = "+130"
	m["BF"] = "+131"
	m["BG"] = "+132"
	m["BH"] = "+133"
	m["BI"] = "+134"
	m["BJ"] = "+135"
	m["BK"] = "+136"
	m["BL"] = "+137"
	m["BM"] = "+138"
	m["BN"] = "+139"
	m["BO"] = "+140"
	m["BP"] = "+141"
	m["BQ"] = "+142"
	m["BR"] = "+143"
	m["BS"] = "+144"
	m["BT"] = "+145"
	m["BU"] = "+146"
	m["BV"] = "+147"
	m["BW"] = "+148"
	m["BX"] = "+149"
	m["BY"] = "+150"
	m["BZ"] = "+151"
	m["CA"] = "+152"
	m["CB"] = "+153"
	m["CC"] = "+154"
	m["CD"] = "+155"
	m["CE"] = "+156"
	m["CF"] = "+157"
	m["CG"] = "+158"
	m["CH"] = "+159"
	m["CI"] = "+160"
	m["CJ"] = "+161"
	m["CK"] = "+162"
	m["CL"] = "+163"
	m["CM"] = "+164"
	m["CN"] = "+165"
	m["CO"] = "+166"
	m["CP"] = "+167"
	m["CQ"] = "+168"
	m["CR"] = "+169"
	return m
}

// SumA adds the positive values and counts the rest.
func SumA(xs []int) (int, int) {
	total, skipped := 0, 0
	for _, x := range xs {
		if x <= 0 {
			skipped++
			continue
		}
		if x > 1000 {
			total += 1000
			skipped++
			continue
		}
		total += x
	}
	if total < 0 {
		total = 0
	}
	return total, skipped
}

// SumB adds the positive values and counts the rest.
func SumB(xs []int) (int, int) {
	total, skipped := 0, 0
	for _, x := range xs {
		if x <= 0 {
			skipped++
			continue
		}
		if x > 1000 {
			total += 1000
			skipped++
			continue
		}
		total += x
	}
	if total < 0 {
		total = 0
	}
	return total, skipped
}
