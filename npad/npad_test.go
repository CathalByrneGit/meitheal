package npad

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"

	"github.com/CathalByrneGit/meitheal/model"
)

// testdata/npad_sample.jsonl is 1,350 real NPAD records taken at nine offsets.
func TestConvertRealSample(t *testing.T) {
	f, err := os.Open("../testdata/npad_sample.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	n := 0
	for sc.Scan() {
		var raw map[string]any
		if err := json.Unmarshal(sc.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		app, err := Convert(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, is := range app.Validate() {
			if is.Severity == model.Error {
				t.Errorf("%s: %s %s", app.ApplicationID, is.Field, is.Message)
			}
		}
		n++
	}
	if n != 1350 {
		t.Fatalf("read %d records", n)
	}
}

func TestDateIsUTCISO(t *testing.T) {
	if got := date(map[string]any{"d": float64(1609459200000)}, "d"); got != "2021-01-01" {
		t.Fatal(got)
	}
}
