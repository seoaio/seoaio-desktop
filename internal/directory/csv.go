package directory

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"

	"seoaio/desktop/internal/fault"
)

var header = []string{"name", "url", "category", "country", "language", "price", "note", "kind"}

const (
	// MaxCSV is the largest file that Import reads.
	MaxCSV  = 2 << 20
	maxRows = 2000
)

// Imported is the result of reading a CSV file.
type Imported struct {
	Added int `json:"added"`
	Known int `json:"known"` // there already
	// Skipped lists lines that could not be used.
	Skipped []SkippedLine `json:"skipped"`
}

// SkippedLine says what was wrong with a line.
type SkippedLine struct {
	Line    int        `json:"line"`
	Problem fault.View `json:"problem"`
}

// Export writes the person's own directories as CSV.
func (s *Service) Export(ctx context.Context) ([]byte, error) {
	own, err := s.Repo.List(ctx)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("\ufeff") // Excel reads Vietnamese letters correctly only with this mark
	w := csv.NewWriter(&b)
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, d := range own {
		if err := w.Write([]string{plain(d.Name), d.URL, d.Category, d.Country, d.Language, string(d.Price), plain(d.Note), string(d.Kind)}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// plain keeps spreadsheets from running a text as a formula.
func plain(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

func unplain(text string) string {
	if len(text) > 1 && text[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(text[1])) {
		return text[1:]
	}
	return text
}

// Import adds directories from a CSV file. The first line names the columns; only url must
// be there. Good lines are kept even when others are not.
func (s *Service) Import(ctx context.Context, data []byte) (Imported, error) {
	if len(data) > MaxCSV {
		return Imported{}, fault.New("csv.too_large", MaxCSV>>20)
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord, r.TrimLeadingSpace = -1, true
	// Excel writes semicolons in countries where the comma is the decimal sign.
	if first, _, _ := bytes.Cut(data, []byte("\n")); bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		r.Comma = ';'
	}
	names, err := r.Read()
	if err != nil {
		return Imported{}, fault.New("csv.unreadable").WithCause(err)
	}
	at := map[string]int{}
	for i, n := range names {
		at[strings.ToLower(strings.TrimSpace(n))] = i
	}
	if _, ok := at["url"]; !ok {
		return Imported{}, fault.New("csv.needs_url")
	}
	builtin, err := Builtin()
	if err != nil {
		return Imported{}, err
	}
	out := Imported{Skipped: []SkippedLine{}}
	for rows := 0; ; rows++ {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, fault.New("csv.unreadable").WithCause(err)
		}
		if rows >= maxRows {
			return out, fault.New("csv.too_many_rows", maxRows)
		}
		line, _ := r.FieldPos(0)
		get := func(name string) string {
			if i, ok := at[name]; ok && i < len(row) {
				return unplain(strings.TrimSpace(row[i]))
			}
			return ""
		}
		in := Input{Name: get("name"), URL: get("url"), Kind: Kind(strings.ToLower(get("kind"))), Category: strings.ToLower(get("category")), Country: get("country"),
			Language: get("language"), Price: Price(strings.ToLower(get("price"))), Note: get("note")}
		d, err := s.importOne(ctx, in, builtin)
		switch {
		case err == nil && d:
			out.Added++
		case err == nil:
			out.Known++
		case fault.CodeOf(err) != "":
			out.Skipped = append(out.Skipped, SkippedLine{Line: line, Problem: fault.Format(err)})
		default:
			return out, err
		}
	}
}

// importOne reports whether the directory is new.
func (s *Service) importOne(ctx context.Context, in Input, builtin []Directory) (bool, error) {
	d, err := check(in)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(builtin, func(b Directory) bool { return b.URL == d.URL }) {
		return false, nil
	}
	_, err = s.Save(ctx, in)
	if fault.CodeOf(err) == "directory.known" {
		return false, nil
	}
	return err == nil, err
}
