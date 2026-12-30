package pack

// Jaro-Winkler string similarity, 0 (nothing in common) to 1 (identical). The
// standard algorithm: Jaro similarity plus a bonus for a shared prefix of up to
// four characters, applied when the Jaro score is above 0.7.

func jaro(a, b []rune) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	dist := max(len(a), len(b))/2 - 1
	if dist < 0 {
		dist = 0
	}
	ma, mb := make([]bool, len(a)), make([]bool, len(b))
	matches := 0
	for i := range a {
		lo, hi := max(0, i-dist), min(len(b)-1, i+dist)
		for j := lo; j <= hi; j++ {
			if !mb[j] && a[i] == b[j] {
				ma[i], mb[j] = true, true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}
	trans, k := 0, 0
	for i := range a {
		if !ma[i] {
			continue
		}
		for !mb[k] {
			k++
		}
		if a[i] != b[k] {
			trans++
		}
		k++
	}
	m := float64(matches)
	return (m/float64(len(a)) + m/float64(len(b)) + (m-float64(trans)/2)/m) / 3
}

// JaroWinkler returns the Jaro-Winkler similarity of two strings.
func JaroWinkler(s1, s2 string) float64 {
	a, b := []rune(s1), []rune(s2)
	j := jaro(a, b)
	if j <= 0.7 {
		return j
	}
	prefix := 0
	for i := 0; i < min(4, min(len(a), len(b))) && a[i] == b[i]; i++ {
		prefix++
	}
	return j + float64(prefix)*0.1*(1-j)
}
