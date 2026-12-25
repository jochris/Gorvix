package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cronSpec is a parsed 5-field cron expression:
// minute hour day-of-month month day-of-week.
//
// Each field supports "*", "*/n", a number, a range "a-b" (optionally
// "a-b/n"), and comma lists of those. Day-of-week accepts 0-7, where
// both 0 and 7 mean Sunday. When both day-of-month and day-of-week are
// restricted (not "*"), a day matches when either one matches, like
// classic cron.
type cronSpec struct {
	minute, hour, dayOfMonth, month, dayOfWeek map[int]bool
	domRestricted, dowRestricted               bool
}

type cronField struct {
	name     string
	min, max int
}

var cronFields = []cronField{
	{"menit", 0, 59},
	{"jam", 0, 23},
	{"tanggal", 1, 31},
	{"bulan", 1, 12},
	{"hari", 0, 7}, // 0 and 7 are both Sunday
}

// parseCron parses expr or returns an Indonesian error naming the problem.
func parseCron(expr string) (*cronSpec, error) {
	parts := strings.Fields(strings.TrimSpace(expr))
	if len(parts) != 5 {
		return nil, fmt.Errorf(
			"cron harus 5 field (menit jam tanggal bulan hari), contoh: 0 3 * * *")
	}
	sets := make([]map[int]bool, 5)
	for i, field := range cronFields {
		set, err := parseCronField(parts[i], field)
		if err != nil {
			return nil, err
		}
		sets[i] = set
	}
	// Normalize Sunday: 7 folds into 0, matching time.Weekday.
	if sets[4][7] {
		sets[4][0] = true
		delete(sets[4], 7)
	}
	return &cronSpec{
		minute: sets[0], hour: sets[1], dayOfMonth: sets[2],
		month: sets[3], dayOfWeek: sets[4],
		domRestricted: parts[2] != "*",
		dowRestricted: parts[4] != "*",
	}, nil
}

func parseCronField(text string, field cronField) (map[int]bool, error) {
	set := map[int]bool{}
	for _, item := range strings.Split(text, ",") {
		if item == "" {
			return nil, fmt.Errorf("cron field %s tidak valid: %q", field.name, text)
		}
		base, step := item, 1
		if slash := strings.Index(item, "/"); slash >= 0 {
			base = item[:slash]
			n, err := strconv.Atoi(item[slash+1:])
			if err != nil || n < 1 {
				return nil, fmt.Errorf(
					"cron field %s: langkah %q harus angka 1 atau lebih", field.name, item)
			}
			step = n
		}
		lo, hi := field.min, field.max
		switch {
		case base == "*":
		case strings.Contains(base, "-"):
			bounds := strings.Split(base, "-")
			if len(bounds) != 2 {
				return nil, fmt.Errorf("cron field %s: range %q tidak valid", field.name, item)
			}
			var err error
			if lo, err = cronNumber(bounds[0], field); err != nil {
				return nil, err
			}
			if hi, err = cronNumber(bounds[1], field); err != nil {
				return nil, err
			}
			if lo > hi {
				return nil, fmt.Errorf(
					"cron field %s: range %q terbalik (%d lebih besar dari %d)",
					field.name, item, lo, hi)
			}
		default:
			n, err := cronNumber(base, field)
			if err != nil {
				return nil, err
			}
			lo = n
			if step == 1 {
				hi = n
			}
			// "a/n" means a..max step n.
		}
		for v := lo; v <= hi; v += step {
			set[v] = true
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("cron field %s tidak valid: %q", field.name, text)
	}
	return set, nil
}

func cronNumber(text string, field cronField) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf(
			"cron field %s: %q bukan angka (nama bulan/hari tidak didukung)", field.name, text)
	}
	if n < field.min || n > field.max {
		return 0, fmt.Errorf(
			"cron field %s: %d di luar range %d-%d", field.name, n, field.min, field.max)
	}
	return n, nil
}

// matches reports whether t (in whatever location it carries) falls in
// a minute this cron expression fires.
func (c *cronSpec) matches(t time.Time) bool {
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	dom := c.dayOfMonth[t.Day()]
	dow := c.dayOfWeek[int(t.Weekday())]
	if c.domRestricted && c.dowRestricted {
		return dom || dow
	}
	return dom && dow
}
