package store

import (
	"context"
	"database/sql"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
)

type DeductionType struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	RateBP      int64  `json:"rate_bp"`
	Description string `json:"description"`
}

func (s *Store) DeductionTypes(ctx context.Context) ([]DeductionType, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, code, name, kind, rate_bp, description FROM deduction_types ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeductionType
	for rows.Next() {
		var d DeductionType
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.Kind, &d.RateBP, &d.Description); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) TaxBrackets(ctx context.Context) ([]payroll.Bracket, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT lower_cents, COALESCE(upper_cents, 0), rate_bp FROM tax_brackets ORDER BY lower_cents`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []payroll.Bracket
	for rows.Next() {
		var b payroll.Bracket
		if err := rows.Scan(&b.LowerCents, &b.UpperCents, &b.RateBP); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Rates loads the current calculation rates, falling back to defaults for
// anything that has not been configured.
func (s *Store) Rates(ctx context.Context) (payroll.Rates, error) {
	r := payroll.DefaultRates()
	brackets, err := s.TaxBrackets(ctx)
	if err != nil {
		return r, err
	}
	if len(brackets) > 0 {
		r.Brackets = brackets
	}
	types, err := s.DeductionTypes(ctx)
	if err != nil {
		return r, err
	}
	for _, t := range types {
		switch t.Code {
		case "SOCIAL":
			r.SocialBP = t.RateBP
		case "PENSION":
			r.PensionBP = t.RateBP
		}
	}
	return r, nil
}

// SaveRates replaces the tax brackets and percentage deduction rates.
func (s *Store) SaveRates(ctx context.Context, r payroll.Rates) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tax_brackets`); err != nil {
			return err
		}
		for _, b := range r.Brackets {
			var upper sql.NullInt64
			if b.UpperCents > 0 {
				upper = sql.NullInt64{Int64: b.UpperCents, Valid: true}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO tax_brackets (lower_cents, upper_cents, rate_bp) VALUES (?, ?, ?)`, b.LowerCents, upper, b.RateBP); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE deduction_types SET rate_bp = ? WHERE code = 'SOCIAL'`, r.SocialBP); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE deduction_types SET rate_bp = ? WHERE code = 'PENSION'`, r.PensionBP)
		return err
	})
}
