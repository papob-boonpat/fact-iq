package domain

import "time"

const (
	monthLayout = "2006-01"
	dateLayout  = time.DateOnly
)

// ValidateMonth accepts a calendar month written as YYYY-MM.
func ValidateMonth(month string) error {
	if _, err := time.Parse(monthLayout, month); err != nil {
		return &InputError{Field: "month", Message: "รูปแบบเดือนไม่ถูกต้อง ต้องเป็น YYYY-MM"}
	}
	return nil
}

// ValidateDate accepts an existing calendar date written as YYYY-MM-DD.
func ValidateDate(date string) error {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return &InputError{Field: "date", Message: "รูปแบบวันที่ไม่ถูกต้อง ต้องเป็น YYYY-MM-DD"}
	}
	return nil
}
