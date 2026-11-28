package accounting

import "testing"

func TestValidateVoucherLines(t *testing.T) {
	t.Run("balanced double-entry passes", func(t *testing.T) {
		total, err := ValidateVoucherLines([]VoucherLineInput{
			{AccountID: "a1", DebitCents: 15000, CreditCents: 0},
			{AccountID: "a2", DebitCents: 0, CreditCents: 15000},
		})
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if total != 15000 {
			t.Fatalf("expected 15000, got %d", total)
		}
	})

	t.Run("unbalanced lines fail", func(t *testing.T) {
		_, err := ValidateVoucherLines([]VoucherLineInput{
			{AccountID: "a1", DebitCents: 1000, CreditCents: 0},
			{AccountID: "a2", DebitCents: 0, CreditCents: 900},
		})
		if err == nil {
			t.Fatal("expected error for unbalanced voucher")
		}
	})

	t.Run("single line fails", func(t *testing.T) {
		_, err := ValidateVoucherLines([]VoucherLineInput{
			{AccountID: "a1", DebitCents: 1000, CreditCents: 0},
		})
		if err == nil {
			t.Fatal("expected error for single line voucher")
		}
	})
}

